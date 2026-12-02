package cli

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/Twigpine/zero/internal/sessions"
)

func collectUsageDataFromEnv(store *sessions.Store, sessionFilter string, getenv func(string) string) (usageEventSet, error) {
	if getenv == nil {
		return collectUsageData(store, sessionFilter)
	}
	path := strings.TrimSpace(getenv("ZERO_EVENTS_FILE"))
	if path == "" {
		return collectUsageData(store, sessionFilter)
	}
	events, err := loadAcceptanceEventsFile(path)
	if err != nil {
		return usageEventSet{}, err
	}
	return usageEventSet{events: events}, nil
}

func loadAcceptanceEventsFile(path string) ([]sessions.Event, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	var events []sessions.Event
	scanner := bufio.NewScanner(file)
	lineNo := 0
	for scanner.Scan() {
		lineNo++
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			continue
		}
		event, err := parseAcceptanceEventLine(line)
		if err != nil {
			return nil, fmt.Errorf("ZERO_EVENTS_FILE line %d: %w", lineNo, err)
		}
		events = append(events, event)
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return events, nil
}

func parseAcceptanceEventLine(line string) (sessions.Event, error) {
	var raw map[string]json.RawMessage
	if err := json.Unmarshal([]byte(line), &raw); err != nil {
		return sessions.Event{}, err
	}
	typ := acceptanceStringField(raw, "type")
	if typ == "" {
		typ = acceptanceStringField(raw, "Type")
	}
	sessionID := acceptanceStringField(raw, "session_id")
	if sessionID == "" {
		sessionID = acceptanceStringField(raw, "sessionId")
	}
	if sessionID == "" {
		sessionID = "acceptance"
	}
	createdAt := acceptanceStringField(raw, "created_at")
	if createdAt == "" {
		createdAt = acceptanceStringField(raw, "createdAt")
	}
	if createdAt == "" {
		createdAt = "2026-11-18T10:00:00Z"
	}
	if _, ok := raw["payload"]; ok {
		var event sessions.Event
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			return sessions.Event{}, err
		}
		if event.SessionID == "" {
			event.SessionID = sessionID
		}
		if event.CreatedAt == "" {
			event.CreatedAt = createdAt
		}
		return event, nil
	}
	payload := map[string]any{}
	for _, key := range []string{"toolCallId", "name", "status", "output", "meta", "truncated", "redacted", "changedFiles"} {
		if rawVal, ok := raw[key]; ok {
			var anyVal any
			if err := json.Unmarshal(rawVal, &anyVal); err == nil {
				payload[key] = anyVal
			}
		}
	}
	payloadBytes, err := json.Marshal(payload)
	if err != nil {
		return sessions.Event{}, err
	}
	return sessions.Event{
		SessionID: sessionID,
		Type:      sessions.EventType(typ),
		CreatedAt: createdAt,
		Payload:   json.RawMessage(payloadBytes),
	}, nil
}

func acceptanceStringField(raw map[string]json.RawMessage, key string) string {
	rawVal, ok := raw[key]
	if !ok {
		return ""
	}
	var s string
	if err := json.Unmarshal(rawVal, &s); err != nil {
		return ""
	}
	return strings.TrimSpace(s)
}

func usageNowForEvents(deps appDeps, events []sessions.Event) time.Time {
	now := deps.now()
	if deps.getenv == nil {
		return now
	}
	if strings.TrimSpace(deps.getenv("ZERO_EVENTS_FILE")) == "" {
		return now
	}
	latest := time.Time{}
	for _, event := range events {
		if event.CreatedAt == "" {
			continue
		}
		parsed, err := time.Parse(time.RFC3339, strings.TrimSpace(event.CreatedAt))
		if err != nil {
			continue
		}
		if parsed.After(latest) {
			latest = parsed
		}
	}
	if latest.IsZero() {
		return now
	}
	return latest
}
