package commands

import (
	"fmt"
	"os"
)

func notImplemented(what string) {
	fmt.Fprintf(os.Stderr, "stile: %s: not implemented yet\n", what)
}
