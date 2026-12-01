package service

import (
	"context"
	"io"
	"net/http"
	"testing"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
	"github.com/tidwall/gjson"
)

// 端到端（转发层）回归：gemini-3.8-flash 家族经由 Chat Completions / Responses /
// Messages 三个兼容入口转发时，上游必须收到唯一存活的 gemini-3.8-flash-tiered，
// 且思考档位由 thinkingLevel 承载、旧后缀档位不丢失、minimal 永不出现。

type gemini38FlashForwardCase struct {
	name          string
	path          string
	body          string
	forward       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error
	wantLevel     string
	wantLevelSeen bool
}

func runGemini38FlashForwardCase(t *testing.T, tc gemini38FlashForwardCase) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	var forwarded []byte
	upstream := &queuedHTTPUpstreamStub{
		responses: []*http.Response{antigravityCompatSuccessResponse()},
		onCall: func(req *http.Request, _ *queuedHTTPUpstreamStub) {
			var err error
			forwarded, err = io.ReadAll(req.Body)
			require.NoError(t, err)
		},
	}
	svc := newAntigravityCompatService(config.GatewayConfig{MaxLineSize: defaultMaxLineSize}, upstream)
	account := newAntigravityCompatAccount(AccountTypeOAuth)
	body := []byte(tc.body)
	c, recorder := newAntigravityCompatContext(http.MethodPost, tc.path, body)

	require.NoError(t, tc.forward(svc, c, account, body))
	require.Equal(t, http.StatusOK, recorder.Code, recorder.Body.String())
	require.NotEmpty(t, forwarded)

	require.Equal(t, "gemini-3.8-flash-tiered", gjson.GetBytes(forwarded, "model").String(), string(forwarded))
	level := gjson.GetBytes(forwarded, "request.generationConfig.thinkingConfig.thinkingLevel")
	require.Equal(t, tc.wantLevelSeen, level.Exists(), string(forwarded))
	if tc.wantLevelSeen {
		require.Equal(t, tc.wantLevel, level.String(), string(forwarded))
		require.NotEqual(t, "minimal", level.String(), "minimal must never reach the upstream")
	}
}

func TestGemini38FlashChatCompletionsForwardUsesTieredAndThinkingLevel(t *testing.T) {
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "legacy medium suffix carries its level",
		path:          "/v1/chat/completions",
		body:          `{"model":"gemini-3.8-flash-medium","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil); return err },
		wantLevel:     "medium",
		wantLevelSeen: true,
	})
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "reasoning effort none maps to low, not minimal",
		path:          "/v1/chat/completions",
		body:          `{"model":"gemini-3.8-flash-tiered","reasoning_effort":"none","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil); return err },
		wantLevel:     "low",
		wantLevelSeen: true,
	})
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "bare model without effort keeps upstream default",
		path:          "/v1/chat/completions",
		body:          `{"model":"gemini-3.8-flash","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.ForwardAsChatCompletions(context.Background(), c, account, body, nil); return err },
		wantLevelSeen: false,
	})
}

func TestGemini38FlashResponsesForwardMapsMinimalToLow(t *testing.T) {
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "responses effort minimal -> low",
		path:          "/v1/responses",
		body:          `{"model":"gemini-3.8-flash-tiered","input":"hi","reasoning":{"effort":"minimal"},"max_output_tokens":64}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.ForwardAsResponses(context.Background(), c, account, body, nil); return err },
		wantLevel:     "low",
		wantLevelSeen: true,
	})
}

func TestGemini38FlashMessagesForwardUsesThinkingLevel(t *testing.T) {
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "legacy high suffix on messages path",
		path:          "/v1/messages",
		body:          `{"model":"gemini-3.8-flash-high","max_tokens":64,"messages":[{"role":"user","content":"hi"}]}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.Forward(context.Background(), c, account, body, false); return err },
		wantLevel:     "high",
		wantLevelSeen: true,
	})
	runGemini38FlashForwardCase(t, gemini38FlashForwardCase{
		name:          "disabled thinking maps to low",
		path:          "/v1/messages",
		body:          `{"model":"gemini-3.8-flash-tiered","max_tokens":64,"thinking":{"type":"disabled"},"messages":[{"role":"user","content":"hi"}]}`,
		forward:       func(svc *AntigravityGatewayService, c *gin.Context, account *Account, body []byte) error { _, err := svc.Forward(context.Background(), c, account, body, false); return err },
		wantLevel:     "low",
		wantLevelSeen: true,
	})
}