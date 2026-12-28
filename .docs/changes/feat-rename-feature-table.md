# The feature table is no longer a second PLAN.md

What changed: setup renames the table Product Craft writes (`docs/PLAN.md`, or `.docs/PLAN.md` if setup moved it before) to `.docs/feature-status.md`. A `docs/PLAN.md` you wrote yourself still moves to `.docs/PLAN.md`.
Why: `PLAN.md` in the project root holds the tasks being done. Two files with one name and different jobs were easy to mix up.
How to change it back: rename `.docs/feature-status.md` to `.docs/PLAN.md` and remove its first line, or the next setup renames it again.
