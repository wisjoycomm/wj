# wj no longer sets up projects; the new app does

What changed: `wj init`, `doctor`, `plan`, `verify`, `digest`, `map` and `guard` are removed, together with the Orca kit. Setting up a project is now done in the wj app (`wj-app`). A project set up by 0.2.20 or older has a hook that calls `wj guard`: run `wj init -update` there with 0.2.26 before you update wj, or the hook stops blocking without a message.
Why: the setup flow moves to a desktop app, and the checks (`cargo xtask ci`, secrets scan, change notes) replace the old doctor.
How to change it back: install an earlier wj release (0.2.26 or older).
