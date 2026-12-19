package commands

import (
	"fmt"
	"os"

	"stile/internal/daemon"
)

const ServeUsage = "serve"

func Serve(args []string) int {
	if exit := rejectArguments("serve", args); exit != 0 {
		return exit
	}
	if err := daemon.Serve(); err != nil {
		fmt.Fprintf(os.Stderr, "stile serve: %v\n", err)
		return 1
	}
	return 0
}
