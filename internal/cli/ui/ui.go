// Package ui prints everything the orbit CLI shows: results on stdout, messages on stderr.
package ui

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
)

// Format is how results are printed.
type Format string

const (
	FormatTable Format = "table"
	FormatJSON  Format = "json"
)

func ParseFormat(s string) (Format, error) {
	switch f := Format(strings.ToLower(strings.TrimSpace(s))); f {
	case FormatTable, FormatJSON:
		return f, nil
	}
	return "", fmt.Errorf("invalid output %q: must be table or json", s)
}

// UI writes to the user. Set Format before printing results.
type UI struct {
	Format Format

	out, err           io.Writer
	outColor, errColor bool
}

func New(out, err io.Writer) *UI {
	return &UI{
		Format:   FormatTable,
		out:      out,
		err:      err,
		outColor: supportsColor(out),
		errColor: supportsColor(err),
	}
}

// Info prints a progress or status message.
func (u *UI) Info(msg string) {
	fmt.Fprintln(u.err, msg)
}

// Success prints a message for an action that worked.
func (u *UI) Success(msg string) {
	fmt.Fprintln(u.err, paint("✓", green, u.errColor)+" "+msg)
}

// Error prints err and, if hint isn't empty, what to do about it.
func (u *UI) Error(err error, hint string) {
	fmt.Fprintf(u.err, "%s %v\n", paint("Error:", red, u.errColor), err)
	if hint != "" {
		fmt.Fprintf(u.err, "%s  %s\n", paint("Hint:", yellow, u.errColor), hint)
	}
}

func (u *UI) printJSON(v any) error {
	enc := json.NewEncoder(u.out)
	enc.SetIndent("", "  ")
	return enc.Encode(v)
}

func (u *UI) print(text string) error {
	_, err := io.WriteString(u.out, text)
	return err
}

type color string

const (
	noColor color = ""
	bold    color = "1"
	red     color = "31"
	green   color = "32"
	yellow  color = "33"
	grey    color = "90"
)

func paint(text string, c color, enabled bool) string {
	if !enabled || c == noColor {
		return text
	}
	return "\x1b[" + string(c) + "m" + text + "\x1b[0m"
}

// supportsColor: only a terminal gets colour, and never when NO_COLOR is set.
func supportsColor(w io.Writer) bool {
	if os.Getenv("NO_COLOR") != "" || os.Getenv("TERM") == "dumb" {
		return false
	}
	file, ok := w.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
