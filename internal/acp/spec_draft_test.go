package acp

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/Twigpine/zero/internal/agent"
)

// TestACPSpecDraftIsAccepted tests D2.18-7: a new ACP session has spec-draft
// in AvailableModes, and session/set_mode and session/set_config_option with
// spec-draft are accepted.
func TestACPSpecDraftIsAccepted(t *testing.T) {
	h := newHarness(t, testDeps(t))
	defer h.stop()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var newRes NewSessionResult
	if err := h.client.Call(ctx, MethodSessionNew, NewSessionParams{Cwd: t.TempDir(), McpServers: []McpServer{}}, &newRes); err != nil {
		t.Fatalf("session/new: %v", err)
	}

	if newRes.Modes == nil || !slices.ContainsFunc(newRes.Modes.AvailableModes, func(m SessionMode) bool {
		return m.ID == string(agent.PermissionModeSpecDraft)
	}) {
		t.Errorf("session/new modes = %+v, want spec-draft among the available ones", newRes.Modes)
	}

	// Verify session/set_mode with spec-draft is accepted
	if err := h.client.Call(ctx, MethodSessionSetMode, SetSessionModeParams{
		SessionID: newRes.SessionID, ModeID: string(agent.PermissionModeSpecDraft),
	}, &SetSessionModeResult{}); err != nil {
		t.Fatalf("set_mode spec-draft: %v", err)
	}

	// Verify session/set_config_option with spec-draft is accepted
	var configured SetSessionConfigOptionResult
	if err := h.client.Call(ctx, MethodSessionSetConfigOption, SetSessionConfigOptionParams{
		SessionID: newRes.SessionID, ConfigID: configIDMode, Value: string(agent.PermissionModeSpecDraft),
	}, &configured); err != nil {
		t.Fatalf("set_config_option spec-draft: %v", err)
	}
}
