package commands

import (
	"flag"
	"fmt"
	"io"
	"os"
)

func usageError(name, usage, problem string) int {
	fmt.Fprintf(os.Stderr, "stile %s: %s\nusage: stile %s\nsee: stile help %s\n", name, problem, usage, name)
	return 2
}

func failure(name string, err error) int {
	fmt.Fprintf(os.Stderr, "stile %s: %v\n", name, err)
	return 1
}

func newFlags(name string) *flag.FlagSet {
	flags := flag.NewFlagSet(name, flag.ContinueOnError)
	flags.SetOutput(io.Discard)
	return flags
}

func rejectArguments(name string, args []string) int {
	if len(args) == 0 {
		return 0
	}
	return usageError(name, name, fmt.Sprintf("takes no arguments or flags, got %q", args[0]))
}
