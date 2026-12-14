package oden

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func TestTutorial(t *testing.T) {
	app, out, _ := testApp(t, fakeFS{"/bin": {"mtm-web": 0o755}}, "/bin", WithBuiltins())
	app.HelpText, app.HelpBrief = "Full tool overview.", "Quick tool overview."
	neverRun := func(context.Context, []string) error {
		t.Fatal("tutorial dispatched the command")
		return nil
	}
	app.Add(
		Command{Name: "project", Aliases: []string{"p"}, Purpose: "Organize work.", Summary: "manage projects", Children: []Command{
			{Name: "admin", Children: []Command{
				{Name: "deploy", Aliases: []string{"ship"}, Details: "Deploys the service.", Purpose: "Publish a build.", Usage: "--target SITE", Run: neverRun,
					Parameters: []Parameter{
						{Name: "target", Flag: "--target", Short: "-t", Required: true, Repeatable: true, Default: "test", Choices: []string{"test", "live"}, Description: "Destination"},
						{Name: "json", Type: "bool", Description: "Use JSON"},
					}},
				{Name: "hidden", Hidden: true, Summary: "Hidden child."},
			}},
			{Name: "list", Summary: "List projects.", Run: neverRun},
			{Name: "lint", Summary: "Check projects.", Run: neverRun},
		}},
		Command{Name: "memory", Namespace: "extensions", Summary: "Namespace command."},
		Command{Name: "internal", Audience: AudienceMachine, Summary: "Machine command."},
	)
	run := func(t *testing.T, args ...string) string {
		t.Helper()
		out.Reset()
		app.Args = append([]string{"tutorial"}, args...)
		if err := app.Run(context.Background()); err != nil {
			t.Fatal(err)
		}
		return out.String()
	}

	t.Run("full walkthrough", func(t *testing.T) {
		got := run(t)
		checkHelpWhitespace(t, got)
		for _, want := range []string{"Organize work.", "manage projects", "Subcommands: admin, lint, list",
			"mtm project admin deploy\n", "Publish a build.", "List projects.", "mtm web\n", "Runs /bin/mtm-web."} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
		for _, unwanted := range []string{"mtm commands\n", "mtm help\n", "mtm internal\n", "mtm memory\n", "Hidden child."} {
			if strings.Contains(got, unwanted) {
				t.Errorf("unexpected %q in:\n%s", unwanted, got)
			}
		}
		if !strings.HasSuffix(got, "mtm overview\nQuick tool overview.\n\nUsage: mtm <command> [args...]\nRun 'mtm tutorial <command>' for a focused walkthrough.\n") {
			t.Fatalf("overview must follow all commands:\n%s", got)
		}
	})

	t.Run("focused nested aliases and prefix", func(t *testing.T) {
		got := run(t, "p", "adm", "ship")
		checkHelpWhitespace(t, got)
		for _, want := range []string{"Purpose:\n  Publish a build.", "What it does:\n  Deploys the service.",
			"-t, --target <string>", "(required, repeatable) Destination", "default: test", "choices: test, live", "--json"} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
		if strings.Contains(got, "List projects.") || !strings.HasSuffix(got, "Usage: mtm project admin deploy --target SITE\n") {
			t.Fatalf("incorrect focused scope or usage:\n%s", got)
		}
	})

	t.Run("summary fallback", func(t *testing.T) {
		got := run(t, "project", "list")
		if !strings.Contains(got, "Purpose:\n  List projects.") || strings.Count(got, "List projects.") != 1 {
			t.Fatalf("expected one summary fallback:\n%s", got)
		}
	})

	t.Run("focused group with all", func(t *testing.T) {
		got := run(t, "project", "--all")
		if !strings.Contains(got, "Hidden child.") || !strings.Contains(got, "Full tool overview.") ||
			!strings.HasSuffix(got, "Usage: mtm project <command> [args...]\n") {
			t.Fatalf("incorrect group walkthrough:\n%s", got)
		}
	})

	t.Run("all commands", func(t *testing.T) {
		got := run(t, "--all")
		for _, want := range []string{"Full tool overview.", "mtm tutorial\n", "mtm catalog\n", "Hidden child.", "Machine command.", "Namespace command."} {
			if !strings.Contains(got, want) {
				t.Errorf("missing %q in:\n%s", want, got)
			}
		}
	})

	t.Run("structured JSON", func(t *testing.T) {
		got := run(t, "--json", "p", "admin")
		var doc tutorialDoc
		if err := json.Unmarshal([]byte(got), &doc); err != nil {
			t.Fatalf("decode tutorial: %v\n%s", err, got)
		}
		if doc.Invocation != "mtm project admin" || len(doc.Commands) != 1 || len(doc.Commands[0].Subcommands) != 1 {
			t.Fatalf("unexpected tutorial: %+v", doc)
		}
		deploy := doc.Commands[0].Subcommands[0]
		if deploy.Name != "deploy" || deploy.Details != "Deploys the service." || deploy.Purpose != "Publish a build." || len(deploy.Options) != 2 {
			t.Fatalf("unexpected deploy entry: %+v", deploy)
		}
		option := deploy.Options[0]
		if option.Type != "string" || option.Short != "-t" || !option.Required || !option.Repeatable || option.Default != "test" || len(option.Choices) != 2 {
			t.Fatalf("incomplete option: %+v", option)
		}
	})

	t.Run("invalid paths and flags", func(t *testing.T) {
		for _, tc := range []struct {
			args []string
			code int
			want string
		}{
			{[]string{"p", "li"}, 1, "ambiguous"},
			{[]string{"p", "missing"}, 1, "no command"},
			{[]string{"p", "list", "extra"}, 1, "no subcommand"},
			{[]string{"--unknown"}, 2, "unknown flag"},
		} {
			out.Reset()
			app.Args = append([]string{"tutorial"}, tc.args...)
			err := app.Run(context.Background())
			if ExitCode(err) != tc.code || err == nil || !strings.Contains(err.Error(), tc.want) || out.Len() != 0 {
				t.Errorf("%v: got %v with output %q", tc.args, err, out)
			}
		}
	})
}
