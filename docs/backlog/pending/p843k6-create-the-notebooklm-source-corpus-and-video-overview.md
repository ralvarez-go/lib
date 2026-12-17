---
title: Create the NotebookLM source corpus and video overview
priority: p3
section: libs
topics:
    - docs
    - video
    - notebooklm
---
Build a grounded source corpus for Gemini Notebook (NotebookLM) with `notebook-source-writer`, then generate the video overview.

Planned corpus under `docs/learning/lib/`:
- `00-overview.md`: the house Go library stack and the ideas worth a video.
- `01-module-layout.md`: one module per library under `go.ralva.dev/lib/<module>` and how consumers import it.
- `PROMPTS.md`: upload order, video/audio prompts, study questions and verification checks.

Video ideas:
- "The house Go library stack: modules, boundaries and consumers"

Acceptance: `scripts/check_corpus.py docs/learning/lib --repo .` passes, `PROMPTS.md` has video and audio prompts, and the generated video overview is reviewed for citations, grounded numbers and code references.