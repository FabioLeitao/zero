package usage

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Twigpine/zero/internal/sessions"
)

func meta(m map[string]string) map[string]string {
	return m
}

func TestD2_9_22_OutputWordMetaDoesNotClassify(t *testing.T) {
	payload := `{"status":"error","output":"retrieved meta field from logs but no structured meta"}`
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", payload),
	}
	activity := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)})
	if activity.ToolEvidence.Unclassified != 1 || activity.ToolEvidence.ToolError != 0 {
		t.Fatalf("evidence = %+v, want unclassified=1 toolError=0", activity.ToolEvidence)
	}
}

func TestD2_9_TrendMatchesToolEvidenceWithoutMeta(t *testing.T) {
	now := time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)
	all := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-17T10:00:00Z", `{"status":"ok"}`),
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","output":"x"}`),
	}
	current := filterEventsForTest(all, "2026-11-18")
	got := BuildActivity(current, ActivityOptions{Now: now, Since: "2026-11-18", AllEvents: all})
	if got.ToolEvidence.Unclassified != 1 {
		t.Fatalf("toolEvidence = %+v, want unclassified=1", got.ToolEvidence)
	}
	if got.Trend == nil {
		t.Fatal("expected trend")
	}
	cell := got.Trend.Categories["unclassified"]
	if cell.Current != 1 || cell.Previous != 0 {
		t.Fatalf("trend unclassified current=%d previous=%d, want 1/0", cell.Current, cell.Previous)
	}
	if got.Trend.Categories["tool_error"].Current != 0 {
		t.Fatalf("trend tool_error current=%d, want 0 for legacy error without meta", got.Trend.Categories["tool_error"].Current)
	}
}

func TestD2_9_1_TrendWindowPremise(t *testing.T) {
	now := time.Date(2026, 11, 18, 15, 0, 0, 0, time.UTC)
	all := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-14T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`),
		activityEvent("s", "tool_result", "2026-11-16T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`),
		activityEvent("s", "tool_result", "2026-11-17T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`),
	}
	current := filterEventsForTest(all, "2026-11-16")
	got := BuildActivity(current, ActivityOptions{
		Now:       now,
		Since:     "2026-11-16",
		AllEvents: all,
	})
	if got.Trend == nil {
		t.Fatal("D2.9-1: expected trend")
	}
	if got.Trend.PreviousFrom != "2026-11-13" || got.Trend.PreviousTo != "2026-11-15" {
		t.Fatalf("D2.9-1 previous window = %s..%s, want 2026-11-13..2026-11-15", got.Trend.PreviousFrom, got.Trend.PreviousTo)
	}
	if got.ToolEvidence.NonzeroExit != 2 {
		t.Fatalf("D2.9-1 current counts include 11-16/17 only: %+v", got.ToolEvidence)
	}
}

func filterEventsForTest(events []sessions.Event, since string) []sessions.Event {
	out := make([]sessions.Event, 0, len(events))
	for _, event := range events {
		if eventUTCDate(event.CreatedAt) >= since {
			out = append(out, event)
		}
	}
	return out
}

func TestD2_9_2_SandboxPolicy(t *testing.T) {
	for _, refusal := range []string{"sandbox_denied", "sandbox_approval_required"} {
		got := classifyToolResult("error", meta(map[string]string{"policy_refusal": refusal}))
		if got != ToolSandboxPolicy {
			t.Fatalf("refusal %q = %q, want sandbox_policy", refusal, got)
		}
	}
}

func TestD2_9_3_PermissionRefusalIsToolError(t *testing.T) {
	got := classifyToolResult("error", meta(map[string]string{"policy_refusal": "permission_required"}))
	if got != ToolToolError {
		t.Fatalf("got %q, want tool_error", got)
	}
}

func TestD2_9_4_SandboxLikely(t *testing.T) {
	got := classifyToolResult("error", meta(map[string]string{"sandbox_likely_denied": "true"}))
	if got != ToolSandboxLikely {
		t.Fatalf("got %q, want sandbox_likely", got)
	}
	got = classifyToolResult("error", meta(map[string]string{"sandbox_denial_reason": "network"}))
	if got != ToolSandboxLikely {
		t.Fatalf("denial reason got %q, want sandbox_likely", got)
	}
	if classifyToolResult("error", meta(map[string]string{"sandbox_likely_denied": "false"})) == ToolSandboxLikely {
		t.Fatal("false sandbox_likely_denied must not classify as sandbox_likely")
	}
}

func TestD2_9_5_NonzeroExitNeutral(t *testing.T) {
	got := classifyToolResult("error", meta(map[string]string{"exit_code": "1"}))
	if got != ToolNonzeroExit {
		t.Fatalf("got %q, want nonzero_exit", got)
	}
}

func TestD2_9_6_ExitCodeMinusOneToolError(t *testing.T) {
	got := classifyToolResult("error", meta(map[string]string{"exit_code": "-1"}))
	if got != ToolToolError {
		t.Fatalf("got %q, want tool_error", got)
	}
}

func TestD2_9_7_CancelledBeforeExitCode(t *testing.T) {
	got := classifyToolResult("error", meta(map[string]string{"interrupted": "true", "exit_code": "1"}))
	if got != ToolCancelled {
		t.Fatalf("got %q, want cancelled", got)
	}
}

func TestD2_9_8_OutputDoesNotClassify(t *testing.T) {
	metaPart := map[string]string{"exit_code": "1"}
	a := classifyToolResult("error", meta(metaPart))
	b := classifyToolResult("error", meta(metaPart))
	if a != b || a != ToolNonzeroExit {
		t.Fatalf("same meta must classify alike: %q vs %q", a, b)
	}
}

func TestD2_9_9_UnclassifiedUnknownStatus(t *testing.T) {
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"weird"}`),
	}
	got := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)})
	if got.Tools.Error != 1 || got.Tools.Unknown != 0 || got.ToolEvidence.Unclassified != 1 {
		t.Fatalf("unknown status counts: tools=%+v evidence=%+v", got.Tools, got.ToolEvidence)
	}
	if classifyToolResult("weird", nil) != ToolUnclassified {
		t.Fatal("weird status should classify unclassified")
	}
}

func TestD2_9_10_BuildActivityEvidenceInvariants(t *testing.T) {
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"ok"}`),
		activityEvent("s", "tool_result", "2026-11-18T10:00:01Z", `{"status":"error","meta":{"policy_refusal":"sandbox_denied"}}`),
		activityEvent("s", "tool_result", "2026-11-18T10:00:02Z", `{"status":"error","meta":{"exit_code":"1"}}`),
		activityEvent("s", "tool_result", "2026-11-18T10:00:03Z", `{"status":"mystery"}`),
	}
	got := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 12, 0, 0, 0, time.UTC)})
	wantEvidence := ActivityToolCategories{SandboxPolicy: 1, SandboxLikely: 0, NonzeroExit: 1, Cancelled: 0, ToolError: 0, Unclassified: 1}
	if !reflect.DeepEqual(got.ToolEvidence, wantEvidence) {
		t.Fatalf("evidence = %+v, want %+v", got.ToolEvidence, wantEvidence)
	}
	sum := got.ToolEvidence.SandboxPolicy + got.ToolEvidence.SandboxLikely + got.ToolEvidence.NonzeroExit +
		got.ToolEvidence.Cancelled + got.ToolEvidence.ToolError + got.ToolEvidence.Unclassified
	if sum != got.Tools.Error+got.Tools.Unknown {
		t.Fatalf("I1 failed: categories=%d tools err+unk=%d", sum, got.Tools.Error+got.Tools.Unknown)
	}
}

func TestD2_9_11_BuildActivityOrderIndependent(t *testing.T) {
	e1 := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`),
		activityEvent("s", "tool_result", "2026-11-18T10:00:01Z", `{"status":"error","meta":{"policy_refusal":"sandbox_denied"}}`),
	}
	e2 := []sessions.Event{e1[1], e1[0]}
	opts := ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)}
	a := BuildActivity(e1, opts)
	before := append([]sessions.Event(nil), e1...)
	c := BuildActivity(e2, opts)
	if !reflect.DeepEqual(a.ToolEvidence, c.ToolEvidence) {
		t.Fatalf("order changed evidence: %+v vs %+v", a.ToolEvidence, c.ToolEvidence)
	}
	if !reflect.DeepEqual(e1, before) {
		t.Fatal("BuildActivity modified input")
	}
}

func TestD2_9_12_OldEventsWithoutMeta(t *testing.T) {
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2020-01-01T10:00:00Z", `{"status":"error"}`),
	}
	got := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)})
	if got.Trend != nil {
		t.Fatal("trend must be nil without Since")
	}
	if got.ToolEvidence.ToolError+got.ToolEvidence.Unclassified != got.Tools.Error+got.Tools.Unknown {
		t.Fatal("categories must close with error+unknown")
	}
}

func TestD2_9_13_TrendArithmetic(t *testing.T) {
	now := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	cur := make([]sessions.Event, 20)
	prev := make([]sessions.Event, 20)
	for i := range cur {
		cur[i] = activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`)
	}
	for i := range prev {
		prev[i] = activityEvent("s", "tool_result", "2026-11-16T10:00:00Z", `{"status":"error","meta":{"policy_refusal":"sandbox_denied"}}`)
	}
	all := append(append([]sessions.Event{}, prev...), cur...)
	got := BuildActivity(cur, ActivityOptions{Now: now, Since: "2026-11-17", AllEvents: all})
	if got.Trend == nil || got.Trend.Confidence != "high" {
		t.Fatalf("trend=%+v", got.Trend)
	}
	cell := got.Trend.Categories["nonzero_exit"]
	if cell.Current != 20 || cell.Previous != 0 || cell.Delta != 20 {
		t.Fatalf("nonzero_exit cell=%+v", cell)
	}
	if cell.CurrentPerMille != perMille(20, 20) {
		t.Fatalf("current per-mille=%d", cell.CurrentPerMille)
	}
}

func TestD2_9_14_LowConfidenceSmallSample(t *testing.T) {
	now := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	cur := make([]sessions.Event, 19)
	for i := range cur {
		cur[i] = activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`)
	}
	prev := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-16T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`),
	}
	all := append(prev, cur...)
	got := BuildActivity(cur, ActivityOptions{Now: now, Since: "2026-11-17", AllEvents: all})
	if got.Trend == nil || got.Trend.Confidence != "low" {
		t.Fatalf("expected low confidence, trend=%+v", got.Trend)
	}
}

func TestD2_9_15_HighUnclassifiedLowConfidence(t *testing.T) {
	now := time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)
	cur := make([]sessions.Event, 20)
	for i := range cur {
		cur[i] = activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"weird"}`)
	}
	prev := make([]sessions.Event, 20)
	for i := range prev {
		prev[i] = activityEvent("s", "tool_result", "2026-11-16T10:00:00Z", `{"status":"error","meta":{"exit_code":"1"}}`)
	}
	all := append(prev, cur...)
	got := BuildActivity(cur, ActivityOptions{Now: now, Since: "2026-11-17", AllEvents: all})
	if got.Trend == nil || got.Trend.Confidence != "low" {
		t.Fatalf("expected low confidence for high unclassified, trend=%+v", got.Trend)
	}
}

func TestD2_9_21_NoEventTextInOutput(t *testing.T) {
	secret := "super-secret-token"
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","output":"`+secret+`","meta":{"exit_code":"1"}}`),
	}
	got := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)})
	encoded, err := json.Marshal(got)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), secret) {
		t.Fatal("output text leaked into activity JSON")
	}
}

func TestD2_9_MetaNullIsAbsent(t *testing.T) {
	events := []sessions.Event{
		activityEvent("s", "tool_result", "2026-11-18T10:00:00Z", `{"status":"error","meta":null}`),
	}
	got := BuildActivity(events, ActivityOptions{Now: time.Date(2026, 11, 18, 0, 0, 0, 0, time.UTC)})
	if got.ToolEvidence.Unclassified != 1 || got.ToolEvidence.ToolError != 0 {
		t.Fatalf("meta:null evidence=%+v, want unclassified=1", got.ToolEvidence)
	}
}

func TestD2_9_ExitCodeZeroIsUnclassified(t *testing.T) {
	if cat := classifyToolResult("error", map[string]string{"exit_code": "0"}); cat != ToolUnclassified {
		t.Fatalf("exit_code 0 => %q, want unclassified", cat)
	}
}

func TestD2_9_MetaBoolTrueRejectsYes(t *testing.T) {
	if metaBoolTrue(map[string]string{"interrupted": "yes"}, "interrupted") {
		t.Fatal(`metaBoolTrue must reject "yes" (strconv.ParseBool)`)
	}
	if !metaBoolTrue(map[string]string{"interrupted": "true"}, "interrupted") {
		t.Fatal(`metaBoolTrue must accept "true"`)
	}
}
