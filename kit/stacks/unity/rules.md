## Unity
- Every asset has a `.meta` file: move, rename or delete the two together, never edit or regenerate a GUID.
- Scenes, prefabs and uGUI change only through the Unity MCP server. If none is connected, say so and list the Editor steps.
- No Unity tools in your tool list (Codex has none): call KitWright's from the shell with `powershell -NoProfile -ExecutionPolicy Bypass -File .tools/unity-editor-kitwright/call-kitwright-tool.ps1 -Tool request_recompile -ArgsJson '{"wait":true}'`; also `get_console_logs`, `enter_play_mode`, `exit_play_mode`, `capture_game_view -OutImage <png>`, `execute_code -CodeFile <cs>`.
- The usual check of a change: leave Play Mode, recompile, read the console, play the changed thing once, leave Play Mode off. Compiling alone is not a check. If the user seems to be playing in the editor, ask first. One task at a time uses the editor.
- Before adding a reference between folders, check which `.asmdef` owns each one. Editor-only code goes in `Editor/` or `#if UNITY_EDITOR`.
- No allocations or repeated `GetComponent`/`Find` in `Update` or other per-frame code.
- Batch-mode tests can't open a project already open in the Editor: report it and ask to close the Editor; don't retry.
- Never silence a compiler warning or a test (`#pragma warning disable`, `[Ignore]`) to get a green build; fix the cause.
