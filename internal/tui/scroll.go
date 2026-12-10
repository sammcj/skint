package tui

import (
	"fmt"
	"strings"
)

// Markers the views embed so render can fit a form taller than the terminal:
// the focused field (and its picker) is kept on screen and the footer stays
// pinned at the bottom. They're private-use characters, stripped before display.
const (
	focusStart  = string(rune(0xE000))
	focusEnd    = string(rune(0xE001))
	footerStart = string(rune(0xE002))
)

func moreLines(n int) string {
	if n == 1 {
		return "1 more line"
	}
	return fmt.Sprintf("%d more lines", n)
}

var stripMarkers = strings.NewReplacer(focusStart, "", focusEnd, "", footerStart, "")

// fitHeight crops content to height lines. The body scrolls only as far as
// needed to show the focused field, so moving focus doesn't make it jump.
func (m *Model) fitHeight(content string, height int) string {
	if m.scrollScreen != m.screen {
		m.scrollScreen, m.scrollTop = m.screen, 0
	}
	body, footer, hasFooter := strings.Cut(content, footerStart)
	lines := strings.Split(strings.TrimSuffix(body, "\n"), "\n")
	avail := height
	if hasFooter {
		avail -= strings.Count(footer, "\n") + 1
	}
	if height <= 0 || len(lines) <= avail {
		m.scrollTop = 0
		return stripMarkers.Replace(content)
	}
	avail -= 2 // the "more above" and "more below" lines
	if avail < 1 {
		return stripMarkers.Replace(content)
	}

	start, end := -1, -1
	for i, l := range lines {
		if start < 0 && strings.Contains(l, focusStart) {
			start = i
		}
		if strings.Contains(l, focusEnd) {
			end = i
		}
	}
	if start >= 0 {
		end = max(end, start)
		if end >= m.scrollTop+avail {
			m.scrollTop = end - avail + 1
		}
		// The field's first line wins over its picker's last
		m.scrollTop = min(m.scrollTop, start)
	}
	m.scrollTop = max(0, min(m.scrollTop, len(lines)-avail))

	var above, below string
	if m.scrollTop > 0 {
		above = m.styles.Dimmed.Render("↑ " + moreLines(m.scrollTop))
	}
	if n := len(lines) - m.scrollTop - avail; n > 0 {
		below = m.styles.Dimmed.Render("↓ " + moreLines(n))
	}
	out := above + "\n" + strings.Join(lines[m.scrollTop:m.scrollTop+avail], "\n") + "\n" + below
	if hasFooter {
		out += "\n" + footer
	}
	return stripMarkers.Replace(out)
}
