<#
.SYNOPSIS
Call one KitWright MCP tool on the open Unity Editor over HTTP (for agents without KitWright tools, such as Codex).
.DESCRIPTION
Reads the editor's address from mcpServers.kitwright.url in .mcp.json at the repo root.
-CodeFile: execute_code only, the C# file to run. -OutImage: save the first image the tool returns to this PNG path.
.EXAMPLE
powershell -NoProfile -ExecutionPolicy Bypass -File .tools/unity-editor-kitwright/call-kitwright-tool.ps1 -Tool request_recompile -ArgsJson '{"wait":true}'
powershell -NoProfile -ExecutionPolicy Bypass -File .tools/unity-editor-kitwright/call-kitwright-tool.ps1 -Tool execute_code -CodeFile .tmp/x/run.cs
powershell -NoProfile -ExecutionPolicy Bypass -File .tools/unity-editor-kitwright/call-kitwright-tool.ps1 -Tool capture_game_view -OutImage .tmp/x/game.png
Prints the tool's text result; exit 1 on an MCP error.
#>
param(
    [Parameter(Mandatory)][string]$Tool,
    [string]$ArgsJson = '{}',
    [string]$CodeFile,
    [int]$TimeoutSec = 600,
    [string]$OutImage
)
$ErrorActionPreference = 'Stop'
$root = Split-Path (Split-Path $PSScriptRoot)
$config = Join-Path $root '.mcp.json'
$url = if (Test-Path $config) { (Get-Content $config -Raw | ConvertFrom-Json).mcpServers.kitwright.url }
if (-not $url) { Write-Output "No mcpServers.kitwright.url in $config. Connect KitWright in the Unity editor first."; exit 1 }
$headers = @{ Accept = 'application/json, text/event-stream' }

function Send($body) {
    $json = $body | ConvertTo-Json -Depth 20 -Compress
    Invoke-WebRequest -UseBasicParsing -Uri $url -Method Post -Headers $headers -TimeoutSec $TimeoutSec `
        -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($json))
}

$init = Send @{ jsonrpc = '2.0'; id = 0; method = 'initialize'; params = @{ protocolVersion = '2025-03-26'; capabilities = @{}; clientInfo = @{ name = 'claude-code'; version = '1' } } }
$headers['Mcp-Session-Id'] = [string]$init.Headers['Mcp-Session-Id']
$null = Send @{ jsonrpc = '2.0'; method = 'notifications/initialized' }

$arguments = $ArgsJson | ConvertFrom-Json
if ($CodeFile) { $arguments | Add-Member -NotePropertyName code -NotePropertyValue ([IO.File]::ReadAllText((Resolve-Path $CodeFile).Path)) -Force }
$r = Send @{ jsonrpc = '2.0'; id = 1; method = 'tools/call'; params = @{ name = $Tool; arguments = $arguments } }

$text = $r.Content
if ($text -is [byte[]]) { $text = [Text.Encoding]::UTF8.GetString($text) }
$line = ($text -split "`n" | Where-Object { $_ -like 'data:*' } | Select-Object -Last 1)
$msg = if ($line) { $line.Substring(5) | ConvertFrom-Json } else { $text | ConvertFrom-Json }
if ($msg.error) { Write-Output $msg.error.message; exit 1 }
$msg.result.content | Where-Object { $_.type -eq 'text' } | ForEach-Object { $_.text }
$img = $msg.result.content | Where-Object { $_.type -eq 'image' } | Select-Object -First 1
if ($OutImage -and $img) { [IO.File]::WriteAllBytes([IO.Path]::GetFullPath($OutImage), [Convert]::FromBase64String($img.data)); Write-Output "image -> $OutImage" }
if ($msg.result.isError) { exit 1 }
