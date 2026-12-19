---
name: stile-protocol
description: How to work in a repo that uses Stile, a local review gate between you and the human's real branch. Use at the start of every turn in a repo that has a stile.toml.
---

# Stile protocol

This repo uses Stile. The human reviews your work through Stile before it reaches their branch.

1. At the start of every turn, call the `get_status` tool of the `stile` MCP server (`mcp__stile__get_status`). It tells you which Stile project you are working in.
2. If `get_status` is missing or returns an error, tell the human exactly what it said and stop. Do not guess the project state or work around it.
