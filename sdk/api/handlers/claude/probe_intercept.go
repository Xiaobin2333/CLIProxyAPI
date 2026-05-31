package claude

import (
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/router-for-me/CLIProxyAPI/v7/internal/config"
	"github.com/router-for-me/CLIProxyAPI/v7/sdk/api/handlers"
	log "github.com/sirupsen/logrus"
	"github.com/tidwall/gjson"
)

const probeReplyText = "Hi"

func shouldInterceptHiProbe(cfg *config.SDKConfig, rawJSON []byte) bool {
	if !handlers.ProbeInterceptEnabled(cfg) {
		return false
	}
	if stream := gjson.GetBytes(rawJSON, "stream"); stream.Exists() && stream.Type == gjson.True {
		return false
	}
	maxTokens := gjson.GetBytes(rawJSON, "max_tokens")
	if !maxTokens.Exists() || maxTokens.Int() <= 0 || maxTokens.Int() > 16 {
		return false
	}
	messages := gjson.GetBytes(rawJSON, "messages")
	if !messages.IsArray() {
		return false
	}
	arr := messages.Array()
	if len(arr) != 1 {
		return false
	}
	msg := arr[0]
	if msg.Get("role").String() != "user" {
		return false
	}
	content := msg.Get("content")
	if content.Type != gjson.String {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(content.String()), "hi")
}

func writeHiProbeResponse(c *gin.Context, modelName string) {
	id := "msg_" + strings.ReplaceAll(uuid.NewString(), "-", "")
	body := gin.H{
		"id":            id,
		"type":          "message",
		"role":          "assistant",
		"model":         modelName,
		"content":       []gin.H{{"type": "text", "text": probeReplyText}},
		"stop_reason":   "end_turn",
		"stop_sequence": nil,
		"usage":         gin.H{"input_tokens": 1, "output_tokens": 1},
	}
	c.Header("Content-Type", "application/json")
	c.JSON(http.StatusOK, body)
	log.Infof("claude messages: intercepted hi probe locally, model=%s", modelName)
}
