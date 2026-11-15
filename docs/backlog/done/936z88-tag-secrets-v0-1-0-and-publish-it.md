---
title: Tag secrets v0.1.0 and publish it
priority: p2
section: libs
topics:
    - secrets
    - openbao
---
`go.ralva.dev/lib/secrets` is committed (`070b092`) and not tagged. It is stdlib-only: `Store`, an in-memory store, the contract
tests and an OpenBao adapter over `net/http` (KV v2, AppRole). Before tagging `secrets/v0.1.0`: read `git diff` of the public API once,
re-run `task check` and `task test`, and run the contract against a live OpenBao (`OPENBAO_TEST_ADDR` and the two credential files;
it passed on 2.7.2). Tags are the directory (`git -c tag.gpgSign=false tag secrets/v0.1.0`) and are never moved. The notifier's
VAPID item (ralvasend `58x3ps`) is blocked on this. Pushing the tag is ask-first.
