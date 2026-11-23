package antigravity

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientCountTokensSendsExpectedPayload(t *testing.T) {
	var gotPath, gotAuth string
	var gotBody map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		defer r.Body.Close()
		_ = json.NewDecoder(r.Body).Decode(&gotBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"totalTokens": 7}`))
	}))
	defer server.Close()

	client, err := NewClient("")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	resp, err := client.CountTokens(context.Background(), server.URL, "tok", CountTokensRequest{
		Request: CountTokensInnerRequest{
			Model:    "gemini-4-hydrogen",
			Contents: []GeminiContent{{Role: "user", Parts: []GeminiPart{{Text: "hello"}}}},
		},
	})
	if err != nil {
		t.Fatalf("CountTokens: %v", err)
	}
	if resp.TotalTokens != 7 {
		t.Fatalf("totalTokens = %d, want 7", resp.TotalTokens)
	}
	if gotPath != "/v1internal:countTokens" {
		t.Fatalf("path = %q", gotPath)
	}
	if gotAuth != "Bearer tok" {
		t.Fatalf("authorization = %q", gotAuth)
	}
	request, _ := gotBody["request"].(map[string]any)
	if request == nil || request["model"] != "gemini-4-hydrogen" {
		t.Fatalf("request body = %#v", gotBody)
	}
	if _, exists := gotBody["model"]; exists {
		t.Fatalf("top-level model must not be sent: %#v", gotBody)
	}
}

func TestClientCountTokensSurfacesUpstreamError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":{"message":"bad"}}`))
	}))
	defer server.Close()

	client, err := NewClient("")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	_, err = client.CountTokens(context.Background(), server.URL, "tok", CountTokensRequest{
		Request: CountTokensInnerRequest{Model: "gemini-4-hydrogen"},
	})
	if err == nil {
		t.Fatal("expected error")
	}
	want := fmt.Sprintf("countTokens 失败 (HTTP %d)", http.StatusBadRequest)
	if err.Error()[:len(want)] != want {
		t.Fatalf("error = %v", err)
	}
}

func TestClientCountTokensRequiresBaseURL(t *testing.T) {
	client, err := NewClient("")
	if err != nil {
		t.Fatalf("new client: %v", err)
	}
	if _, err := client.CountTokens(context.Background(), "  ", "tok", CountTokensRequest{}); err == nil {
		t.Fatal("expected base URL error")
	}
}