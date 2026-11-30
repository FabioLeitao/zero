// Package aceitacao provides black-box acceptance tests for the zero CLI.
package aceitacao

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestA213_1_UsageLimitOneRequest covers A2.13-1:
// Given fake gateway returning 429 with "The usage limit has been reached",
// zero makes ONE request and error appears in <1s, no 2/4/8/16/30s backoff sequence.
func TestA213_1_UsageLimitOneRequest(t *testing.T) {
	Pendente(t, "2.13")
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	// Create fake gateway that returns usage limit
	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(429)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"error":{"message":"The usage limit has been reached"}}`))
	}))
	defer server.Close()

	ws := TempWorkspace(t)

	// Configure zero to use fake gateway
	// This requires setting the provider base URL - depends on zero's config
	configDir := filepath.Join(ws, ".config", "zero")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	configContent := `provider:
  baseURL: "` + server.URL + `"
`
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	start := time.Now()
	cmd := NewCommand(t, binary, "exec", "--auto", "low", "test question").
		WithEnv("XDG_CONFIG_HOME", configDir).
		WithDir(ws).
		WithTimeout(10 * time.Second).
		Run()
	elapsed := time.Since(start)

	// Should have made exactly 1 request
	if requestCount != 1 {
		t.Errorf("expected 1 request to gateway, got %d", requestCount)
	}

	// Should complete in <1s (no 60s backoff)
	if elapsed > 2*time.Second {
		t.Errorf("expected completion in <1s (no backoff), took %v", elapsed)
	}

	// Should have error message
	if !strings.Contains(cmd.Stderr, "usage limit") && !strings.Contains(cmd.Stdout, "usage limit") {
		t.Errorf("expected usage limit error in output, stdout: %s, stderr: %s", cmd.Stdout, cmd.Stderr)
	}
}

// TestA213_2_ErrorMessageUnchanged covers A2.13-2:
// Same gateway, error message in TUI/log continues saying "rate limit error: ..."
// without new text, no secrets, no raw body.
func TestA213_2_ErrorMessageUnchanged(t *testing.T) {
	Pendente(t, "2.13")
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(429)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"error":{"message":"The usage limit has been reached"}}`))
	}))
	defer server.Close()

	ws := TempWorkspace(t)

	configDir := filepath.Join(ws, ".config", "zero")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	configContent := `provider:
  baseURL: "` + server.URL + `"
`
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cmd := NewCommand(t, binary, "exec", "--auto", "low", "test question").
		WithEnv("XDG_CONFIG_HOME", configDir).
		WithDir(ws).
		Run()

	// Error should contain "rate limit error:" (existing classification)
	output := cmd.Stdout + cmd.Stderr
	if !strings.Contains(output, "rate limit error:") {
		t.Errorf("expected 'rate limit error:' in output, got: %s", output)
	}

	// Should not contain raw body or new text
	if strings.Contains(output, `{"error":{"message"`) {
		t.Errorf("output should not contain raw JSON body: %s", output)
	}
}

// TestA213_3_Transient429StillRetries covers A2.13-3:
// Gateway returns 429 with "slow down": zero continues retrying and only gives up
// after 6 attempts as before - fix didn't kill legitimate retry.
func TestA213_3_Transient429StillRetries(t *testing.T) {
	Pendente(t, "2.13")
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	requestCount := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestCount++
		w.WriteHeader(429)
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(`{"error":{"message":"slow down"}}`))
	}))
	defer server.Close()

	ws := TempWorkspace(t)

	configDir := filepath.Join(ws, ".config", "zero")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatalf("mkdir config: %v", err)
	}
	configContent := `provider:
  baseURL: "` + server.URL + `"
`
	if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
		t.Fatalf("write config: %v", err)
	}

	cmd := NewCommand(t, binary, "exec", "--auto", "low", "test question").
		WithEnv("XDG_CONFIG_HOME", configDir).
		WithDir(ws).
		WithTimeout(10 * time.Second).
		Run()

	// Should have retried 6 times (defaultMaxRetryAttempts)
	if requestCount != 6 {
		t.Errorf("expected 6 requests for transient 429, got %d", requestCount)
	}

	// Should eventually fail
	if cmd.ExitCode == 0 {
		t.Error("expected failure after 6 retries")
	}
}

// TestA213_4_VariousNormalization covers A2.13-4:
// Phrase with different case, spaces, control chars: zero doesn't retry.
// Similar message without exact phrase: zero retries.
func TestA213_4_VariousNormalization(t *testing.T) {
	Pendente(t, "2.13")
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	// Test variants that should NOT retry (exact phrase after normalization)
	variants := []string{
		"The usage limit has been reached",
		"the usage limit has been reached",
		"THE USAGE LIMIT HAS BEEN REACHED",
		"The  usage  limit  has  been  reached",                     // extra spaces
		"The\x00usage\x00limit\x00has\x00been\x00reached",           // NUL bytes
		"The\u0080usage\u0080limit\u0080has\u0080been\u0080reached", // C1 control
		"The\u200busage\u200blimit\u200bhas\u200bbeen\u200breached", // zero-width space
	}

	for _, variant := range variants {
		t.Run("variant:"+variant, func(t *testing.T) {
			requestCount := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestCount++
				w.WriteHeader(429)
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"error":{"message":"` + variant + `"}}`))
			}))
			defer server.Close()

			ws := TempWorkspace(t)

			configDir := filepath.Join(ws, ".config", "zero")
			if err := os.MkdirAll(configDir, 0o755); err != nil {
				t.Fatalf("mkdir config: %v", err)
			}
			configContent := `provider:
  baseURL: "` + server.URL + `"
`
			if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_ = NewCommand(t, binary, "exec", "--auto", "low", "test").
				WithEnv("XDG_CONFIG_HOME", configDir).
				WithDir(ws).
				WithTimeout(5 * time.Second).
				Run()

			if requestCount != 1 {
				t.Errorf("variant %q: expected 1 request (no retry), got %d", variant, requestCount)
			}
		})
	}

	// Variants that SHOULD retry (no exact phrase)
	retryVariants := []string{
		"rate limit exceeded",
		"slow down",
		"insufficient_quota",
		"429",
		"usage limit",
		"your account has reached a spending limit",
		"",
	}

	for _, variant := range retryVariants {
		t.Run("retry:"+variant, func(t *testing.T) {
			requestCount := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestCount++
				w.WriteHeader(429)
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"error":{"message":"` + variant + `"}}`))
			}))
			defer server.Close()

			ws := TempWorkspace(t)

			configDir := filepath.Join(ws, ".config", "zero")
			if err := os.MkdirAll(configDir, 0o755); err != nil {
				t.Fatalf("mkdir config: %v", err)
			}
			configContent := `provider:
  baseURL: "` + server.URL + `"
`
			if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_ = NewCommand(t, binary, "exec", "--auto", "low", "test").
				WithEnv("XDG_CONFIG_HOME", configDir).
				WithDir(ws).
				WithTimeout(10 * time.Second).
				Run()

			if requestCount != 6 {
				t.Errorf("variant %q: expected 6 requests (retry), got %d", variant, requestCount)
			}
		})
	}
}

// TestA213_5_503_529_WithPhrase covers A2.13-5:
// Gateway returns 503 or 529 with the phrase: also single attempt (rule by phrase, not status).
func TestA213_5_503_529_WithPhrase(t *testing.T) {
	Pendente(t, "2.13")
	binary := BinaryPath(t)
	RequireBinary(t, binary)

	for _, status := range []int{503, 529} {
		t.Run("status:"+string(rune(status)), func(t *testing.T) {
			requestCount := 0
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				requestCount++
				w.WriteHeader(status)
				w.Header().Set("Content-Type", "application/json")
				w.Write([]byte(`{"error":{"message":"The usage limit has been reached"}}`))
			}))
			defer server.Close()

			ws := TempWorkspace(t)

			configDir := filepath.Join(ws, ".config", "zero")
			if err := os.MkdirAll(configDir, 0o755); err != nil {
				t.Fatalf("mkdir config: %v", err)
			}
			configContent := `provider:
  baseURL: "` + server.URL + `"
`
			if err := os.WriteFile(filepath.Join(configDir, "config.yaml"), []byte(configContent), 0o644); err != nil {
				t.Fatalf("write config: %v", err)
			}

			_ = NewCommand(t, binary, "exec", "--auto", "low", "test").
				WithEnv("XDG_CONFIG_HOME", configDir).
				WithDir(ws).
				WithTimeout(5 * time.Second).
				Run()

			if requestCount != 1 {
				t.Errorf("status %d with phrase: expected 1 request, got %d", status, requestCount)
			}
		})
	}
}
