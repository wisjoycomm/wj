# ======================================================================
#  GO CONG CU DONG LENH (Windows PowerShell 5.1 + CMD)
#   - Xoa cau hinh da them (profile, Clink, git delta) khi WJ_CONFIGURE != 0
#   - Phan mem: go dung cac muc da chon (WJ_ITEMS) hoac nhom (WJ_GROUPS)
# ======================================================================
$ProgressPreference = 'SilentlyContinue'
$utf8Bom = New-Object Text.UTF8Encoding $true
$MARK_A = '# >>> wisjoy-cli >>>'
$MARK_B = '# <<< wisjoy-cli <<<'
$DOCS = [Environment]::GetFolderPath('MyDocuments')
$PROFILES = @(
    (Join-Path $DOCS 'WindowsPowerShell\profile.ps1'),   # Windows PowerShell 5.1
    (Join-Path $DOCS 'PowerShell\profile.ps1')           # PowerShell 7 (neu ban cu da tao)
)
$OLD_PROFILES = @(
    (Join-Path $DOCS 'WindowsPowerShell\Microsoft.PowerShell_profile.ps1'),
    (Join-Path $DOCS 'PowerShell\Microsoft.PowerShell_profile.ps1')
)
$CLINK_DIR = Join-Path $env:LOCALAPPDATA 'clink'
$CLINK_FILES = @('wisjoy-starship.lua', 'wisjoy-aliases.lua')

$PKGS = @(
    @{ Key = 'pwsh';            G = 1; Name = 'PowerShell 7 (ban cu)';   Id = 'Microsoft.PowerShell';          Cmd = 'pwsh' },
    @{ Key = 'wt';              G = 1; Name = 'Windows Terminal';        Id = 'Microsoft.WindowsTerminal';     Cmd = 'wt' },
    @{ Key = 'starship';        G = 1; Name = 'Starship (prompt dep)';   Id = 'Starship.Starship';             Cmd = 'starship' },
    @{ Key = 'nerd-font';       G = 1; Name = 'Font JetBrainsMono Nerd'; Id = 'DEVCOM.JetBrainsMonoNerdFont';  Cmd = $null },
    @{ Key = 'clink';           G = 1; Name = 'Clink (CMD xin hon)';     Id = 'chrisant996.Clink';             Cmd = $null },
    @{ Key = 'fzf';             G = 1; Name = 'fzf (tim mo)';            Id = 'junegunn.fzf';                  Cmd = 'fzf' },
    @{ Key = 'zoxide';          G = 1; Name = 'zoxide (cd thong minh)';  Id = 'ajeetdsouza.zoxide';            Cmd = 'zoxide' },
    @{ Key = 'rg';              G = 2; Name = 'ripgrep (rg)';            Id = 'BurntSushi.ripgrep.MSVC';       Cmd = 'rg' },
    @{ Key = 'fd';              G = 2; Name = 'fd';                      Id = 'sharkdp.fd';                    Cmd = 'fd' },
    @{ Key = 'bat';             G = 2; Name = 'bat';                     Id = 'sharkdp.bat';                   Cmd = 'bat' },
    @{ Key = 'eza';             G = 2; Name = 'eza (ls dep)';            Id = 'eza-community.eza';             Cmd = 'eza' },
    @{ Key = 'jq';              G = 2; Name = 'jq';                      Id = 'jqlang.jq';                     Cmd = 'jq' },
    @{ Key = 'lazygit';         G = 2; Name = 'lazygit';                 Id = 'JesseDuffield.lazygit';         Cmd = 'lazygit' },
    @{ Key = 'delta';           G = 2; Name = 'delta (git diff dep)';    Id = 'dandavison.delta';              Cmd = 'delta' },
    @{ Key = 'btop';            G = 2; Name = 'btop';                    Id = 'aristocratos.btop4win';         Cmd = 'btop' },
    @{ Key = 'gh';              G = 2; Name = 'GitHub CLI (gh)';         Id = 'GitHub.cli';                    Cmd = 'gh' },
    @{ Key = 'git';             G = 3; Name = 'Git';                     Id = 'Git.Git';                       Cmd = 'git' },
    @{ Key = 'fnm';             G = 3; Name = 'fnm (Node.js)';           Id = 'Schniz.fnm';                    Cmd = 'fnm' },
    @{ Key = 'uv';              G = 3; Name = 'uv (Python)';             Id = 'astral-sh.uv';                  Cmd = 'uv' },
    @{ Key = 'nvim';            G = 3; Name = 'Neovim';                  Id = 'Neovim.Neovim';                 Cmd = 'nvim' },
    @{ Key = 'antigravity-ide'; G = 3; Name = 'Antigravity IDE';         Id = 'Google.AntigravityIDE';         Cmd = 'antigravity-ide' },
    @{ Key = 'docker';          G = 3; Name = 'Docker Desktop';          Id = 'Docker.DockerDesktop';          Cmd = 'docker' },
    @{ Key = 'claude';          G = 4; Name = 'Claude Code';             Id = 'NATIVE-CLAUDE';                 Cmd = 'claude' },
    @{ Key = 'codex';           G = 4; Name = 'Codex CLI';               Id = 'OpenAI.Codex';                  Cmd = 'codex' },
    @{ Key = 'agy';             G = 4; Name = 'Antigravity CLI (agy)';   Id = 'Google.AntigravityCLI';         Cmd = 'agy' }
)
$GROUPS = [ordered]@{
    '1' = 'Terminal & giao dien'
    '2' = 'Tim kiem & xem file'
    '3' = 'Lap trinh'
    '4' = 'Coding agent'
}

function Say($msg, $color = 'Cyan') { Write-Host "`n>> $msg" -ForegroundColor $color }

function Find-Winget {
    if ($script:WG) { return $script:WG }
    $c = Get-Command winget.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source
    $alias = Join-Path $env:LOCALAPPDATA 'Microsoft\WindowsApps\winget.exe'
    if (-not $c -and (Test-Path $alias)) { $c = $alias }
    if (-not $c) {
        try { Add-AppxPackage -RegisterByFamilyName -MainPackage Microsoft.DesktopAppInstaller_8wekyb3d8bbwe -ErrorAction Stop } catch {}
        Start-Sleep 2
        if (Test-Path $alias) { $c = $alias }
    }
    if (-not $c) {
        $c = Get-ChildItem (Join-Path $env:ProgramFiles 'WindowsApps') -Filter winget.exe -Recurse -ErrorAction SilentlyContinue |
            Where-Object { $_.FullName -like '*DesktopAppInstaller*' } | Sort-Object FullName -Descending | Select-Object -First 1 -ExpandProperty FullName
    }
    $script:WG = $c
    return $c
}
function winget {
    $w = Find-Winget
    if ($w) { & $w @args; return }
    $global:LASTEXITCODE = 1
    if (-not $script:WGWarned) {
        $script:WGWarned = $true
        Say 'Khong tim thay winget. Mo Microsoft Store, tim "App Installer" -> Cai dat/Cap nhat, roi chay lai.' 'Red'
    }
}

function Remove-Block($text) {
    $pat = '(?s)(\r?\n)*' + [regex]::Escape($MARK_A) + '.*?' + [regex]::Escape($MARK_B) + '(\r?\n)?'
    return [regex]::Replace($text, $pat, "`r`n")
}
function Clear-Block($file) {
    if (-not (Test-Path $file)) { return $false }
    $old = [IO.File]::ReadAllText($file)
    if ($old -notmatch [regex]::Escape($MARK_A)) { return $false }
    $rest = (Remove-Block $old).Trim()
    if ($rest) { [IO.File]::WriteAllText($file, $rest + "`r`n", $utf8Bom) } else { Remove-Item $file -Force }
    return $true
}
function Find-Clink {
    $c = Get-Command clink -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source
    if ($c) { return $c }
    foreach ($d in @(${env:ProgramFiles(x86)}, $env:ProgramFiles, $env:LOCALAPPDATA)) {
        if (-not $d) { continue }
        $p = Join-Path $d 'clink\clink.bat'
        if (Test-Path $p) { return $p }
    }
    return $null
}

# ======================================================================
#  GO CAU HINH + GO PHAN MEM DA CHON
# ======================================================================
Write-Host ''
Write-Host '  GO CONG CU DONG LENH (Windows)' -ForegroundColor Cyan

$doConfig = ($env:WJ_CONFIGURE -ne '0')
if ($doConfig) {
    Say 'Xoa cau hinh da them (giu nguyen phan ban tu viet)'
    foreach ($f in ($PROFILES + $OLD_PROFILES)) { if (Clear-Block $f) { Write-Host "   Profile: da xoa khoi wisjoy trong $f" } }
    foreach ($n in $CLINK_FILES) { $p = Join-Path $CLINK_DIR $n; if (Test-Path $p) { Remove-Item $p -Force; Write-Host "   Clink: xoa $n" } }
    if (Get-Command git -ErrorAction SilentlyContinue) {
        if ((git config --global core.pager) -eq 'delta') {
            git config --global --unset core.pager
            git config --global --unset interactive.diffFilter
            git config --global --unset delta.navigate
            Write-Host '   Git: bo delta, tro ve diff mac dinh'
        }
    }
}

$selectedPkgs = @()
$explicitItems = $false
if ($env:WJ_ITEMS) {
    $explicitItems = $true
    if ($env:WJ_ITEMS -ne 'none') {
        $wanted = @($env:WJ_ITEMS -split '[,;\s]+' | Where-Object { $_ } | ForEach-Object { $_.ToLowerInvariant() })
        foreach ($p in $PKGS) {
            if ($wanted -contains $p.Key) { $selectedPkgs += $p }
        }
    }
} elseif ($env:WJ_GROUPS) {
    $sel = @($env:WJ_GROUPS -split '[^1-4]+' | Where-Object { $_ })
    foreach ($p in ($PKGS | Where-Object { $sel -contains "$($_.G)" })) { $selectedPkgs += $p }
} else {
    Write-Host ''
    Write-Host '  Go luon phan mem? Chon so (vd: 1 4 8), Enter = KHONG go gi:'
    $lastG = ''
    for ($i = 0; $i -lt $PKGS.Count; $i++) {
        $p = $PKGS[$i]
        if ("$($p.G)" -ne $lastG) {
            $lastG = "$($p.G)"
            Write-Host ("`n  -- {0} --" -f $GROUPS[$lastG]) -ForegroundColor Yellow
        }
        Write-Host ("   {0,2}. {1}" -f ($i + 1), $p.Name)
    }
    $pick = Read-Host "`n  Chon so (vd: 1 4 8, 1-5), Enter = khong go phan mem"
    if ($pick.Trim()) {
        $explicitItems = $true
        $chosenIdx = @{}
        foreach ($tok in ($pick -split '[,;\s]+' | Where-Object { $_ })) {
            if ($tok -match '^(\d+)-(\d+)$') {
                $a = [int]$Matches[1]; $b = [int]$Matches[2]
                for ($n = $a; $n -le $b; $n++) {
                    if ($n -ge 1 -and $n -le $PKGS.Count) { $chosenIdx[$n - 1] = $true }
                }
            } elseif ($tok -match '^\d+$') {
                $n = [int]$tok
                if ($n -ge 1 -and $n -le $PKGS.Count) { $chosenIdx[$n - 1] = $true }
            }
        }
        for ($i = 0; $i -lt $PKGS.Count; $i++) {
            if ($chosenIdx[$i]) { $selectedPkgs += $PKGS[$i] }
        }
    }
}

if ($selectedPkgs.Count -gt 0) {
    $keep = @('Git.Git', 'Microsoft.WindowsTerminal', 'Microsoft.PowerShell')
    $done = @{}
    foreach ($p in $selectedPkgs) {
        if ($done[$p.Id]) { continue }
        $done[$p.Id] = $true
        if (-not $explicitItems -and ($keep -contains $p.Id)) {
            $a = Read-Host ("   Go ca {0}? Nhieu phan mem khac can no. (y/N)" -f $p.Name)
            if ($a -notmatch '^[yY]') { continue }
        }
        Write-Host ("   Go {0} ..." -f $p.Name)
        if ($p.Id -eq 'NATIVE-CLAUDE') {
            Remove-Item (Join-Path $env:USERPROFILE '.local\bin\claude.exe') -Force -ErrorAction SilentlyContinue
            Remove-Item (Join-Path $env:USERPROFILE '.local\share\claude') -Recurse -Force -ErrorAction SilentlyContinue
            winget uninstall --id Anthropic.ClaudeCode -e --silent 2>$null | Out-Null
        } else {
            winget uninstall --id $p.Id -e --silent 2>$null | Out-Null
        }
    }
    $clinkLeft = Find-Clink
    if (-not $clinkLeft) { Write-Host '   Clink da go -> CMD tro ve binh thuong' }
}
Say 'XONG. Mo cua so terminal moi de thay thay doi.' 'Green'
Write-Host '  Ban sao cau hinh cu nam canh file goc, duoi .bak-wisjoy (profile, settings.json Windows Terminal).'
