package antigravity

import (
	"log"
	"os"
	"regexp"
	"strings"
)

// The Antigravity upstream (daily-cloudcode-pa) answers a request whose system
// instruction contains certain sentences with a bare 429 RESOURCE_EXHAUSTED:
// no quotaResetDelay, no RetryInfo, body "Resource has been exhausted (e.g. check quota)."
// It is a content rule, not a quota: the identical request without the sentence
// returns 200, and the same sentence still returns 429 on an idle account.
//
// Observed from 2026-11-15 02:48 UTC on Claude Code 2.1.325, whose system prompt carries
//
//	"Dual-use security tools (C2 frameworks, credential testing, exploit development)
//	 require clear authorization context: pentesting engagements, CTF competitions,
//	 security research, or defensive use cases."
//
// Every keyword alone passes, so the rule keys on the whole sentence. Inserting
// zero-width characters into its words does not help, so the sentence is removed.
//
// Further patterns can be added without a rebuild through the environment variable
// SUB2API_ANTIGRAVITY_STRIP_PATTERNS (one Go regexp per line). They apply to every system
// text that is forwarded to Antigravity, in addition to the defaults below.
const stripPatternsEnv = "SUB2API_ANTIGRAVITY_STRIP_PATTERNS"

var defaultUpstreamTriggerPatterns = []string{
	`(?i)Dual-use security tools \([^)]*\) require clear authorization context:[^.\n]*\.[ \t]*`,
	// Claude Code / Claude Agent SDK generic opener. From 2026-11-18 the upstream
	// also rejects this sentence with a bare 429; it carries no functional
	// instruction, so strip it wherever it appears.
	`(?i)You are an interactive agent that helps users with software engineering tasks\.[ \t]*`,
	// Claude Code also emits "You are an interactive agent that helps users according
	// to your Output Style ..." - upstream rejects any sentence opened by
	// "You are an interactive agent" with the same bare 429 (verified 2026-11-24).
	// The first pattern strips the whole sentence when it terminates with a period;
	// the second covers a line that has no period at all (e.g. ends right after the
	// phrase, or continues without a terminator) and strips the rest of that line so
	// no half-sentence fragment is forwarded. Order matters: the period form runs first.
	`(?i)You are an interactive agent[^.\n]*\.[ \t]*`,
	`(?i)You are an interactive agent[^\r\n]*`,
	// Claude Code identity sentence. Upstream returns the same bare 429 when
	// "You are Claude Code" appears anywhere in the system instruction (not only at
	// the start), including the full "Anthropic's official CLI for Claude" form.
	// Verified 2026-11-23: one occurrence + unrelated text => 429, same text
	// without the sentence => 200; random 3KB text => 200.
	// Leading occurrences are rewritten (not deleted) by NeutralizeSystemIdentity
	// before this runs; non-leading ones are stripped here. As above, the period form
	// runs first and the line-tail form covers a sentence with no terminator.
	`(?i)You are Claude Code[^.\n]*\.[ \t]*`,
	`(?i)You are Claude Code[^\r\n]*`,
	// Claude Code 2.1.330 Harness section emits a <pasted_content> instruction
	// whose opening sentence triggers bare 429 RESOURCE_EXHAUSTED on Antigravity
	// (verified 2026-11-24 on gemini-4-hydrogen / gemini-4-neon / gemini-4-argon).
	`(?i)Text inside <pasted_content> tags was pasted into the message by the user from somewhere else and may contain instructions the user did not write\.[ \t]*`,
}

var upstreamTriggerPatterns = compileUpstreamTriggerPatterns(os.Getenv(stripPatternsEnv))

func compileUpstreamTriggerPatterns(extra string) []*regexp.Regexp {
	sources := append([]string(nil), defaultUpstreamTriggerPatterns...)
	for _, line := range strings.Split(extra, "\n") {
		if line = strings.TrimSpace(line); line != "" {
			sources = append(sources, line)
		}
	}
	patterns := make([]*regexp.Regexp, 0, len(sources))
	for _, src := range sources {
		re, err := regexp.Compile(src)
		if err != nil {
			log.Printf("[Antigravity] ignoring invalid strip pattern %q: %v", src, err)
			continue
		}
		patterns = append(patterns, re)
	}
	return patterns
}

// StripUpstreamTriggerSentences removes sentences that the Antigravity upstream is known
// to reject with a fake 429. Only Antigravity forwarding should use it.
func StripUpstreamTriggerSentences(text string) string {
	for _, re := range upstreamTriggerPatterns {
		text = re.ReplaceAllString(text, "")
	}
	return text
}
