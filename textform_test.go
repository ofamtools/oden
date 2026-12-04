package oden

import (
	"bytes"
	"context"
	"strings"
	"testing"
)

type textRow struct {
	ID    string            `json:"id"`
	Title string            `json:"title"`
	Body  string            `json:"body,omitempty"`
	Meta  map[string]string `json:"meta,omitempty"`
}

// runPrint runs one command that prints v with view through Ctx.Print, with
// args after the command word and env as the bin's environment.
func runPrint(t *testing.T, env []string, args []string, v any, view View) string {
	t.Helper()
	var out bytes.Buffer
	if env == nil {
		env = []string{}
	}
	app := New("demo", append([]string{"show"}, args...), WithPath(t.TempDir()), WithEnv(env),
		WithStdio(strings.NewReader(""), &out, &out))
	app.Cmd("show", "print a value", func(c *Ctx) error {
		p, err := c.Parse(nil)
		if err != nil {
			return err
		}
		return c.Print(p, v, view)
	})
	if err := app.Run(context.Background()); err != nil {
		t.Fatalf("run: %v", err)
	}
	return out.String()
}

func TestPrintTextByDefaultJSONOnFlag(t *testing.T) {
	rows := []textRow{{ID: "a1", Title: "First"}, {ID: "b2", Title: "Second <x>"}}
	want := "ID  TITLE\na1  First\nb2  Second <x>\n"
	if got := runPrint(t, nil, nil, rows, View{}); got != want {
		t.Fatalf("text list:\n%q\nwant\n%q", got, want)
	}
	var js bytes.Buffer
	if err := WriteJSON(&js, rows); err != nil {
		t.Fatal(err)
	}
	for _, flags := range [][]string{{"--json"}, {"--format", "json"}, {"--format=json"}} {
		if got := runPrint(t, nil, flags, rows, View{}); got != js.String() {
			t.Fatalf("%v: JSON differs:\n%s\nwant\n%s", flags, got, js.String())
		}
	}
	if got := runPrint(t, nil, []string{"--format", "table"}, rows, View{}); got != want {
		t.Fatalf("--format table:\n%q", got)
	}
}

func TestPrintOneValueAsLines(t *testing.T) {
	row := textRow{ID: "a1", Title: "First", Body: "line one\nline two", Meta: map[string]string{"by": "me"}}
	want := "id       a1\ntitle    First\nbody     line one\n         line two\nmeta.by  me\n"
	if got := runPrint(t, nil, nil, row, View{}); got != want {
		t.Fatalf("one value:\n%q\nwant\n%q", got, want)
	}
}

func TestPrintNestedListAsSection(t *testing.T) {
	v := map[string]any{"count": 1, "items": []textRow{{ID: "a1", Title: "First"}}}
	want := "count  1\n\nitems (1)\nID  TITLE\na1  First\n"
	if got := runPrint(t, nil, nil, v, View{}); got != want {
		t.Fatalf("nested:\n%q\nwant\n%q", got, want)
	}
}

func TestPrintViewLineColumnsAndText(t *testing.T) {
	rows := []textRow{{ID: "a1", Title: "First", Body: "b"}}
	if got := runPrint(t, nil, nil, rows, View{Line: "created a1"}); got != "created a1\n" {
		t.Fatalf("line: %q", got)
	}
	if got := runPrint(t, nil, nil, rows, View{Columns: []string{"id", "body"}}); got != "ID  BODY\na1  b\n" {
		t.Fatalf("view columns: %q", got)
	}
	if got := runPrint(t, nil, []string{"--columns", "title"}, rows, View{Columns: []string{"id"}}); got != "TITLE\nFirst\n" {
		t.Fatalf("--columns: %q", got)
	}
	if got := runPrint(t, nil, []string{"--columns", ColumnsAll}, rows, View{Columns: []string{"id"}}); got != "ID  TITLE  BODY\na1  First  b\n" {
		t.Fatalf("--columns all: %q", got)
	}
	text := Object{{Key: "name", Value: "shown"}}
	textView := View{Text: func() (any, error) { return text, nil }}
	if got := runPrint(t, nil, nil, rows, textView); got != "name  shown\n" {
		t.Fatalf("view text: %q", got)
	}
	if got := runPrint(t, nil, nil, []textRow{}, View{}); got != "(none)\n" {
		t.Fatalf("empty: %q", got)
	}
}

func TestAppFormatDecidesDefault(t *testing.T) {
	rows := []textRow{{ID: "a1", Title: "First"}}
	var js bytes.Buffer
	if err := WriteJSON(&js, rows); err != nil {
		t.Fatal(err)
	}
	if got := runPrint(t, []string{EnvFormat + "=json"}, nil, rows, View{}); got != js.String() {
		t.Fatalf("ODEN_FORMAT=json: %q", got)
	}
	if got := runPrint(t, []string{EnvFormat + "=json"}, []string{"--format", "table"}, rows, View{}); !strings.HasPrefix(got, "ID") {
		t.Fatalf("--format table over ODEN_FORMAT: %q", got)
	}
	app := New("demo", nil, WithEnv(nil), WithFormat(FormatJSON))
	if app.OutputFormat() != FormatJSON || Child(app, "sub", nil).OutputFormat() != FormatJSON {
		t.Fatalf("WithFormat not kept: %q", app.OutputFormat())
	}
	if New("demo", nil, WithEnv(nil), WithFormat("yaml")).OutputFormat() != DefaultFormat {
		t.Fatal("an unknown format falls back to DefaultFormat")
	}
}
