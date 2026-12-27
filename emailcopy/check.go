package emailcopy

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Limits are looser than what the prompt asks for, so that a warning means
// something is worth fixing.
const (
	maxSubject = 60
	maxPreview = 110
)

var placeholder = regexp.MustCompile(`\[\[[^\]]+\]\]`)

// Check finds problems that can be detected without a model: banned phrases,
// text that inboxes will cut off, and placeholders still to be filled in.
func Check(c *Copy, b Brand) []string {
	var banned []*regexp.Regexp
	for _, phrase := range b.Banned {
		banned = append(banned, phrasePattern(phrase))
	}

	warnings := []string{}
	for i, e := range c.Emails {
		warn := func(format string, args ...any) {
			warnings = append(warnings, fmt.Sprintf("email %d: ", i+1)+fmt.Sprintf(format, args...))
		}
		if len(e.SubjectLines) == 0 {
			warn("no subject line")
		}
		for _, s := range e.SubjectLines {
			if n := utf8.RuneCountInString(s); n > maxSubject {
				warn("subject line is %d characters and may be cut off: %q", n, s)
			}
		}
		if n := utf8.RuneCountInString(e.PreviewText); n > maxPreview {
			warn("preview text is %d characters and may be cut off", n)
		}

		all := strings.Join(append([]string{e.PreviewText, e.Body, e.CTALabel, e.CTAURL}, e.SubjectLines...), "\n")
		for j, re := range banned {
			if re.MatchString(all) {
				warn("uses banned phrase %q", b.Banned[j])
			}
		}
		seen := map[string]bool{}
		for _, p := range placeholder.FindAllString(all, -1) {
			if !seen[p] {
				seen[p] = true
				warn("fill in %s before sending", p)
			}
		}
	}
	return warnings
}

// phrasePattern matches a phrase in any letter case, across line breaks, and
// only as whole words: "free" does not match "freedom".
func phrasePattern(phrase string) *regexp.Regexp {
	words := strings.Fields(phrase)
	for i, w := range words {
		words[i] = regexp.QuoteMeta(w)
	}
	return regexp.MustCompile(`(?i)(?:^|[^\pL\pN])` + strings.Join(words, `\s+`) + `(?:$|[^\pL\pN])`)
}
