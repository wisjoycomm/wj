## .NET
- Never read or search `bin/`, `obj/`, `.vs/`, `TestResults/` or `packages.lock.json`.
- Build and test quietly, once: `dotnet build --nologo -v q` and `dotnet test --nologo -v q`. Never `dotnet watch`.
- Before calling a change done, build the solution and run its tests. Fix new warnings your change adds.
- Add a package with `dotnet add package`, never by hand-editing versions in a `.csproj`. Say why in your report.
- Never read or print `appsettings.*.json` secrets, user secrets or connection strings. Add new setting names with empty values.
