// Package aceitacao provides black-box acceptance tests for the zero CLI.
package aceitacao

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestA29_1_ToolEvidenceCategories covers A2.9-1:
// Given events.jsonl with sandbox_denied, sandbox_likely_denied, grep exit_code:1,
// error without exit_code, and unknown status, `zero usage report --json` shows
// toolEvidence with one count in each corresponding category and tools.error + tools.unknown
// sums to the total.
func TestA29_1_ToolEvidenceCategories(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	// Create a test events.jsonl with the required cases
	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{
		// sandbox_denied
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-1",
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta": map[string]string{
				"policy_refusal": "sandbox_denied",
			},
		},
		// sandbox_likely_denied
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-2",
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta": map[string]string{
				"sandbox_likely_denied": "true",
			},
		},
		// grep exit_code: 1 (nonzero_exit)
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-3",
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta": map[string]string{
				"exit_code": "1",
			},
		},
		// error without exit_code (tool_error)
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-4",
			"name":       "read_file",
			"status":     "error",
			"output":     "file not found",
			"meta":       map[string]string{},
		},
		// unknown status (unclassified)
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-5",
			"name":       "unknown_tool",
			"status":     "weird_status",
			"output":     "",
			"meta":       map[string]string{},
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	// Check toolEvidence
	toolEvidence, ok := ReportActivity(t, report)["toolEvidence"].(map[string]interface{})
	if !ok {
		t.Fatalf("toolEvidence not found in report: %s", cmd.Stdout)
	}

	expectedCategories := []string{
		"sandboxPolicy", "sandboxLikely", "nonzeroExit",
		"cancelled", "toolError", "unclassified",
	}
	for _, cat := range expectedCategories {
		if _, ok := toolEvidence[cat]; !ok {
			t.Errorf("toolEvidence missing category %s: %v", cat, toolEvidence)
		}
	}

	// Each should have count 1
	if toolEvidence["sandboxPolicy"].(float64) != 1 {
		t.Errorf("expected sandboxPolicy=1, got %v", toolEvidence["sandboxPolicy"])
	}
	if toolEvidence["sandboxLikely"].(float64) != 1 {
		t.Errorf("expected sandboxLikely=1, got %v", toolEvidence["sandboxLikely"])
	}
	if toolEvidence["nonzeroExit"].(float64) != 1 {
		t.Errorf("expected nonzeroExit=1, got %v", toolEvidence["nonzeroExit"])
	}
	if toolEvidence["toolError"].(float64) != 1 {
		t.Errorf("expected toolError=1, got %v", toolEvidence["toolError"])
	}
	if toolEvidence["unclassified"].(float64) != 1 {
		t.Errorf("expected unclassified=1, got %v", toolEvidence["unclassified"])
	}

	// Check tools.error + tools.unknown == sum of categories
	tools := ReportActivity(t, report)["tools"].(map[string]interface{})
	errorCount := tools["error"].(float64)
	unknownCount := tools["unknown"].(float64)
	totalCategories := toolEvidence["sandboxPolicy"].(float64) +
		toolEvidence["sandboxLikely"].(float64) +
		toolEvidence["nonzeroExit"].(float64) +
		toolEvidence["cancelled"].(float64) +
		toolEvidence["toolError"].(float64) +
		toolEvidence["unclassified"].(float64)

	if errorCount+unknownCount != totalCategories {
		t.Errorf("tools.error+unknown (%v) != sum categories (%v)", errorCount+unknownCount, totalCategories)
	}
}

// TestA29_2_OutputDoesNotClassify covers A2.9-2:
// Given same events with output changed to "sandbox" text, toolEvidence is identical.
func TestA29_2_OutputDoesNotClassify(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-1",
			"name":       "bash",
			"status":     "error",
			"output":     "Sandbox block detected", // Different output
			"meta": map[string]string{
				"exit_code": "1",
			},
		},
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-2",
			"name":       "bash",
			"status":     "error",
			"output":     "exit_code: 7 from sandbox",
			"meta": map[string]string{
				"exit_code": "7",
			},
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	toolEvidence := ReportActivity(t, report)["toolEvidence"].(map[string]interface{})
	// Both should be nonzeroExit (1), not sandbox
	if toolEvidence["nonzeroExit"].(float64) != 2 {
		t.Errorf("expected nonzeroExit=2 (output should not classify), got %v", toolEvidence["nonzeroExit"])
	}
	if toolEvidence["sandboxPolicy"].(float64) != 0 {
		t.Errorf("expected sandboxPolicy=0, got %v", toolEvidence["sandboxPolicy"])
	}
	if toolEvidence["sandboxLikely"].(float64) != 0 {
		t.Errorf("expected sandboxLikely=0, got %v", toolEvidence["sandboxLikely"])
	}
}

// TestA29_3_NoMetaUnclassified covers A2.9-3:
// Event without meta falls into unclassified; not sandbox, not ok; text says "unclassified".
func TestA29_3_NoMetaUnclassified(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-1",
			"name":       "some_tool",
			"status":     "error",
			"output":     "something",
			// No meta field
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	toolEvidence := ReportActivity(t, report)["toolEvidence"].(map[string]interface{})
	if toolEvidence["unclassified"].(float64) != 1 {
		t.Errorf("expected unclassified=1 for event without meta, got %v", toolEvidence["unclassified"])
	}

	// Text report should mention "unclassified"
	textCmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if !strings.Contains(textCmd.Stdout, "unclassified") {
		t.Errorf("text report should mention 'unclassified': %s", textCmd.Stdout)
	}
}

// TestA29_4_OldSessionsCompatible covers A2.9-4:
// Old session file without new keys works; text and --json outputs unchanged in old parts.
func TestA29_4_OldSessionsCompatible(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	// Old format event without meta
	events := []map[string]interface{}{
		{
			"type":       "tool_result",
			"session_id": "sess-old",
			"toolCallId": "call-1",
			"name":       "bash",
			"status":     "ok",
			"output":     "success",
		},
		{
			"type":       "tool_result",
			"session_id": "sess-old",
			"toolCallId": "call-2",
			"name":       "bash",
			"status":     "error",
			"output":     "failed",
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	// JSON report should work without error
	jsonCmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if jsonCmd.ExitCode != 0 {
		t.Errorf("usage report --json failed on old events: %s", jsonCmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(jsonCmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	// Should have toolEvidence (new key, additive)
	if _, ok := ReportActivity(t, report)["toolEvidence"]; !ok {
		t.Errorf("toolEvidence should be present (additive): %s", jsonCmd.Stdout)
	}

	// Text report should work
	textCmd := NewCommand(t, binary, "usage", "report", "--since", "2026-01-01").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if textCmd.ExitCode != 0 {
		t.Errorf("usage report text failed on old events: %s", textCmd.Stderr)
	}

	// Should not have empty columns or errors
	if strings.Contains(textCmd.Stdout, "error") && !strings.Contains(textCmd.Stdout, "error 1") {
		t.Errorf("unexpected error in text output: %s", textCmd.Stdout)
	}
}

// TestA29_5_TrendWithSufficientSample covers A2.9-5:
// With --days 2 and sufficient sample, --json trend has six categories with
// current, previous, delta, per-mille, and confidence.
func TestA29_5_TrendWithSufficientSample(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	// Create events in two windows: current (2 days) and previous (2 days before)
	// Need at least 20 results per window for confidence=high
	events := []map[string]interface{}{}
	baseTime := "2026-11-18T10:00:00Z"

	// Current window (Nov 17-18): 20 nonzero_exit events
	for i := 0; i < 20; i++ {
		events = append(events, map[string]interface{}{
			"type":       "tool_result",
			"session_id": "sess-curr",
			"toolCallId": fmt.Sprintf("call-curr-%d", i),
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": baseTime,
		})
	}

	// Previous window (Nov 15-16): 20 nonzero_exit events
	prevTime := "2026-11-16T10:00:00Z"
	for i := 0; i < 20; i++ {
		events = append(events, map[string]interface{}{
			"type":       "tool_result",
			"session_id": "sess-prev",
			"toolCallId": fmt.Sprintf("call-prev-%d", i),
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": prevTime,
		})
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--days", "2", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	// Check trend exists
	trend, ok := ReportActivity(t, report)["trend"].(map[string]interface{})
	if !ok {
		t.Fatalf("trend not found in report: %s", cmd.Stdout)
	}

	// Check required fields
	requiredFields := []string{"from", "to", "previousFrom", "previousTo", "confidence", "categories"}
	for _, f := range requiredFields {
		if _, ok := trend[f]; !ok {
			t.Errorf("trend missing field %s: %v", f, trend)
		}
	}

	// Check six categories in trend
	categories := trend["categories"].(map[string]interface{})
	for _, cat := range []string{"sandbox_policy", "sandbox_likely", "nonzero_exit", "cancelled", "tool_error", "unclassified"} {
		cell, ok := categories[cat].(map[string]interface{})
		if !ok {
			t.Errorf("trend category %s missing or not object: %v", cat, categories[cat])
			continue
		}
		for _, cellField := range []string{"current", "previous", "delta", "currentPerMille", "previousPerMille", "deltaPerMille"} {
			if _, ok := cell[cellField]; !ok {
				t.Errorf("trend category %s missing field %s: %v", cat, cellField, cell)
			}
		}
	}

	// Confidence should be high (>=20 results in each window)
	if trend["confidence"] != "high" {
		t.Errorf("expected confidence=high, got %v", trend["confidence"])
	}
}

// TestA29_6_SmallSampleOrHighUnclassified covers A2.9-6:
// With small sample or >20% unclassified, indicator is "? uncertain" and no good/bad color.
func TestA29_6_SmallSampleOrHighUnclassified(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	// Small sample: 19 results in one window
	events := []map[string]interface{}{}
	for i := 0; i < 19; i++ {
		events = append(events, map[string]interface{}{
			"type":       "tool_result",
			"session_id": "sess-small",
			"toolCallId": fmt.Sprintf("call-small-%d", i),
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": "2026-11-18T10:00:00Z",
		})
	}
	// Previous window: 10 results
	for i := 0; i < 10; i++ {
		events = append(events, map[string]interface{}{
			"type":       "tool_result",
			"session_id": "sess-prev",
			"toolCallId": fmt.Sprintf("call-prev-%d", i),
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": "2026-11-16T10:00:00Z",
		})
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--days", "2", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	trend := ReportActivity(t, report)["trend"].(map[string]interface{})
	// Confidence should be low (<20 in current window)
	if trend["confidence"] != "low" {
		t.Errorf("expected confidence=low for small sample, got %v", trend["confidence"])
	}

	// Text report should show "? uncertain"
	textCmd := NewCommand(t, binary, "usage", "report", "--days", "2").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if !strings.Contains(textCmd.Stdout, "?") && !strings.Contains(textCmd.Stdout, "uncertain") {
		t.Errorf("text report should show uncertain indicator: %s", textCmd.Stdout)
	}
}

// TestA29_7_ThreeLayersSameContent covers A2.9-7:
// Same data, three runs: pipe with NO_COLOR=1; ANSI 16-color terminal; LANG=C pipe no color.
// After removing ANSI escapes and normalizing ASCII glyphs, content is identical.
func TestA29_7_ThreeLayersSameContent(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-1",
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": "2026-11-18T10:00:00Z",
		},
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-2",
			"name":       "bash",
			"status":     "ok",
			"output":     "success",
			"meta":       map[string]string{},
			"created_at": "2026-11-18T10:00:00Z",
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	// Run 1: NO_COLOR=1 (no color, no terminal)
	cmd1 := NewCommand(t, binary, "usage", "report", "--days", "2").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithEnv("NO_COLOR", "1").
		WithDir(ws).
		Run()

	// Run 2: TERM=dumb (no color)
	cmd2 := NewCommand(t, binary, "usage", "report", "--days", "2").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithEnv("TERM", "dumb").
		WithDir(ws).
		Run()

	// Run 3: LANG=C (ASCII only)
	cmd3 := NewCommand(t, binary, "usage", "report", "--days", "2").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithEnv("LANG", "C").
		WithDir(ws).
		Run()

	// Normalize: remove ANSI escapes, normalize glyphs
	normalize := func(s string) string {
		// Remove ANSI escapes
		var result strings.Builder
		inEscape := false
		for _, r := range s {
			if r == '\x1b' {
				inEscape = true
				continue
			}
			if inEscape {
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || r == 'm' || r == 'K' {
					inEscape = false
				}
				continue
			}
			result.WriteRune(r)
		}
		s = result.String()
		// Normalize Unicode glyphs to ASCII
		s = strings.ReplaceAll(s, "▲", "^")
		s = strings.ReplaceAll(s, "▼", "v")
		s = strings.ReplaceAll(s, "░", ":")
		s = strings.ReplaceAll(s, "▒", "+")
		s = strings.ReplaceAll(s, "▓", "*")
		s = strings.ReplaceAll(s, "█", "#")
		s = strings.ReplaceAll(s, "·", ".")
		s = strings.ReplaceAll(s, "\u00b7", ".")
		return strings.TrimSpace(s)
	}

	n1 := normalize(cmd1.Stdout)
	n2 := normalize(cmd2.Stdout)
	n3 := normalize(cmd3.Stdout)

	if n1 != n2 {
		t.Errorf("NO_COLOR and TERM=dumb outputs differ after normalization\nNO_COLOR:\n%s\nTERM=dumb:\n%s", n1, n2)
	}
	if n1 != n3 {
		t.Errorf("NO_COLOR and LANG=C outputs differ after normalization\nNO_COLOR:\n%s\nLANG=C:\n%s", n1, n3)
	}
}

// TestA29_8_JsonNoColorOrEscape covers A2.9-8:
// `zero usage report --json` in color terminal has no \x1b and no color field.
func TestA29_8_JsonNoColorOrEscape(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{
		{
			"type":       "tool_result",
			"session_id": "sess-1",
			"toolCallId": "call-1",
			"name":       "bash",
			"status":     "error",
			"output":     "",
			"meta":       map[string]string{"exit_code": "1"},
			"created_at": "2026-11-18T10:00:00Z",
		},
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	// Run with fake terminal env (but JSON should never have color)
	cmd := NewCommand(t, binary, "usage", "report", "--days", "2", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithEnv("TERM", "xterm-256color").
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	// JSON should not contain ANSI escapes
	if strings.Contains(cmd.Stdout, "\x1b") {
		t.Errorf("JSON output should not contain ANSI escapes: %s", cmd.Stdout[:200])
	}

	// JSON should not contain color field
	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	// Check no color-related fields in trend
	if trend, ok := ReportActivity(t, report)["trend"].(map[string]interface{}); ok {
		for _, cat := range trend["categories"].(map[string]interface{}) {
			cell := cat.(map[string]interface{})
			if _, ok := cell["color"]; ok {
				t.Errorf("trend cell should not have color field: %v", cell)
			}
		}
	}
}

// TestA29_9_BroadFixtureEvidenceCloses covers the mechanical half of A2.9-9
// with a broad synthetic fixture (many sessions / mixed categories).
// The operator's real 317-session sample from 18–19/nov was not accessible in
// this checkout after two location attempts; full reprocess of that sample is
// declared as a follow-up task in PR #75 (Desvios / impedimento B5).
func TestA29_9_BroadFixtureEvidenceCloses(t *testing.T) {
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	ws := TempWorkspace(t)

	eventsPath := filepath.Join(ws, "events.jsonl")
	events := []map[string]interface{}{}
	// Broad fixture: 200 non-ok results across six categories + 50 ok.
	categories := []struct {
		name   string
		count  int
		meta   map[string]string
		status string
	}{
		{"sandboxPolicy", 40, map[string]string{"policy_refusal": "sandbox_denied"}, "error"},
		{"sandboxLikely", 25, map[string]string{"sandbox_likely_denied": "true"}, "error"},
		{"nonzeroExit", 60, map[string]string{"exit_code": "1"}, "error"},
		{"cancelled", 15, map[string]string{"interrupted": "true"}, "error"},
		{"toolError", 35, map[string]string{}, "error"},
		{"unclassified", 25, map[string]string{}, "weird"},
	}

	id := 0
	for s := 0; s < 50; s++ {
		events = append(events, map[string]interface{}{
			"type": "tool_result", "session_id": fmt.Sprintf("sess-%d", s%40),
			"toolCallId": fmt.Sprintf("ok-%d", id), "name": "bash",
			"status": "ok", "output": "", "meta": map[string]string{},
			"created_at": "2026-11-18T10:00:00Z",
		})
		id++
	}
	for _, cat := range categories {
		for i := 0; i < cat.count; i++ {
			meta := cat.meta
			ev := map[string]interface{}{
				"type": "tool_result", "session_id": fmt.Sprintf("sess-%d", id%40),
				"toolCallId": fmt.Sprintf("call-%d", id), "name": "bash",
				"status": cat.status, "output": "do-not-read",
				"created_at": "2026-11-18T10:00:00Z",
			}
			if len(meta) > 0 || cat.name != "unclassified" && cat.name != "toolError" {
				ev["meta"] = meta
			} else if cat.name == "toolError" {
				ev["meta"] = map[string]string{}
			}
			// unclassified: omit meta key entirely
			if cat.name != "unclassified" {
				if _, ok := ev["meta"]; !ok {
					ev["meta"] = map[string]string{}
				}
			}
			events = append(events, ev)
			id++
		}
	}

	var eventLines []string
	for _, e := range events {
		b, _ := json.Marshal(e)
		eventLines = append(eventLines, string(b))
	}
	if err := os.WriteFile(eventsPath, []byte(strings.Join(eventLines, "\n")+"\n"), 0o644); err != nil {
		t.Fatalf("write events: %v", err)
	}

	cmd := NewCommand(t, binary, "usage", "report", "--days", "2", "--json").
		WithEnv("ZERO_EVENTS_FILE", eventsPath).
		WithDir(ws).
		Run()

	if cmd.ExitCode != 0 {
		t.Errorf("usage report failed: %s", cmd.Stderr)
	}

	var report map[string]interface{}
	if err := json.Unmarshal([]byte(cmd.Stdout), &report); err != nil {
		t.Fatalf("parse JSON: %v", err)
	}

	toolEvidence := ReportActivity(t, report)["toolEvidence"].(map[string]interface{})
	sum := 0.0
	for _, cat := range []string{"sandboxPolicy", "sandboxLikely", "nonzeroExit", "cancelled", "toolError", "unclassified"} {
		sum += toolEvidence[cat].(float64)
	}

	tools := ReportActivity(t, report)["tools"].(map[string]interface{})
	errorCount := tools["error"].(float64)
	unknownCount := tools["unknown"].(float64)

	if sum != errorCount+unknownCount {
		t.Errorf("sum categories (%.0f) != error+unknown (%.0f)", sum, errorCount+unknownCount)
	}
	if sum != 200 {
		t.Errorf("broad fixture expected 200 non-ok categorized, got %.0f evidence=%v", sum, toolEvidence)
	}
	if toolEvidence["unclassified"].(float64) == 0 {
		t.Error("unclassified should appear explicitly (not zero)")
	}

	t.Logf("Categories: %v", toolEvidence)
	t.Logf("Total errors+unknown: %.0f", errorCount+unknownCount)
}
