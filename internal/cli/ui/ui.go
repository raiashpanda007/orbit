// Package ui prints everything the orbit CLI shows: results on stdout, messages on stderr.
package ui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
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

// ErrNoTerminal: there is no one to answer a question.
var ErrNoTerminal = errors.New("can't ask for confirmation without a terminal")

// Confirm asks a yes/no question and reads the answer from in; anything but y or yes is a no.
func (u *UI) Confirm(ctx context.Context, in io.Reader, question string) (bool, error) {
	if !isTerminal(in) {
		return false, ErrNoTerminal
	}
	fmt.Fprint(u.err, question+" [y/N] ")

	type reply struct {
		line string
		err  error
	}
	// Read in the background, so Ctrl-C (which cancels ctx) isn't stuck behind the read.
	replies := make(chan reply, 1)
	go func() {
		line, err := bufio.NewReader(in).ReadString('\n')
		replies <- reply{line, err}
	}()

	select {
	case <-ctx.Done():
		fmt.Fprintln(u.err)
		return false, errors.New("cancelled")
	case r := <-replies:
		if r.err != nil {
			fmt.Fprintln(u.err)
			if errors.Is(r.err, io.EOF) {
				return false, ErrNoTerminal
			}
			return false, fmt.Errorf("read the answer: %w", r.err)
		}
		answer := strings.ToLower(strings.TrimSpace(r.line))
		return answer == "y" || answer == "yes", nil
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
	return isTerminal(w)
}

// isTerminal reports whether stream, a reader or writer, is a terminal.
func isTerminal(stream any) bool {
	file, ok := stream.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
