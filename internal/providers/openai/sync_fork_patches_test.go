package openai

import (
	"strings"
	"testing"

	"github.com/Twigpine/zero/internal/zeroruntime"
)

// D2.18-5: the fork holds usage back to attribute the served model, and upstream
// resends a request that is refused inside the stream. A chunk with usage has to
// count as an answer, or the resend bills the same turn twice.
func TestStreamResendAndServedModelAttribution(t *testing.T) {
	refusal := chatError(`"rate_limit_exceeded"`, "tokens")

	t.Run("usage then refusal is not resent", func(t *testing.T) {
		usage := `{"model":"vendor/real-a","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":1}}`
		collected, requests := streamTurns(t, false, []string{usage, refusal})
		if requests != 1 {
			t.Errorf("requests = %d, want 1", requests)
		}
		if collected.Usage.ResolvedModel != "vendor/real-a" || collected.Usage.PromptTokens != 10 {
			t.Errorf("usage = %+v, want 10 prompt tokens served by vendor/real-a", collected.Usage)
		}
		if !strings.HasPrefix(collected.Error, "rate limit error: ") {
			t.Errorf("error = %q, want a rate limit error", collected.Error)
		}
	})

	t.Run("model of a refused turn does not stick to the answer", func(t *testing.T) {
		refused := []string{`{"model":"vendor/real-a","choices":[]}`, refusal}
		answer := []string{chatText, `{"model":"vendor/real-b","choices":[],"usage":{"prompt_tokens":10,"completion_tokens":1}}`}
		collected, requests := streamTurns(t, false, refused, answer)
		if requests != 2 || collected.Error != "" {
			t.Errorf("error = %q after %d requests, want the answer to the second", collected.Error, requests)
		}
		if collected.Usage.ResolvedModel != "vendor/real-b" {
			t.Errorf("resolved model = %q, want vendor/real-b", collected.Usage.ResolvedModel)
		}
	})
}

// D2.18-6: responsePayload is the union of the fork's model and upstream's
// incomplete_details. "length" is also what a missing reason falls back to, so only
// the content_filter case notices when incomplete_details is no longer read.
func TestCodexIncompleteKeepsServedModelAndReason(t *testing.T) {
	for reason, want := range map[string]string{
		"max_output_tokens": zeroruntime.FinishReasonLength,
		"content_filter":    zeroruntime.FinishReasonContentFilter,
	} {
		t.Run(reason, func(t *testing.T) {
			collected, _ := streamTurns(t, true, []string{
				codexText,
				`{"type":"response.incomplete","response":{"id":"resp-1","status":"incomplete","model":"vendor/real-a","usage":{"input_tokens":10,"output_tokens":1},"incomplete_details":{"reason":"` + reason + `"}}}`,
			})
			if collected.Usage.ResolvedModel != "vendor/real-a" {
				t.Errorf("resolved model = %q, want vendor/real-a", collected.Usage.ResolvedModel)
			}
			if collected.FinishReason != want {
				t.Errorf("finish reason = %q, want %q", collected.FinishReason, want)
			}
		})
	}
}
