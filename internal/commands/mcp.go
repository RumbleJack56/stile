package commands

import (
	"context"
	"fmt"
	"os"

	"stile/internal/mcp"
)

func MCP(args []string) int {
	if err := mcp.Serve(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "stile mcp: %v\n", err)
		return 1
	}
	return 0
}
