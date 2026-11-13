---
title: Record ADR 0008 for the consolidation
priority: p2
section: libs
---
The path rename (`go.ralva.dev/<kit>` -> `go.ralva.dev/lib/<module>`) is hard to reverse and is
carried by 22 modules and 12 consumers. That is a decision record, not only a design.

Write `docs/adr/0008-one-library-repository.md`: one repository many modules, the capability/vendor
leaf rule, the no-`kit` rule, the stdlib-only vocabulary, and what stays out (`identity`, `notifier`,
`contracts`). Link it from the design.
