package oden

import (
	"context"
	"fmt"
	"io"
	"slices"
	"strings"
)

const tutorialName = "tutorial"

func (a *App) tutorialBuiltin() Command {
	parameters := []Parameter{
		{Name: "all", Type: "bool", Description: "Include builtins, machine commands, hidden commands and namespace members."},
		{Name: "json", Type: "bool", Description: "Write the walkthrough as structured JSON."},
		{Name: "format", Type: "string", Choices: Formats, Description: "Choose the output format."},
	}
	return Command{
		Name: tutorialName, Summary: "walk through commands and their options",
		Purpose: "Find the command and options for what you want to do.",
		Usage:   "[--all] [--json] [<command> [<subcommand>...]]", Parameters: parameters,
		Run: func(_ context.Context, args []string) error {
			flags, err := ParseFlags(args, parameters)
			if err != nil {
				return &ExitError{Code: 2, Err: err}
			}
			if flags.Has("columns") {
				return &ExitError{Code: 2, Err: fmt.Errorf("unknown flag: --columns")}
			}
			return a.tutorial(flags.Positional(), flags.Bool("all"), flags.Format() == FormatJSON)
		},
	}
}

// tutorialCommand is the invocation from this level, when the builtin owns
// its name here or on an enclosing declarative command group.
func (a *App) tutorialCommand() string {
	if a.invocation != "" {
		return a.tutorialHint
	}
	if e := a.Catalog().Lookup(tutorialName); e != nil && e.Command != nil && e.Command.builtin {
		return a.helpName() + " " + e.Name
	}
	return ""
}

type tutorialDoc struct {
	Invocation string            `json:"invocation"`
	Overview   string            `json:"overview,omitempty"`
	Usage      string            `json:"usage"`
	Next       string            `json:"next,omitempty"`
	Commands   []tutorialCommand `json:"commands"`
}

type tutorialCommand struct {
	Name        string            `json:"name"`
	Invocation  string            `json:"invocation"`
	Aliases     []string          `json:"aliases,omitempty"`
	Kind        Kind              `json:"kind"`
	Namespace   string            `json:"namespace,omitempty"`
	Purpose     string            `json:"purpose,omitempty"`
	Details     string            `json:"details,omitempty"`
	Options     []Parameter       `json:"options"`
	Usage       string            `json:"usage"`
	Subcommands []tutorialCommand `json:"subcommands,omitempty"`
}

func (a *App) tutorial(path []string, all, jsonOutput bool) error {
	doc := tutorialDoc{Invocation: a.helpName(), Overview: a.notes(all)}
	if len(path) == 0 {
		doc.Commands = a.tutorialCommands(all)
		doc.Usage = a.helpName() + " <command> [args...]"
		doc.Next = a.helpName() + " " + tutorialName + " <command>"
		if doc.Overview == "" {
			noun := "commands"
			if len(doc.Commands) == 1 {
				noun = "command"
			}
			doc.Overview = fmt.Sprintf("This walkthrough covers %d top-level %s.", len(doc.Commands), noun)
		}
	} else {
		var e *Entry
		level := a
		for i, word := range path {
			res := level.Catalog().Resolve(word)
			switch {
			case res.Ambiguous:
				return &ExitError{Code: 1, Err: fmt.Errorf("%s: %q is ambiguous", level.helpName(), word)}
			case !res.Resolved():
				return &ExitError{Code: 1, Err: fmt.Errorf("%s: no command %q", level.helpName(), word)}
			}
			e = res.Entry
			if i+1 < len(path) {
				if e.Command == nil || e.Command.Children == nil {
					return &ExitError{Code: 1, Err: fmt.Errorf("%s %s has no subcommand %q in the catalog", level.helpName(), e.Name, path[i+1])}
				}
				level = level.commandChild(e, nil)
			}
		}
		command := level.tutorialEntry(e, all)
		doc.Invocation, doc.Usage = command.Invocation, command.Usage
		doc.Commands = []tutorialCommand{command}
	}
	if jsonOutput {
		return a.writeJSON(doc)
	}
	return writeTutorial(a.Stdout, doc)
}

func (a *App) tutorialCommands(all bool) []tutorialCommand {
	commands := []tutorialCommand{}
	for _, e := range a.Catalog().Entries {
		if !all && (e.Audience == AudienceMachine || e.Command != nil && (e.Command.builtin || e.Command.Hidden || e.Command.Namespace != "")) {
			continue
		}
		commands = append(commands, a.tutorialEntry(e, all))
	}
	return commands
}

func (a *App) tutorialEntry(e *Entry, all bool) tutorialCommand {
	invocation := a.helpName() + " " + e.Name
	purpose, details := commandDescription(e)
	if e.Kind == KindExternal && details == "" {
		executable := e.Source
		if e.Sub != "" {
			executable += " " + e.Sub
		}
		details = "Runs " + executable + "."
	}
	options := slices.Clone(e.Parameters)
	if options == nil {
		options = []Parameter{}
	}
	for i := range options {
		options[i].Type = options[i].paramType()
		options[i].Repeatable = options[i].isRepeatable()
	}
	command := tutorialCommand{
		Name: e.Name, Invocation: invocation, Aliases: e.Aliases, Kind: e.Kind,
		Namespace: namespaceOf(e), Purpose: purpose, Details: details,
		Options: options, Usage: invocation + " " + commandArgs(e),
	}
	if e.Command != nil && e.Command.Children != nil {
		command.Subcommands = a.commandChild(e, nil).tutorialCommands(all)
	}
	return command
}

func writeTutorial(w io.Writer, doc tutorialDoc) error {
	var out strings.Builder
	if doc.Next == "" {
		fmt.Fprintln(&out, doc.Overview)
	} else {
		fmt.Fprintln(&out, "Tutorial for", doc.Invocation)
	}
	for _, command := range doc.Commands {
		writeTutorialCommand(&out, command, doc.Next != "")
	}
	if doc.Next != "" {
		fmt.Fprintf(&out, "\n%s overview\n", doc.Invocation)
		fmt.Fprintln(&out, doc.Overview)
	}
	fmt.Fprintln(&out, "\nUsage:", doc.Usage)
	if doc.Next != "" {
		fmt.Fprintf(&out, "Run '%s' for a focused walkthrough.\n", doc.Next)
	}
	return writeHelpText(w, out.String())
}

func writeTutorialCommand(w io.Writer, command tutorialCommand, includeUsage bool) {
	fmt.Fprintln(w, "\n"+command.Invocation)
	details := command.Details
	if len(command.Subcommands) != 0 {
		names := make([]string, 0, len(command.Subcommands))
		for _, child := range command.Subcommands {
			names = append(names, child.Name)
		}
		details = strings.TrimSpace(details + "\nSubcommands: " + strings.Join(names, ", "))
	}
	writeDescription(w, command.Purpose, details)
	writeOptions(w, command.Options)
	if includeUsage {
		fmt.Fprintln(w, "\nUsage:", command.Usage)
	}
	for _, child := range command.Subcommands {
		writeTutorialCommand(w, child, true)
	}
}
