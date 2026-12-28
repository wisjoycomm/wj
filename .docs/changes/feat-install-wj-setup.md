# The installer and `wj update` also install `wj-setup`

What changed: `install.ps1`, `install.sh` and `wj update` now put `wj-setup` beside `wj`, with the same SHA-256 check. Where a release has no `wj-setup` build (macOS, ARM64), they say so and install only `wj`.
Why: on a new machine `wj` worked but `wj-setup` was not found, because it had to be downloaded by hand from the release page.
How to change it back: delete the `wj-setup` file beside `wj`; the next `wj update` adds it again. To stop that, remove the second `updateProgram` call in `updateSelf` (`releases.go`) and the `wj-setup` part of both install scripts.
