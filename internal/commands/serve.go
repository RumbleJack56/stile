package commands

import (
	"fmt"
	"os"

	"stile/internal/daemon"
)

func Serve(args []string) int {
	if err := daemon.Serve(); err != nil {
		fmt.Fprintf(os.Stderr, "stile serve: %v\n", err)
		return 1
	}
	return 0
}
