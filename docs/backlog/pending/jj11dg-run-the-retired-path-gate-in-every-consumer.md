---
title: Run the retired-path gate in every consumer
priority: p2
section: consumers
---
`lib` has `task paths:check` and `ralvafi` copied the idea; no other consumer has it. Worktrees still pin `go.ralva.dev/restkit`, `ginkit`, `mcpkit` and `termkit` (`ralvapass.rename`, `ralvasend.rename`, `ralvadocket.wt/*`), and the module cache resolves them silently, so two copies of a type can link at once.

Extract the check to `repokit paths` (its own item), then wire `task paths:check` into `task check` of every consumer: `ralvafi`, `ralvagym`, `ralvapass`, `ralvasend`, `autobacklog`, `autoreports`, `ralvadocket`, `ralvaskills`, `repuestos-edge-insiders`, `uns-platform`.

Exit: reintroducing a retired path fails in each repo, with no local copy of the allow-list.

### Progress 2026-11-21
`repokit paths` v0.4.0 is published and every consumer carries `task paths:check`; all ten pass.
`lib` runs it from `task check` (`b301e77`) and `repuestos-edge-insiders` from its `check` (`606435d`).
The rest have no aggregate `check`, so CI coverage is what is left, per what each workflow already
calls:
- runs `task lint` (make `lint` depend on it): `ralvagym`, `ralvaskills`
- runs `task ci` (add it there): `autobacklog`, `ralvadocket`
- runs explicit gates (add a workflow step): `ralvafi`, `uns-platform` (`task gate`)
- calls no task (add a step, or leave it local): `ralvapass`, `ralvasend`, `autoreports`,
  `repuestos-edge-insiders`
2026-11-21: every consumer branch is pushed. `uns-platform` landed after a rebase onto `origin/main`
that dropped nine duplicate commits (backup branch `backup/uns-before-rebase-20261121`); its
`task paths:check` passes and its CI still needs the step.
