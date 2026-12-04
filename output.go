package oden

import (
	"encoding/json"
	"fmt"
	"io"
	"slices"
	"strings"
	"text/tabwriter"
)

// The output forms a command prints. FormatTable is readable text: a table
// for a list, aligned "key  value" lines for one value. FormatJSON is the
// value as JSON, exactly as the command's encoder writes it.
const (
	FormatTable = "table"
	FormatJSON  = "json"
)

// Formats are the values --format takes.
var Formats = []string{FormatJSON, FormatTable}

// DefaultFormat is the output form when neither the command line (--format,
// --json) nor App.Format names one.
const DefaultFormat = FormatTable

// EnvFormat is the environment variable New reads into App.Format, so a
// user can change the default output form of every oden bin they run.
const EnvFormat = "ODEN_FORMAT"

// ColumnsAll as the --columns value shows every column of a list.
const ColumnsAll = "all"

// View says how a command's value reads as text. JSON never sees it: --json
// prints the value itself through JSON.
type View struct {
	// Columns are the list columns text shows when --columns names none;
	// empty shows every key of the rows, in the order they first appear.
	Columns []string
	// Line, when set, is the whole text form: the confirmation a write
	// prints (what changed and its id). --json still prints the value.
	Line string
	// Text, when set, builds the value text renders in place of the JSON
	// value (a projection that names every property the way people read
	// it). It is called only for text, so --json never pays for it.
	Text func() (any, error)
	// JSON writes the value for --json; nil is WriteJSON.
	JSON func(io.Writer, any) error
}

// Print writes v to w in the format p asked for: JSON through view.JSON (or
// WriteJSON), otherwise readable text (WriteText). It is the one output path
// a command's result takes.
func Print(w io.Writer, p Parsed, v any, view View) error {
	if p.Format() == FormatJSON {
		enc := view.JSON
		if enc == nil {
			enc = WriteJSON
		}
		return enc(w, v)
	}
	if view.Line != "" {
		_, err := fmt.Fprintln(w, view.Line)
		return err
	}
	text := v
	if view.Text != nil {
		var err error
		if text, err = view.Text(); err != nil {
			return err
		}
	}
	cols := p.Columns()
	if len(cols) == 0 {
		cols = view.Columns
	}
	if slices.Equal(cols, []string{ColumnsAll}) {
		cols = nil
	}
	return WriteText(w, text, cols)
}

// Print writes v to the command's stdout in the format p asked for.
func (c *Ctx) Print(p Parsed, v any, view View) error {
	return Print(c.Stdout, p, v, view)
}

// WriteJSON encodes v as 2-space indented JSON followed by a newline.
func WriteJSON(w io.Writer, v any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	return enc.Encode(v)
}

// WriteTable writes an aligned table with uppercase headers and
// newline/tab-sanitized cells using text/tabwriter.
func WriteTable(w io.Writer, headers []string, rows [][]string) error {
	tw := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	if len(headers) > 0 {
		upper := make([]string, len(headers))
		for i, h := range headers {
			upper[i] = strings.ToUpper(sanitizeCell(h))
		}
		if _, err := io.WriteString(tw, strings.Join(upper, "\t")+"\n"); err != nil {
			return err
		}
	}
	for _, row := range rows {
		clean := make([]string, len(row))
		for i, cell := range row {
			clean[i] = sanitizeCell(cell)
		}
		if _, err := io.WriteString(tw, strings.Join(clean, "\t")+"\n"); err != nil {
			return err
		}
	}
	return tw.Flush()
}

var cellSanitizer = strings.NewReplacer("\r\n", " ", "\r", " ", "\n", " ", "\t", " ")

func sanitizeCell(s string) string {
	return cellSanitizer.Replace(s)
}

// WriteJSON encodes v as indented JSON to the command's stdout.
func (c *Ctx) WriteJSON(v any) error {
	return WriteJSON(c.Stdout, v)
}

// WriteTable writes an aligned table to the command's stdout.
func (c *Ctx) WriteTable(headers []string, rows [][]string) error {
	return WriteTable(c.Stdout, headers, rows)
}
