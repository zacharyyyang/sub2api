package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/antigravity"
	"github.com/gin-gonic/gin"
)

// CountTokens 为 Antigravity 账号实现 Anthropic 兼容的 count_tokens：
// 把 Claude 请求转换成 Gemini contents，调用账号 forward endpoint 的
// v1internal:countTokens，返回 {"input_tokens": N}。
// 上游失败时如实返回错误，不做本地估算兜底。
func (s *AntigravityGatewayService) CountTokens(ctx context.Context, c *gin.Context, account *Account, parsed *ParsedRequest) error {
	if parsed == nil {
		return s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error", "Request body is empty")
	}
	body := parsed.Body.Bytes()
	var claudeReq antigravity.ClaudeRequest
	if err := json.Unmarshal(body, &claudeReq); err != nil {
		return s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error", "Invalid request body")
	}
	if strings.TrimSpace(claudeReq.Model) == "" {
		return s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error", "Missing model")
	}

	mappedModel := s.getMappedModelForThinkingLevel(
		account,
		claudeReq.Model,
		geminiThinkingLevelFromClaudeRequest(claudeReq.Thinking, claudeReq.Output),
	)
	if mappedModel == "" {
		return s.writeClaudeError(c, http.StatusForbidden, "permission_error", fmt.Sprintf("model %s not in whitelist", claudeReq.Model))
	}
	thinkingEnabled := claudeReq.Thinking != nil && (claudeReq.Thinking.Type == "enabled" || claudeReq.Thinking.Type == "adaptive")
	mappedModel = applyThinkingModelSuffix(mappedModel, thinkingEnabled)

	if s.tokenProvider == nil {
		return s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Antigravity token provider not configured")
	}
	accessToken, err := s.tokenProvider.GetAccessToken(ctx, account)
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadGateway, "authentication_error", "Failed to get upstream access token")
	}

	projectID, err := resolveAntigravityProjectID(account)
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error", err.Error())
	}

	proxyURL := ""
	if account.ProxyID != nil && account.Proxy != nil {
		proxyURL = account.Proxy.URL()
	}

	transformOpts := s.getClaudeTransformOptions(ctx)
	transformOpts.EnableIdentityPatch = true // Antigravity 上游必需，与 Forward 一致

	geminiBody, err := antigravity.TransformClaudeToGeminiWithOptions(&claudeReq, projectID, mappedModel, transformOpts)
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadRequest, "invalid_request_error", "Invalid request")
	}
	var v1Req antigravity.V1InternalRequest
	if err := json.Unmarshal(geminiBody, &v1Req); err != nil {
		return s.writeClaudeError(c, http.StatusInternalServerError, "api_error", "Failed to build count_tokens request")
	}

	baseURL := resolveAntigravityForwardBaseURL(account)
	if strings.TrimSpace(baseURL) == "" {
		return s.writeClaudeError(c, http.StatusInternalServerError, "api_error", "No Antigravity base URL configured")
	}

	client, err := antigravity.NewClient(proxyURL)
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Failed to create upstream client")
	}
	resp, err := client.CountTokens(ctx, baseURL, accessToken, antigravity.CountTokensRequest{
		Request: antigravity.CountTokensInnerRequest{
			Model:             mappedModel,
			Contents:          v1Req.Request.Contents,
			SystemInstruction: v1Req.Request.SystemInstruction,
			Tools:             v1Req.Request.Tools,
		},
	})
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Upstream count_tokens failed: "+err.Error())
	}

	c.JSON(http.StatusOK, gin.H{"input_tokens": resp.TotalTokens})
	return nil
}
