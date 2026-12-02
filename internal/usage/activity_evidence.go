package usage

import (
	"encoding/json"
	"strconv"
	"strings"
	"time"

	"github.com/Twigpine/zero/internal/sessions"
)

var activityTrendCategoryOrder = []ActivityToolCategory{
	ToolSandboxPolicy,
	ToolSandboxLikely,
	ToolNonzeroExit,
	ToolCancelled,
	ToolToolError,
	ToolUnclassified,
}

func activityTrendKey(cat ActivityToolCategory) string {
	return string(cat)
}

type toolResultPayload struct {
	Status string            `json:"status"`
	Meta   map[string]string `json:"meta"`
}

func metaTrim(meta map[string]string) map[string]string {
	if len(meta) == 0 {
		return meta
	}
	out := make(map[string]string, len(meta))
	for k, v := range meta {
		out[k] = strings.TrimSpace(v)
	}
	return out
}

func metaBoolTrue(meta map[string]string, key string) bool {
	v, ok := meta[key]
	if !ok {
		return false
	}
	v = strings.TrimSpace(strings.ToLower(v))
	return v == "true" || v == "1" || v == "yes"
}

func hasSandboxDenialSignal(meta map[string]string) bool {
	for _, key := range []string{
		"sandbox_denial_capability",
		"sandbox_denial_scope",
		"sandbox_denial_reason",
		"sandbox_denial_kind",
		"sandbox_denial_keyword",
	} {
		if strings.TrimSpace(meta[key]) != "" {
			return true
		}
	}
	return metaBoolTrue(meta, "sandbox_likely_denied")
}

// classifyToolResult reads only status and meta. Never reads output.
func classifyToolResult(status string, meta map[string]string) ActivityToolCategory {
	status = strings.ToLower(strings.TrimSpace(status))
	meta = metaTrim(meta)
	if status == "ok" {
		return ""
	}
	refusal := meta["policy_refusal"]
	switch refusal {
	case "sandbox_denied", "sandbox_approval_required":
		return ToolSandboxPolicy
	}
	if refusal != "" {
		return ToolToolError
	}
	if metaBoolTrue(meta, "sandbox_likely_denied") || hasSandboxDenialSignal(meta) {
		return ToolSandboxLikely
	}
	if metaBoolTrue(meta, "interrupted") {
		return ToolCancelled
	}
	if raw, ok := meta["exit_code"]; ok {
		code, err := strconv.Atoi(strings.TrimSpace(raw))
		if err == nil {
			if code == -1 {
				return ToolToolError
			}
			return ToolNonzeroExit
		}
	}
	if status == "error" {
		return ToolToolError
	}
	return ToolUnclassified
}

func (c *ActivityToolCategories) add(cat ActivityToolCategory) {
	switch cat {
	case ToolSandboxPolicy:
		c.SandboxPolicy++
	case ToolSandboxLikely:
		c.SandboxLikely++
	case ToolNonzeroExit:
		c.NonzeroExit++
	case ToolCancelled:
		c.Cancelled++
	case ToolToolError:
		c.ToolError++
	case ToolUnclassified:
		c.Unclassified++
	}
}

func toolStatusBucket(status string, payloadOK bool) (ok, err, unknown bool) {
	if !payloadOK {
		return false, false, true
	}
	lower := strings.ToLower(strings.TrimSpace(status))
	switch lower {
	case "ok":
		return true, false, false
	case "":
		return false, false, true
	case "error", "failed":
		return false, true, false
	default:
		if strings.HasPrefix(lower, "failed") {
			return false, true, false
		}
		return false, false, true
	}
}

func toolResultPayloadHasMetaKey(payload []byte) bool {
	var obj map[string]json.RawMessage
	if json.Unmarshal(payload, &obj) != nil {
		return false
	}
	_, ok := obj["meta"]
	return ok
}

func perMille(n, total int) int {
	if total <= 0 {
		return 0
	}
	return (n*1000 + total/2) / total
}

// accumulateToolEvidence updates categories for one tool_result; same rules as BuildActivity (A2.9-3).
func accumulateToolEvidence(event sessions.Event, out *ActivityToolCategories) {
	if event.Type != sessions.EventToolResult {
		return
	}
	if !validObjectPayload(event.Payload) {
		out.Unclassified++
		return
	}
	var payload toolResultPayload
	if json.Unmarshal(event.Payload, &payload) != nil {
		out.Unclassified++
		return
	}
	switch strings.ToLower(strings.TrimSpace(payload.Status)) {
	case "ok":
		return
	case "":
		out.Unclassified++
	default:
		if !toolResultPayloadHasMetaKey(event.Payload) {
			out.Unclassified++
			return
		}
		if cat := classifyToolResult(payload.Status, payload.Meta); cat != "" {
			out.add(cat)
		}
	}
}

func countToolEvidence(events []sessions.Event) ActivityToolCategories {
	var out ActivityToolCategories
	for _, event := range events {
		accumulateToolEvidence(event, &out)
	}
	return out
}

func activityWindowDaysUTC(since string, now time.Time) (currentFrom, currentTo, prevFrom, prevTo string, ok bool) {
	since = strings.TrimSpace(since)
	if since == "" {
		return "", "", "", "", false
	}
	start, err := time.Parse("2006-01-02", since)
	if err != nil {
		return "", "", "", "", false
	}
	start = start.UTC()
	end := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	if now.Location() != time.UTC {
		end = time.Date(now.In(time.UTC).Year(), now.In(time.UTC).Month(), now.In(time.UTC).Day(), 0, 0, 0, 0, time.UTC)
	}
	n := int(end.Sub(start).Hours()/24) + 1
	if n < 1 {
		n = 1
	}
	prevEnd := start.AddDate(0, 0, -1)
	prevStart := start.AddDate(0, 0, -n)
	return since, end.Format("2006-01-02"), prevStart.Format("2006-01-02"), prevEnd.Format("2006-01-02"), true
}

func eventsInUTCDateRange(events []sessions.Event, from, to string) []sessions.Event {
	out := make([]sessions.Event, 0)
	for _, event := range events {
		d := eventUTCDate(event.CreatedAt)
		if d == "" {
			continue
		}
		if d >= from && d <= to {
			out = append(out, event)
		}
	}
	return out
}

func eventUTCDate(createdAt string) string {
	if parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(createdAt)); err == nil {
		return parsed.UTC().Format("2006-01-02")
	}
	if len(createdAt) >= 10 {
		return createdAt[:10]
	}
	return ""
}

func buildActivityTrend(currentEvents, previousEvents []sessions.Event, since string, now time.Time) *ActivityTrend {
	curFrom, curTo, prevFrom, prevTo, ok := activityWindowDaysUTC(since, now)
	if !ok {
		return nil
	}
	if len(previousEvents) == 0 {
		return nil
	}
	current := countToolEvidence(currentEvents)
	previous := countToolEvidence(previousEvents)
	trend := &ActivityTrend{
		From:         curFrom,
		To:           curTo,
		PreviousFrom: prevFrom,
		PreviousTo:   prevTo,
		Confidence:   "high",
		Categories:   map[string]ActivityTrendCell{},
	}
	currentTotal := current.SandboxPolicy + current.SandboxLikely + current.NonzeroExit + current.Cancelled + current.ToolError + current.Unclassified
	prevTotal := previous.SandboxPolicy + previous.SandboxLikely + previous.NonzeroExit + previous.Cancelled + previous.ToolError + previous.Unclassified
	if currentTotal < ActivityTrendMinResults || prevTotal < ActivityTrendMinResults {
		trend.Confidence = "low"
	}
	if perMille(current.Unclassified, currentTotal) > ActivityTrendUnclassifiedMax ||
		perMille(previous.Unclassified, prevTotal) > ActivityTrendUnclassifiedMax {
		trend.Confidence = "low"
	}
	for _, cat := range activityTrendCategoryOrder {
		curN, prevN := categoryCount(current, cat), categoryCount(previous, cat)
		cell := ActivityTrendCell{
			Current:          curN,
			Previous:         prevN,
			Delta:            curN - prevN,
			CurrentPerMille:  perMille(curN, currentTotal),
			PreviousPerMille: perMille(prevN, prevTotal),
		}
		cell.DeltaPerMille = cell.CurrentPerMille - cell.PreviousPerMille
		trend.Categories[activityTrendKey(cat)] = cell
	}
	return trend
}

func categoryCount(c ActivityToolCategories, cat ActivityToolCategory) int {
	switch cat {
	case ToolSandboxPolicy:
		return c.SandboxPolicy
	case ToolSandboxLikely:
		return c.SandboxLikely
	case ToolNonzeroExit:
		return c.NonzeroExit
	case ToolCancelled:
		return c.Cancelled
	case ToolToolError:
		return c.ToolError
	case ToolUnclassified:
		return c.Unclassified
	default:
		return 0
	}
}
