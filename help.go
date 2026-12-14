package oden

import (
	"fmt"
	"io"
	"slices"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Parameter describes a command flag/argument for help, machine discovery,
// and declarative flag parsing (ParseFlags / Ctx.Parse).
type Parameter struct {
	Name        string   `json:"name"`
	Flag        string   `json:"flag,omitempty"`
	Short       string   `json:"short,omitempty"`
	Type        string   `json:"type,omitempty"`
	Default     string   `json:"default,omitempty"`
	Description string   `json:"description,omitempty"`
	Required    bool     `json:"required,omitempty"`
	Repeatable  bool     `json:"repeatable,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Choices     []string `json:"choices,omitempty"`
	Source      string   `json:"source,omitempty"`
	Free        bool     `json:"free,omitempty"`
}

func (p Parameter) flagName() string {
	if p.Flag != "" {
		return strings.TrimLeft(p.Flag, "-")
	}
	return p.Name
}

func (p Parameter) shortName() string {
	return strings.TrimLeft(p.Short, "-")
}

func (p Parameter) paramType() string {
	if p.Type != "" {
		return p.Type
	}
	return "string"
}

func (p Parameter) allowedValues() []string {
	if len(p.Enum) != 0 {
		return p.Enum
	}
	return p.Choices
}

func (p Parameter) isRepeatable() bool {
	return p.Repeatable || p.Type == "list"
}

func helpFlag(word string) bool { return word == "-h" || word == "--help" }

func (a *App) helpName() string {
	if a.invocation != "" {
		return a.invocation
	}
	return a.Name
}

func helpRequest(args []string) (all, ok bool) {
	switch len(args) {
	case 1:
		return false, helpFlag(args[0])
	case 2:
		if helpFlag(args[0]) && args[1] == "--all" || args[0] == "--all" && helpFlag(args[1]) {
			return true, true
		}
	}
	return false, false
}

func (a *App) notes(all bool) string {
	if !all && strings.TrimSpace(a.HelpBrief) != "" {
		return cleanHelpText(a.HelpBrief)
	}
	return cleanHelpText(a.HelpText)
}

func (a *App) commandHelp(w io.Writer, e *Entry) error {
	var out strings.Builder
	fmt.Fprintln(&out, a.notes(true))
	name := a.helpName() + " " + e.Name
	purpose, details := commandDescription(e)
	fmt.Fprintln(&out, "\n"+name)
	writeDescription(&out, purpose, details)
	writeOptions(&out, e.Parameters)
	fmt.Fprintln(&out, "\nUsage:", name, commandArgs(e))
	return writeHelpText(w, out.String())
}

func commandDescription(e *Entry) (purpose, details string) {
	purpose = cleanHelpText(e.Purpose)
	summary := cleanHelpText(e.Summary)
	details = cleanHelpText(e.Details)
	if purpose == "" {
		purpose = summary
	}
	if details == "" {
		details = summary
	}
	if details == purpose {
		details = ""
	}
	return purpose, details
}

func commandArgs(e *Entry) string {
	if usage := cleanHelpText(e.Usage); usage != "" {
		return usage
	}
	if e.Command != nil && e.Command.Children != nil {
		return "<command> [args...]"
	}
	return "[args...]"
}

func writeDescription(w io.Writer, purpose, details string) {
	if purpose != "" {
		fmt.Fprintf(w, "\nPurpose:\n  %s\n", wrapHelpText(purpose, "  ", 78))
	}
	if details != "" {
		fmt.Fprintf(w, "\nWhat it does:\n  %s\n", wrapHelpText(details, "  ", 78))
	}
}

func writeOptions(w io.Writer, parameters []Parameter) {
	if len(parameters) != 0 {
		fmt.Fprintln(w, "\nOptions:")
		writeParameters(w, parameters, "  ")
	}
}

func writeParameters(w io.Writer, parameters []Parameter, indent string) {
	labels := make([]string, len(parameters))
	width := 0
	for i, p := range parameters {
		label := "--" + p.flagName()
		if short := p.shortName(); short != "" {
			label = "-" + short + ", " + label
		}
		if kind := p.paramType(); kind != "bool" {
			label += " <" + kind + ">"
		}
		labels[i] = label
		width = max(width, utf8.RuneCountInString(label))
	}
	for i, p := range parameters {
		var attrs []string
		if p.Required {
			attrs = append(attrs, "required")
		}
		if p.isRepeatable() {
			attrs = append(attrs, "repeatable")
		}
		desc := cleanHelpText(p.Description)
		if len(attrs) != 0 {
			desc = strings.TrimSpace("(" + strings.Join(attrs, ", ") + ") " + desc)
		}
		if desc == "" {
			fmt.Fprintln(w, indent+labels[i])
		} else {
			continuation := indent + strings.Repeat(" ", width+2)
			if width+len(indent) > 40 {
				fmt.Fprintln(w, indent+labels[i])
				continuation = indent + "  "
				fmt.Fprintln(w, continuation+wrapHelpText(desc, continuation, 80-len(continuation)))
			} else {
				fmt.Fprintf(w, "%s%-*s  %s\n", indent, width, labels[i], wrapHelpText(desc, continuation, 80-len(continuation)))
			}
		}
		if p.Default != "" {
			fmt.Fprintf(w, "%s  default: %s\n", indent, strings.TrimSpace(p.Default))
		}
		if vals := p.allowedValues(); len(vals) != 0 {
			fmt.Fprintf(w, "%s  choices: %s\n", indent, strings.Join(vals, ", "))
		}
		if p.Source != "" {
			fmt.Fprintf(w, "%s  from: %s\n", indent, strings.TrimSpace(p.Source))
		}
		if p.Free {
			fmt.Fprintf(w, "%s  other values are accepted\n", indent)
		}
	}
}

// wrapHelpText wraps prose lines and preserves explicit line breaks and indentation.
func wrapHelpText(text, indent string, width int) string {
	var lines []string
	for _, line := range strings.Split(text, "\n") {
		if utf8.RuneCountInString(line) <= width || strings.HasPrefix(line, " ") || strings.HasPrefix(line, "\t") {
			lines = append(lines, line)
			continue
		}
		var row string
		for _, word := range strings.Fields(line) {
			if row != "" && utf8.RuneCountInString(row)+1+utf8.RuneCountInString(word) > width {
				lines = append(lines, row)
				row = ""
			}
			if row != "" {
				row += " "
			}
			row += word
		}
		lines = append(lines, row)
	}
	return strings.Join(lines, "\n"+indent)
}

func cleanHelpText(text string) string {
	lines := strings.Split(strings.TrimSpace(text), "\n")
	var clean []string
	for _, line := range lines {
		line = strings.TrimRightFunc(line, unicode.IsSpace)
		if line != "" || len(clean) > 0 && clean[len(clean)-1] != "" {
			clean = append(clean, line)
		}
	}
	return strings.Join(clean, "\n")
}

func writeHelpText(w io.Writer, text string) error {
	_, err := io.WriteString(w, cleanHelpText(text)+"\n")
	return err
}

// Help writes the default help: the bin's own commands separated by
// audience, then by optional category, and one line per namespace (a
// Command's Namespace) instead of its members. Hidden commands and the
// shadowed-claim lines are left out; HelpAll lists everything.
func (a *App) Help(w io.Writer) { a.help(w, false) }

// HelpAll writes the full help: every command, hidden ones and namespace
// members included, with the claims each one shadows.
func (a *App) HelpAll(w io.Writer) { a.help(w, true) }

// namespaceOf is the namespace an entry's inline command belongs to.
func namespaceOf(e *Entry) string {
	if e.Command == nil {
		return ""
	}
	return e.Command.Namespace
}

func (a *App) help(w io.Writer, all bool) {
	var out strings.Builder
	fmt.Fprintln(&out, a.notes(all))
	var human, machine, builtins, heads []*Entry
	members := map[string]int{}
	var order []string
	entries := a.Catalog().Entries
	for _, e := range entries {
		if !all {
			if ns := namespaceOf(e); ns != "" {
				if !slices.Contains(order, ns) {
					order = append(order, ns)
				}
				switch {
				case e.Command.NamespaceHead:
					heads = append(heads, e)
				case !e.Command.Hidden:
					members[ns]++
				}
				continue
			}
			if e.Command != nil && e.Command.Hidden {
				continue
			}
		}
		switch {
		case e.Command != nil && e.Command.builtin:
			builtins = append(builtins, e)
		case e.Audience == AudienceMachine:
			machine = append(machine, e)
		default:
			human = append(human, e)
		}
	}
	if len(builtins) != 0 {
		if all {
			fmt.Fprintln(&out, "\nBuiltins:")
			a.list(&out, builtins, true, false)
		} else {
			names := make([]string, 0, len(builtins))
			for _, e := range builtins {
				names = append(names, e.Name)
			}
			fmt.Fprintf(&out, "\nBuiltins: %s\n", strings.Join(names, ", "))
		}
	}
	if len(machine) != 0 {
		fmt.Fprintln(&out, "\nMachine commands:")
		a.list(&out, machine, all, !all)
	}
	a.writeNamespaces(&out, a.namespaceLines(order, heads, members))
	if len(human) != 0 {
		fmt.Fprintln(&out, "\nCommands:")
		a.list(&out, human, all, !all && a.merge == nil)
	}
	if a.merge != nil && a.merge.passThrough {
		fmt.Fprintf(&out, "\nOther words run %s (%s).\n", a.merge.name, a.merge.path)
	}
	fmt.Fprintf(&out, "\nUsage: %s <command> [args...]\n", a.helpName())
	if len(entries) != 0 {
		fmt.Fprintf(&out, "Next: '%s <command> --help'", a.helpName())
		if tutorial := a.tutorialCommand(); tutorial != "" {
			fmt.Fprintf(&out, " · '%s [command]'", tutorial)
		}
		fmt.Fprintln(&out)
	}
	_ = writeHelpText(w, out.String())
}

type namespaceLine struct{ names, summary string }

// namespaceLines builds one line per namespace, in first-seen order: the
// namespace's head command when it has one (its names and summary), else
// the namespace's name and its member count. Each line says how to list
// the members.
func (a *App) namespaceLines(order []string, heads []*Entry, members map[string]int) []namespaceLine {
	var lines []namespaceLine
	for _, ns := range order {
		line := namespaceLine{names: ns, summary: fmt.Sprintf("(+%d commands)", members[ns])}
		word := ns
		for _, h := range heads {
			if h.Command.Namespace == ns {
				line.names = strings.Join(append([]string{h.Name}, h.Aliases...), ", ")
				if h.Summary != "" {
					line.summary = h.Summary
				}
				word = h.Name
				if len(h.Aliases) != 0 {
					word = h.Aliases[0]
				}
				break
			}
		}
		line.summary += fmt.Sprintf(": %s help --all, or %s %s", a.helpName(), a.helpName(), word)
		lines = append(lines, line)
	}
	return lines
}

func (a *App) writeNamespaces(w io.Writer, lines []namespaceLine) {
	if len(lines) == 0 {
		return
	}
	width := 0
	for _, l := range lines {
		width = max(width, len(l.names))
	}
	fmt.Fprintln(w, "\nNamespaces:")
	for _, l := range lines {
		fmt.Fprintf(w, "  %-*s  %s\n", width, l.names, l.summary)
	}
}

// List writes entries grouped by optional category, with uncategorized
// entries under Other. Without categories it keeps a flat listing.
func (a *App) List(w io.Writer, entries []*Entry) { a.list(w, entries, true, false) }

// list is List; claims includes namespace and builtin shadowed claims.
func (a *App) list(w io.Writer, entries []*Entry, claims, compact bool) {
	categorized := false
	for _, e := range entries {
		if e.Category != "" {
			categorized = true
			break
		}
	}
	if !categorized {
		a.listEntries(w, entries, claims, compact)
		return
	}
	groups := map[string][]*Entry{}
	for _, e := range entries {
		category := e.Category
		if category == "" {
			category = "Other"
		}
		groups[category] = append(groups[category], e)
	}
	keys := make([]string, 0, len(groups))
	for category := range groups {
		keys = append(keys, category)
	}
	sort.Strings(keys)
	for _, category := range keys {
		fmt.Fprintf(w, "\n%s:\n", category)
		a.listEntries(w, groups[category], claims, compact)
	}
}

func (a *App) listEntries(w io.Writer, entries []*Entry, claims, compact bool) {
	names := make([]string, len(entries))
	summaries := make([]string, len(entries))
	nameW, sumW := 0, 0
	for i, e := range entries {
		names[i] = strings.Join(append([]string{e.Name}, e.Aliases...), ", ")
		summaries[i] = strings.Join(strings.Fields(e.Summary), " ")
		nameW = max(nameW, utf8.RuneCountInString(names[i]))
		sumW = max(sumW, utf8.RuneCountInString(summaries[i]))
	}
	for i, e := range entries {
		summary := summaries[i]
		line := fmt.Sprintf("  %-*s  %-10s  %-*s  %s", nameW, names[i], "("+string(e.Kind)+")", sumW, summary, e.Source)
		if compact {
			if summary == "" && e.Kind == KindExternal {
				summary = e.Source
			}
			line = fmt.Sprintf("  %-*s  %s", nameW, names[i], summary)
		}
		fmt.Fprintln(w, strings.TrimRight(line, " "))
		for _, c := range e.Shadowed {
			if !claims && a.claimIsNamespaced(c) {
				continue // a namespace member's claim is for HelpAll, which, info
			}
			label := string(c.Kind)
			if c.AliasOf != "" {
				label = fmt.Sprintf("alias %s of %s", c.Name, c.AliasOf)
			}
			verb := "shadows"
			if c.Merged {
				verb = "merges"
			}
			fmt.Fprintf(w, "  %-*s  %s %s %s\n", nameW, "", verb, label, c.Source)
		}
		if claims && a.invocation != "" {
			for line := range strings.Lines(cleanHelpText(e.Details)) {
				fmt.Fprintf(w, "    %s\n", strings.TrimSuffix(line, "\n"))
			}
			writeParameters(w, e.Parameters, "    ")
		}
	}
}

// claimIsNamespaced reports whether a shadowed alias claim is on a
// command of a namespace or a hidden one, or a builtin that an app command
// replaced.
func (a *App) claimIsNamespaced(c Claim) bool {
	if c.builtin {
		return true
	}
	if c.AliasOf == "" {
		return false
	}
	e := a.Catalog().Lookup(c.AliasOf)
	return e != nil && e.Command != nil && (e.Command.Namespace != "" || e.Command.Hidden)
}
