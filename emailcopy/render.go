package emailcopy

import (
	"fmt"
	"strings"
)

// Markdown renders the copy for a person to review.
func (c *Copy) Markdown() string {
	var s strings.Builder
	for i, e := range c.Emails {
		if i > 0 {
			s.WriteString("\n---\n\n")
		}
		fmt.Fprintf(&s, "# Email %d: %s\n\n", i+1, e.Name)
		if e.SendTiming != "" {
			fmt.Fprintf(&s, "**Send:** %s\n\n", e.SendTiming)
		}
		s.WriteString("**Subject line options:**\n\n")
		for _, subject := range e.SubjectLines {
			fmt.Fprintf(&s, "- %s\n", subject)
		}
		fmt.Fprintf(&s, "\n**Preview text:** %s\n\n", e.PreviewText)
		if e.CTALabel != "" {
			fmt.Fprintf(&s, "**Call to action:** %s", e.CTALabel)
			if e.CTAURL != "" {
				fmt.Fprintf(&s, " (%s)", e.CTAURL)
			}
			s.WriteString("\n\n")
		}
		fmt.Fprintf(&s, "%s\n", strings.TrimSpace(e.Body))
	}
	writeList(&s, "Open questions", c.OpenQuestions)
	writeList(&s, "Warnings", c.Warnings)
	return s.String()
}

func writeList(s *strings.Builder, title string, items []string) {
	if len(items) == 0 {
		return
	}
	fmt.Fprintf(s, "\n---\n\n## %s\n\n", title)
	for _, item := range items {
		fmt.Fprintf(s, "- %s\n", item)
	}
}
