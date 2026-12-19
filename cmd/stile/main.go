package main

import (
	"fmt"
	"os"
)

var version = "dev"

func main() {
	if len(os.Args) > 1 && os.Args[1] == "version" {
		fmt.Printf("stile %s\n", version)
		return
	}
	fmt.Fprintf(os.Stderr, "stile %s (scaffold)\n", version)
}
