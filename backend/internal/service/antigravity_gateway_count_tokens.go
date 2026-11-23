package service

import (
	"context"
	"encoding/json"
	"errors"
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
	// 中转透传账号的凭据不是 Google OAuth，不能拿去请求 Google countTokens；
	// 中转是否提供 Anthropic count_tokens 端点没有约定，显式返回不支持而不是猜测。
	if account != nil && account.Type == AccountTypeUpstream {
		return s.writeClaudeError(c, http.StatusNotFound, "not_found_error", "count_tokens is not supported for Antigravity relay accounts")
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

	// 与 Forward 的首发端点保持一致：消费级账号统一走 daily。
	baseURLs := resolveAntigravityForwardBaseURLs(account)
	if len(baseURLs) == 0 || strings.TrimSpace(baseURLs[0]) == "" {
		return s.writeClaudeError(c, http.StatusInternalServerError, "api_error", "No Antigravity base URL configured")
	}
	baseURL := baseURLs[0]

	client, err := antigravity.NewClient(proxyURL)
	if err != nil {
		return s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Failed to create upstream client")
	}
	resp, err := client.CountTokens(ctx, baseURL, accessToken, antigravity.CountTokensRequest{
		Request: antigravity.CountTokensInnerRequest{
			Model:             v1Req.Model,
			Contents:          v1Req.Request.Contents,
			SystemInstruction: v1Req.Request.SystemInstruction,
			Tools:             v1Req.Request.Tools,
		},
	})
	if err != nil {
		var upstreamErr *antigravity.CountTokensError
		if errors.As(err, &upstreamErr) {
			status, errType := countTokensUpstreamStatus(upstreamErr.StatusCode)
			message := sanitizeUpstreamErrorMessage(extractUpstreamErrorMessage(upstreamErr.Body))
			if strings.TrimSpace(message) == "" {
				message = "Upstream count_tokens failed"
			}
			return s.writeClaudeError(c, status, errType, message)
		}
		return s.writeClaudeError(c, http.StatusBadGateway, "api_error", "Upstream count_tokens failed")
	}

	c.JSON(http.StatusOK, gin.H{"input_tokens": resp.TotalTokens})
	return nil
}

// countTokensUpstreamStatus 把上游 countTokens 状态映射为 Anthropic 兼容状态，
// 保留 400/401/403/429 的语义，5xx 统一为 502。
func countTokensUpstreamStatus(status int) (int, string) {
	switch status {
	case http.StatusBadRequest:
		return http.StatusBadRequest, "invalid_request_error"
	case http.StatusUnauthorized:
		return http.StatusUnauthorized, "authentication_error"
	case http.StatusForbidden:
		return http.StatusForbidden, "permission_error"
	case http.StatusTooManyRequests:
		return http.StatusTooManyRequests, "rate_limit_error"
	default:
		return http.StatusBadGateway, "api_error"
	}
}
