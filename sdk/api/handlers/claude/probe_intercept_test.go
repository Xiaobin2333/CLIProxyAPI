package claude

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers"
	"github.com/tidwall/gjson"
)

func enabledCfg() *config.SDKConfig {
	cfg := &config.SDKConfig{}
	cfg.ProbeIntercept.Enabled = true
	return cfg
}

func TestShouldInterceptHiProbe_Match(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":16,"tools":[]}`)
	if !shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("expected probe to match")
	}
}

func TestShouldInterceptHiProbe_DisabledByDefault(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(&config.SDKConfig{}, body) {
		t.Fatal("expected probe NOT to match when feature disabled")
	}
}

func TestShouldInterceptHiProbe_RejectsStreaming(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":16,"stream":true}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("streaming request must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsLargeMaxTokens(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":1024}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("max_tokens=1024 must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNoMaxTokens(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}]}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("missing max_tokens must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsMultipleMessages(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"hello"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("multi-message conversations must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNonHiContent(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hello"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("non-'hi' content must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsStructuredContent(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("array content must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNonClaudeModel(t *testing.T) {
	for _, m := range []string{"gpt-4", "gemini-2.5-pro", ""} {
		body := []byte(`{"model":"` + m + `","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
		if shouldInterceptHiProbe(enabledCfg(), body) {
			t.Fatalf("non-claude model %q must not be intercepted", m)
		}
	}
}

func TestShouldInterceptHiProbe_AcceptsAllClaudeFamilies(t *testing.T) {
	for _, m := range []string{
		"claude-haiku-4-5-20251001",
		"claude-sonnet-4-5-20250929",
		"claude-sonnet-4-6",
		"claude-opus-4-6",
		"claude-opus-4-7",
		"claude-opus-4-8",
	} {
		body := []byte(`{"model":"` + m + `","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
		if !shouldInterceptHiProbe(enabledCfg(), body) {
			t.Fatalf("claude model %q should match the probe shape", m)
		}
	}
}

func TestShouldInterceptHiProbe_RejectsWhenSystemPresent(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","system":"You are helpful.","messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("request with system prompt must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsWhenToolsNonEmpty(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","tools":[{"name":"bash"}],"messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("request with tools must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsWhenToolChoicePresent(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","tool_choice":{"type":"auto"},"messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("request with tool_choice must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNonNumericMaxTokens(t *testing.T) {
	for _, body := range [][]byte{
		[]byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":"16"}`),
		[]byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":3.5}`),
		[]byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":null}`),
	} {
		if shouldInterceptHiProbe(enabledCfg(), body) {
			t.Fatalf("non-integer max_tokens must not be intercepted: %s", body)
		}
	}
}

func TestShouldInterceptHiProbe_RejectsCaseAndWhitespace(t *testing.T) {
	for _, content := range []string{"Hi", "HI", " hi", "hi ", "hi.", "Hi!"} {
		body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"` + content + `"}],"max_tokens":16}`)
		if shouldInterceptHiProbe(enabledCfg(), body) {
			t.Fatalf("variant %q must not be intercepted (exact match only)", content)
		}
	}
}

func TestShouldInterceptHiProbe_AllowsEmptyToolsArray(t *testing.T) {
	body := []byte(`{"model":"claude-haiku-4-5-20251001","tools":[],"messages":[{"role":"user","content":"hi"}],"max_tokens":16}`)
	if !shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("empty tools array should still match the probe shape")
	}
}

func TestWriteHiProbeResponse_ShapeMatchesAnthropic(t *testing.T) {
	gin.SetMode(gin.TestMode)
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)

	writeHiProbeResponse(c, "claude-haiku-4-5-20251001")

	if recorder.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", recorder.Code)
	}
	body := recorder.Body.Bytes()
	if got := gjson.GetBytes(body, "type").String(); got != "message" {
		t.Fatalf("type = %q, want message; body=%s", got, body)
	}
	if got := gjson.GetBytes(body, "role").String(); got != "assistant" {
		t.Fatalf("role = %q, want assistant; body=%s", got, body)
	}
	if got := gjson.GetBytes(body, "model").String(); got != "claude-haiku-4-5-20251001" {
		t.Fatalf("model = %q; body=%s", got, body)
	}
	if got := gjson.GetBytes(body, "content.0.type").String(); got != "text" {
		t.Fatalf("content[0].type = %q; body=%s", got, body)
	}
	if got := gjson.GetBytes(body, "content.0.text").String(); got != probeReplyText {
		t.Fatalf("content[0].text = %q, want %q; body=%s", got, probeReplyText, body)
	}
	if got := gjson.GetBytes(body, "stop_reason").String(); got != "end_turn" {
		t.Fatalf("stop_reason = %q; body=%s", got, body)
	}
	if got := gjson.GetBytes(body, "usage.input_tokens").Int(); got != 1 {
		t.Fatalf("usage.input_tokens = %d; body=%s", got, body)
	}
	if id := gjson.GetBytes(body, "id").String(); len(id) < 5 || id[:4] != "msg_" {
		t.Fatalf("id = %q, want msg_ prefix", id)
	}
}

func TestClaudeMessages_InterceptsHiProbeWithoutUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	cfg := enabledCfg()
	base := handlers.NewBaseAPIHandlers(cfg, nil)
	h := NewClaudeCodeAPIHandler(base)

	router := gin.New()
	router.POST("/v1/messages", h.ClaudeMessages)

	body := []byte(`{"model":"claude-haiku-4-5-20251001","messages":[{"role":"user","content":"hi"}],"max_tokens":16,"tools":[]}`)
	req := httptest.NewRequest(http.MethodPost, "/v1/messages", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()

	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200; body=%s", rec.Code, rec.Body.String())
	}
	if got := gjson.GetBytes(rec.Body.Bytes(), "content.0.text").String(); got != probeReplyText {
		t.Fatalf("content[0].text = %q, want %q; body=%s", got, probeReplyText, rec.Body.String())
	}
}
