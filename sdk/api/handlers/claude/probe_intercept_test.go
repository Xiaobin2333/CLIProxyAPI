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
	body := []byte(`{"model":"c","messages":[{"role":"user","content":"hi"}],"max_tokens":16,"stream":true}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("streaming request must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsLargeMaxTokens(t *testing.T) {
	body := []byte(`{"model":"c","messages":[{"role":"user","content":"hi"}],"max_tokens":1024}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("max_tokens=1024 must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNoMaxTokens(t *testing.T) {
	body := []byte(`{"model":"c","messages":[{"role":"user","content":"hi"}]}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("missing max_tokens must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsMultipleMessages(t *testing.T) {
	body := []byte(`{"model":"c","messages":[{"role":"user","content":"hi"},{"role":"assistant","content":"hello"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("multi-message conversations must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsNonHiContent(t *testing.T) {
	body := []byte(`{"model":"c","messages":[{"role":"user","content":"hello"}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("non-'hi' content must not be intercepted")
	}
}

func TestShouldInterceptHiProbe_RejectsStructuredContent(t *testing.T) {
	body := []byte(`{"model":"c","messages":[{"role":"user","content":[{"type":"text","text":"hi"}]}],"max_tokens":16}`)
	if shouldInterceptHiProbe(enabledCfg(), body) {
		t.Fatal("array content must not be intercepted")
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
