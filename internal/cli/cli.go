package cli

import (
	"fmt"
	"io"
	"os"
)

type Command struct {
	Name    string
	Summary string
	Run     func(args []string) int
}

type CLI struct {
	Name           string
	Description    string
	DefaultCommand string
	Commands       []Command
}

func (c *CLI) Run(args []string) int {
	name := c.DefaultCommand
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if name == "help" || name == "-h" || name == "--help" {
		c.printUsage(os.Stdout)
		return 0
	}

	for _, command := range c.Commands {
		if command.Name == name {
			return command.Run(args)
		}
	}
	fmt.Fprintf(os.Stderr, "%s: unknown command %q\n\n", c.Name, name)
	c.printUsage(os.Stderr)
	return 2
}

func (c *CLI) printUsage(w io.Writer) {
	fmt.Fprintf(w, "%s: %s\n\n", c.Name, c.Description)
	fmt.Fprintf(w, "usage: %s [command]\n\n", c.Name)
	fmt.Fprintln(w, "commands:")
	for _, command := range c.Commands {
		fmt.Fprintf(w, "  %-8s %s\n", command.Name, command.Summary)
	}
	fmt.Fprintf(w, "  %-8s %s\n", "help", "show this help")
	fmt.Fprintf(w, "\nwith no command, %s runs %s.\n", c.Name, c.DefaultCommand)
}
