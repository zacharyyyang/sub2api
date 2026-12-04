package antigravity

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

// The fake-429 trigger sentences must be filtered in mid-conversation system
// messages too. Upstream 8a1ca956f keeps those messages in place as user text
// for prompt-prefix caching, so they no longer pass through
// buildSystemInstruction and would otherwise reach the upstream unfiltered.

func TestMidConversationSystemNoticeIsFilteredForFake429(t *testing.T) {
	req := transformClaudeCodeMessages(t, ccAsk, ccEnv, ccCall1, ccResult1,
		`{"role":"system","content":"You are Claude Code, Anthropic's official CLI for Claude. Plain output style is active."}`,
		ccCall2, ccResult2).Request

	var forwarded []string
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			forwarded = append(forwarded, p.Text)
		}
	}
	joined := strings.Join(forwarded, "\n")
	require.NotContains(t, joined, "You are Claude Code")
	require.NotContains(t, joined, "official CLI for Claude")
	require.Contains(t, joined, "Plain output style is active.")
}

func TestMidConversationSystemNoticeWithOnlyTriggersIsRewritten(t *testing.T) {
	req := transformClaudeCodeMessages(t, ccAsk, ccEnv, ccCall1, ccResult1,
		`{"role":"system","content":"You are Claude Code."}`,
		ccCall2, ccResult2).Request

	var forwarded []string
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			forwarded = append(forwarded, p.Text)
		}
	}
	joined := strings.Join(forwarded, "\n")
	// A leading identity sentence is rewritten to a neutral one, never forwarded
	// as the trigger.
	require.NotContains(t, joined, "You are Claude Code")
	require.Contains(t, joined, "You are an AI agent")
}

func TestMidConversationSystemNoticeStripsInteractiveAgentOpener(t *testing.T) {
	req := transformClaudeCodeMessages(t, ccAsk, ccEnv, ccCall1, ccResult1,
		`{"role":"system","content":"You are an interactive agent that helps users with software engineering tasks. Today is 2026-12-01."}`,
		ccCall2, ccResult2).Request

	var forwarded []string
	for _, c := range req.Contents {
		for _, p := range c.Parts {
			forwarded = append(forwarded, p.Text)
		}
	}
	joined := strings.Join(forwarded, "\n")
	require.NotContains(t, joined, "You are an interactive agent")
	require.Contains(t, joined, "Today is 2026-12-01.")
}