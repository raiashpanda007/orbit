package ui

import (
	"strings"
	"unicode/utf8"
)

const columnGap = "  "

type cell struct {
	text  string
	color color
}

func text(s string) cell { return cell{text: s} }

func textRow(values ...string) []cell {
	row := make([]cell, len(values))
	for i, v := range values {
		row[i] = text(v)
	}
	return row
}

// columns lines rows up into columns. Widths ignore colour codes, unlike text/tabwriter.
func (u *UI) columns(indent string, rows [][]cell) string {
	var widths []int
	for _, row := range rows {
		for i, c := range row {
			if i == len(widths) {
				widths = append(widths, 0)
			}
			widths[i] = max(widths[i], utf8.RuneCountInString(c.text))
		}
	}

	var b strings.Builder
	for _, row := range rows {
		b.WriteString(indent)
		for i, c := range row {
			b.WriteString(paint(c.text, c.color, u.outColor))
			if i < len(row)-1 {
				b.WriteString(strings.Repeat(" ", widths[i]-utf8.RuneCountInString(c.text)) + columnGap)
			}
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// section is a bold title with indented rows under it.
func (u *UI) section(title string, rows [][]cell) string {
	return paint(title, bold, u.outColor) + "\n" + u.columns("  ", rows)
}
