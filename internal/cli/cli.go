package cli

import (
	"fmt"
	"io"
	"os"
	"strings"
)

const (
	commandsMarker = "@commands@"
	helpUsage      = "help [command|terms|guide]"
)

type Command struct {
	Name    string
	Usage   string
	Who     string
	Summary string
	Run     func(args []string) int
}

type CLI struct {
	Name           string
	Description    string
	DefaultCommand string
	Commands       []Command
	Overview       string
	Page           func(name string) (string, bool)
}

func (c *CLI) Run(args []string) int {
	name := c.DefaultCommand
	if len(args) > 0 {
		name, args = args[0], args[1:]
	}
	if name == "help" {
		return c.runHelp(args)
	}
	if name == "-h" || name == "--help" {
		c.printOverview(os.Stdout)
		return 0
	}

	command, found := c.find(name)
	if !found {
		fmt.Fprintf(os.Stderr, "%s: unknown command %q\ncommands: %s, help\nrun `%s help` for the manual\n", c.Name, name, c.commandNames(), c.Name)
		return 2
	}
	if wantsHelp(args) {
		c.printCommand(os.Stdout, command)
		return 0
	}
	return command.Run(args)
}

func (c *CLI) runHelp(args []string) int {
	if len(args) == 0 || args[0] == "help" {
		c.printOverview(os.Stdout)
		return 0
	}
	for end := len(args); end > 0; end-- {
		name := strings.Join(args[:end], " ")
		if command, found := c.find(name); found {
			c.printCommand(os.Stdout, command)
			return 0
		}
		if text, found := c.Page(name); found {
			fmt.Fprint(os.Stdout, text)
			return 0
		}
	}
	fmt.Fprintf(os.Stderr, "%s help: no help for %q\ncommands: %s, terms, guide\nrun `%s help` for the manual\n", c.Name, strings.Join(args, " "), c.commandNames(), c.Name)
	return 2
}

func (c *CLI) find(name string) (Command, bool) {
	for _, command := range c.Commands {
		if command.Name == name {
			return command, true
		}
	}
	return Command{}, false
}

func (c *CLI) commandNames() string {
	names := make([]string, len(c.Commands))
	for i, command := range c.Commands {
		names[i] = command.Name
	}
	return strings.Join(names, ", ")
}

func wantsHelp(args []string) bool {
	for _, arg := range args {
		switch arg {
		case "--":
			return false
		case "-h", "-help", "--help":
			return true
		}
	}
	return false
}

func (c *CLI) printOverview(w io.Writer) {
	fmt.Fprintf(w, "%s: %s\n\n", c.Name, c.Description)
	fmt.Fprint(w, strings.Replace(c.Overview, commandsMarker, c.commandTable(), 1))
}

func (c *CLI) commandTable() string {
	usageWidth := len(helpUsage)
	whoWidth := len("either")
	for _, command := range c.Commands {
		usageWidth = max(usageWidth, len(command.Usage))
		whoWidth = max(whoWidth, len(command.Who))
	}

	var table strings.Builder
	row := func(usage, who, summary string) {
		fmt.Fprintf(&table, "  %-*s  %-*s  %s\n", usageWidth, usage, whoWidth, who, summary)
	}
	row("command", "who", "what it does")
	for _, command := range c.Commands {
		row(command.Usage, command.Who, command.Summary)
	}
	row(helpUsage, "either", "manual, one command, terms, guide")
	return strings.TrimRight(table.String(), "\n")
}

func (c *CLI) printCommand(w io.Writer, command Command) {
	fmt.Fprintf(w, "%s %s: %s\n", c.Name, command.Name, command.Summary)
	fmt.Fprintf(w, "usage: %s %s\n", c.Name, command.Usage)
	fmt.Fprintf(w, "who:   %s\n\n", command.Who)
	if text, found := c.Page(command.Name); found {
		fmt.Fprint(w, text)
	}
}
