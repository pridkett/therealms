package realmsmail

import (
	"strings"

	"github.com/pridkett/doorgames-common/screen"
	"github.com/pridkett/therealms/world"
)

const InboxPageSize = 5

// BodyLines is shared by the terminal and MCP so that a rendered notice
// can't expose additional source text to one of the two readers.
func BodyLines(mail world.MailNotice) []screen.DocumentLine {
	if mail.Format == "markdown-lite-v1" {
		if body, err := screen.MarkdownDocument("# Message\n\n"+mail.Body, screen.DocumentStyle{}); err == nil && len(body.Lines) > 0 {
			return body.Lines
		}
	}
	var lines []screen.DocumentLine
	for _, line := range strings.Split(mail.Body, "\n") {
		lines = append(lines, screen.DocumentLine{{Text: line}})
	}
	return lines
}
