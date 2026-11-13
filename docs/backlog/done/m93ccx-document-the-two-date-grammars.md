---
title: Document the two date grammars
priority: p3
section: libs
---
`conv.ParseDate`/`FormatDate` parse absolute ISO dates; `term/datepicker.Parse`/`ParseAny` parse a
picker's grammar (`today`, `+3d`, week starts). They look like duplicates and are not. Say so in both
package docs, so the next reader does not merge them.
