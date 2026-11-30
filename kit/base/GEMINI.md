## Antigravity only
- Search and read with your built-in file and search tools (`read_file`/`view_file`, `grep_search`, `find_by_name` when available), not shell dumps (`cat`, `type`, `Get-Content`). Pass line ranges (`StartLine`/`EndLine`, at most 500 lines) for long files.
- Use `run_command` only for what has no built-in tool: `git`, `gh`, `jq`, builds, test runners, and shell search when no built-in search tool is exposed (prefer `git grep` or `rg` with small output).
- Edit with `edit_file` / `replace_file_content` using the smallest unique target snippet (usually 2-5 lines). Don't stretch it to include the enclosing function header.
- Subagents: don't invoke one for what one search or read answers. Use `research` for multi-step read-only codebase sweeps, `flash` / `flash_lite` for trivial lookups, and `inherit` for code edits unless the task names another model.
- For complex or parallel tasks in Antigravity, use native workflows (`/plan`, `/grill-me`, `/swarm`, or `invoke_subagent` with `Workspace: "share"`).
