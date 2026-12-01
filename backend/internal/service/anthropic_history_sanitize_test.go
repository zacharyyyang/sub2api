//go:build unit

package service

import (
	"encoding/json"
	"testing"

	"github.com/tidwall/gjson"
)

func TestStripToolUseSignaturesRemovesOnlyToolUse(t *testing.T) {
	body := []byte(`{
		"model":"claude-opus-5-5",
		"messages":[
			{"role":"user","content":"hi"},
			{"role":"assistant","content":[
				{"type":"thinking","thinking":"hmm","signature":"THINKING_SIG"},
				{"type":"tool_use","id":"tu_1","name":"read","input":{},"signature":"GEMINI_SIG"},
				{"type":"text","text":"done"}
			]}
		]
	}`)
	out, changed := stripToolUseSignatures(body)
	if !changed {
		t.Fatalf("expected the body to change")
	}
	if got := gjson.GetBytes(out, `messages.1.content.0.signature`).String(); got != "THINKING_SIG" {
		t.Fatalf("thinking signature must stay, got %q", got)
	}
	if gjson.GetBytes(out, `messages.1.content.1.signature`).Exists() {
		t.Fatalf("tool_use signature must be removed")
	}
	if got := gjson.GetBytes(out, `messages.1.content.1.name`).String(); got != "read" {
		t.Fatalf("tool_use fields must be kept, got name %q", got)
	}
	if got := gjson.GetBytes(out, `model`).String(); got != "claude-opus-5-5" {
		t.Fatalf("other fields must be kept, got model %q", got)
	}
	var parsed map[string]any
	if err := json.Unmarshal(out, &parsed); err != nil {
		t.Fatalf("result must stay valid JSON: %v", err)
	}
}

func TestStripToolUseSignaturesLeavesCleanBodiesUntouched(t *testing.T) {
	clean := []byte(`{"model":"m","messages":[{"role":"assistant","content":[{"type":"tool_use","id":"a","name":"b","input":{}}]}]}`)
	if out, changed := stripToolUseSignatures(clean); changed || string(out) != string(clean) {
		t.Fatalf("a body without tool_use signatures must be returned as is")
	}
	notJSON := []byte(`{"messages": not json`)
	if out, changed := stripToolUseSignatures(notJSON); changed || string(out) != string(notJSON) {
		t.Fatalf("an unparsable body must be returned as is")
	}
	onlyThinking := []byte(`{"messages":[{"role":"assistant","content":[{"type":"thinking","thinking":"x","signature":"S"}]}]}`)
	if _, changed := stripToolUseSignatures(onlyThinking); changed {
		t.Fatalf("a thinking signature alone must not change the body")
	}
}
