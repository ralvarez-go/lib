---
title: Decide the tag dates
priority: p3
section: tooling
---
The 22 tags are lightweight, so they carry no release date. The source repositories' tags were
annotated (`corekit v0.6.0` carries `taggerdate 2026-11-07`), so that date was lost in the move.

Signed annotated tags do not touch commits and can be recreated at the same commit, but the tags are
already on the remote, so it needs `git push --force --tags`. The date to use is the open question:
today (this is a new release, `v0.7.0`), or the source tag's date (only defensible if the version
numbers had not moved, which they did because the path change is breaking).
