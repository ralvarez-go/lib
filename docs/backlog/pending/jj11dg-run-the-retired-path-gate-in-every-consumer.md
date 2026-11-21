---
title: Run the retired-path gate in every consumer
priority: p2
section: consumers
---
`lib` has `task paths:check` and `ralvafi` copied the idea; no other consumer has it. Worktrees still pin `go.ralva.dev/restkit`, `ginkit`, `mcpkit` and `termkit` (`ralvapass.rename`, `ralvasend.rename`, `ralvadocket.wt/*`), and the module cache resolves them silently, so two copies of a type can link at once.

Extract the check to `repokit paths` (its own item), then wire `task paths:check` into `task check` of every consumer: `ralvafi`, `ralvagym`, `ralvapass`, `ralvasend`, `autobacklog`, `autoreports`, `ralvadocket`, `ralvaskills`, `repuestos-edge-insiders`, `uns-platform`.

Exit: reintroducing a retired path fails in each repo, with no local copy of the allow-list.
