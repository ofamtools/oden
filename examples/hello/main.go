// Command hello demonstrates purpose metadata and context handlers (greet, echo, cat, lines) and
// any hello-<sub> executable on PATH. Try it:
//
//	go build -o /tmp/hello ./examples/hello
//	PATH="$PWD/examples/hello/bin:$PATH" /tmp/hello help
//	PATH="$PWD/examples/hello/bin:$PATH" /tmp/hello we   # runs bin/hello-web
package main

import (
	"context"
	"io"
	"os"
	"strings"

	"ofam.dev/oden"
)

func main() {
	app := oden.New("hello", os.Args[1:], oden.WithBuiltins())
	app.HelpBrief = "Greet someone or work with text from arguments, files, and stdin."
	app.HelpText = app.HelpBrief + "\nCommands named hello-<command> on PATH also appear here."
	app.Add(oden.Command{
		Name: "greet", Aliases: []string{"hi"}, Summary: "say hello",
		Purpose: "Send a short greeting to someone.",
		Usage:   "[name]",
		Handle: func(c *oden.Ctx) error {
			return c.Printf("hello, %s\n", c.Arg(0, "world"))
		},
	})
	app.Add(oden.Command{
		Name: "echo", Summary: "print the arguments",
		Purpose: "See the words passed to this command.",
		Usage:   "[word...]",
		Handle: func(c *oden.Ctx) error {
			return c.Println(strings.Join(c.Args, " "))
		},
	})
	app.Add(oden.Command{
		Name: "cat", Summary: "concatenate files or stdin",
		Purpose: "Combine files or piped input into one stream.",
		Usage:   "[file...]",
		Handle: func(c *oden.Ctx) error {
			in := c.Input()
			defer in.Close()
			_, err := io.Copy(c.Stdout, in)
			return err
		},
	})
	app.Add(oden.Command{
		Name: "lines", Summary: "number input lines",
		Purpose: "Refer to a particular line by number.",
		Usage:   "[file...]",
		Handle: func(c *oden.Ctx) error {
			n := 0
			for line, err := range c.Lines() {
				if err != nil {
					return err
				}
				n++
				if err := c.Printf("%d: %s\n", n, line); err != nil {
					return err
				}
			}
			return nil
		},
	})
	os.Exit(oden.Report(os.Stderr, "hello", app.Run(context.Background())))
}
