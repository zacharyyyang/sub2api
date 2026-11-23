package antigravity

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
)

// CountTokensInnerRequest 是 v1internal:countTokens 的 request 字段。
// 上游只接受 model/contents/systemInstruction/tools；project、requestId、
// generationConfig 等字段会以 "Unknown name" 400 拒绝，因此这里显式精简。
type CountTokensInnerRequest struct {
	Model             string                  `json:"model"`
	Contents          []GeminiContent         `json:"contents"`
	SystemInstruction *GeminiContent          `json:"systemInstruction,omitempty"`
	Tools             []GeminiToolDeclaration `json:"tools,omitempty"`
}

// CountTokensRequest 是 v1internal:countTokens 的请求体。
type CountTokensRequest struct {
	Request CountTokensInnerRequest `json:"request"`
}

// CountTokensResponse 是 v1internal:countTokens 的响应体。
type CountTokensResponse struct {
	TotalTokens int `json:"totalTokens"`
}

// CountTokens 调用账号 forward endpoint 的 v1internal:countTokens。
// 上游失败原样返回错误，调用方不得用本地估算静默替代。
func (c *Client) CountTokens(ctx context.Context, baseURL, accessToken string, req CountTokensRequest) (*CountTokensResponse, error) {
	if c == nil || c.httpClient == nil {
		return nil, errors.New("antigravity client is not configured")
	}
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if baseURL == "" {
		return nil, errors.New("countTokens base URL is required")
	}
	payload, err := json.Marshal(req)
	if err != nil {
		return nil, fmt.Errorf("marshal countTokens request: %w", err)
	}
	httpReq, err := NewAPIRequestWithURL(ctx, baseURL, "countTokens", accessToken, payload)
	if err != nil {
		return nil, fmt.Errorf("create countTokens request: %w", err)
	}
	resp, err := c.httpClient.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("countTokens request failed: %w", err)
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("read countTokens response: %w", err)
	}
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("countTokens 失败 (HTTP %d): %s", resp.StatusCode, string(body))
	}
	var out CountTokensResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("decode countTokens response: %w", err)
	}
	if out.TotalTokens <= 0 {
		return nil, fmt.Errorf("countTokens returned invalid totalTokens: %d", out.TotalTokens)
	}
	return &out, nil
}
