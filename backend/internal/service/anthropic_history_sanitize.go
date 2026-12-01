package service

import (
	"bytes"
	"encoding/json"

	"github.com/tidwall/sjson"
)

// stripToolUseSignatures removes a "signature" field from every tool_use content block of a
// Claude Messages request body. Anthropic's API accepts "signature" only on thinking blocks and
// rejects the whole request otherwise ("Extra inputs are not permitted"). Histories relayed through
// Gemini/Antigravity shells can carry Gemini thought signatures echoed on tool_use blocks; when the
// same conversation is later sent to a real Anthropic model, those blocks would fail it. The cleanup
// also keeps such histories usable when switching models back and forth.
//
// Only the messages the cleanup actually changes are re-encoded; every other byte of the body is
// left as it was, so prompt-cache prefixes outside the touched messages survive.
func stripToolUseSignatures(body []byte) ([]byte, bool) {
	if !bytes.Contains(body, []byte(`"tool_use"`)) || !bytes.Contains(body, []byte(`"signature"`)) {
		return body, false
	}
	var root struct {
		Messages []json.RawMessage `json:"messages"`
	}
	if err := json.Unmarshal(body, &root); err != nil || len(root.Messages) == 0 {
		return body, false
	}
	changed := false
	for i, raw := range root.Messages {
		var msg struct {
			Content json.RawMessage `json:"content"`
		}
		if err := json.Unmarshal(raw, &msg); err != nil || len(msg.Content) == 0 {
			continue
		}
		var blocks []json.RawMessage
		if err := json.Unmarshal(msg.Content, &blocks); err != nil {
			continue
		}
		blockChanged := false
		for j, blockRaw := range blocks {
			var block map[string]json.RawMessage
			if err := json.Unmarshal(blockRaw, &block); err != nil {
				continue
			}
			if string(block["type"]) != `"tool_use"` {
				continue
			}
			if _, ok := block["signature"]; !ok {
				continue
			}
			delete(block, "signature")
			next, err := json.Marshal(block)
			if err != nil {
				continue
			}
			blocks[j] = next
			blockChanged = true
		}
		if !blockChanged {
			continue
		}
		content, err := json.Marshal(blocks)
		if err != nil {
			continue
		}
		var msgFields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &msgFields); err != nil {
			continue
		}
		msgFields["content"] = content
		next, err := json.Marshal(msgFields)
		if err != nil {
			continue
		}
		root.Messages[i] = next
		changed = true
	}
	if !changed {
		return body, false
	}
	messages, err := json.Marshal(root.Messages)
	if err != nil {
		return body, false
	}
	out, err := sjson.SetRawBytes(body, "messages", messages)
	if err != nil {
		return body, false
	}
	return out, true
}
