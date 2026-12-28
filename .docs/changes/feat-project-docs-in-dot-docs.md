# One docs folder, and setup updates wj's own files

What changed: project docs live in `.docs/` (before: `docs/`). Running setup again moves them there and replaces wj's skills, worker and tools with the new version; a different copy is kept in `.tmp/wj-old-kit/`.
Why: two docs folders were confusing, and an already set up project never got newer skill text.
How to change it back: move the folders back to `docs/` and copy your files from `.tmp/wj-old-kit/`.
