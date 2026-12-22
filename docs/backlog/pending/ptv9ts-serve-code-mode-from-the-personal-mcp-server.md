---
title: Serve Code Mode from the personal MCP server
priority: p2
section: libs
topics:
    - mcp
    - codemode
---
`lib/mcpserver` is the personal MCP envelope, and the personal apps (ralvafi 44 tools, ralvagym 15,
autoreports 17, ralvadocket 13) have the same problem as the PLC gateways: a harness without Code
Mode only sees the flat list.

Goal: the same two tools the busbar item describes (`busbar#nacztz`), in `lib/mcpserver`:
- `search(query, limit)` over a compact entry list the server publishes.
- `execute(code)` behind its own group, with the sandbox limits and the dispatch audit.

Rule: `lib` implements its own. Personal projects and libraries do not import from Automation
Labs, and Automation Labs does not import from them, so there is no shared module to adopt: the
Go `search`/`execute` here are written against `lib/mcpserver` and the personal apps' needs only.
The wire shape (tool names, arguments, answer envelope) stays the same by convention, so a model
sees one surface, but the code is independent.

Exit: one personal app serves `search` + `execute` as a group, and its tool list is measured
against the flat one.
