# ======================================================================
#  CAI CONG CU DONG LENH CHO WINDOWS (Windows PowerShell 5.1, CMD, Windows Terminal, terminal trong IDE)
#   - Chon rieng tung cong cu (hoac theo nhom qua WJ_GROUPS), bo qua phan mem da co
#   - Dung Windows PowerShell 5.1 co san (khong cai PowerShell 7), toi uu san cho PS 5.1
#   - Ghi cau hinh vao 1 khoi co danh dau trong profile, khong dung phan ban tu viet
# ======================================================================
$ProgressPreference = 'SilentlyContinue'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$utf8 = New-Object Text.UTF8Encoding $false
$utf8Bom = New-Object Text.UTF8Encoding $true
$MARK_A = '# >>> wisjoy-cli >>>'
$MARK_B = '# <<< wisjoy-cli <<<'
$DOCS = [Environment]::GetFolderPath('MyDocuments')
# profile.ps1 = nap cho MOI cua so PowerShell: terminal thuong, Windows Terminal, terminal trong IDE (VS Code, Antigravity)
$PS5_PROFILE = Join-Path $DOCS 'WindowsPowerShell\profile.ps1'
$PS7_PROFILE = Join-Path $DOCS 'PowerShell\profile.ps1'
# Ban cu ghi vao file chi nap cho cua so console -> terminal trong IDE khong nap
$OLD_PROFILES = @(
    (Join-Path $DOCS 'WindowsPowerShell\Microsoft.PowerShell_profile.ps1'),
    (Join-Path $DOCS 'PowerShell\Microsoft.PowerShell_profile.ps1')
)
$CLINK_DIR = Join-Path $env:LOCALAPPDATA 'clink'
$CLINK_FILES = @('wisjoy-starship.lua', 'wisjoy-aliases.lua')

# Danh sach phan mem: Key (trung voi wj), Nhom, Ten hien thi, ma winget, lenh de kiem tra da co chua
$PKGS = @(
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
    @{ Key = 'docker';          G = 3; Name = 'Docker Desktop';          Id = 'Docker.DockerDesktop';          Cmd = 'docker'; Ask = $true },
    @{ Key = 'claude';          G = 4; Name = 'Claude Code';             Id = 'NATIVE-CLAUDE';                 Cmd = 'claude' },
    @{ Key = 'codex';           G = 4; Name = 'Codex CLI';               Id = 'OpenAI.Codex';                  Cmd = 'codex' },
    @{ Key = 'agy';             G = 4; Name = 'Antigravity CLI (agy)';   Id = 'Google.AntigravityCLI';         Cmd = 'agy' }
)
$GROUPS = [ordered]@{
    '1' = 'Terminal & giao dien (PowerShell 5 + CMD)'
    '2' = 'Tim kiem & xem file'
    '3' = 'Lap trinh'
    '4' = 'Coding agent'
}

function Say($msg, $color = 'Cyan') { Write-Host "`n>> $msg" -ForegroundColor $color }
function Refresh-Path { $env:Path = [Environment]::GetEnvironmentVariable('Path', 'Machine') + ';' + [Environment]::GetEnvironmentVariable('Path', 'User') + ';' + (Join-Path $env:USERPROFILE '.local\bin') }
function Has($c) { [bool](Get-Command $c -CommandType Application -ErrorAction SilentlyContinue) }

# winget: tim ca khi PATH thieu (Windows ban Trung / may moi chua dang ky App Installer)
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
        Say 'Khong tim thay winget. Mo Microsoft Store, tim "App Installer" -> Cai dat/Cap nhat, roi chay lai file nay.' 'Red'
    }
}

# Ghi / xoa khoi cau hinh co danh dau (chay lai bao nhieu lan cung chi co 1 khoi)
# Dung UTF-8 co BOM cho file .ps1 de Windows PowerShell 5.1 luon doc dung UTF-8.
function Remove-Block($text) {
    $pat = '(?s)(\r?\n)*' + [regex]::Escape($MARK_A) + '.*?' + [regex]::Escape($MARK_B) + '(\r?\n)?'
    return [regex]::Replace($text, $pat, "`r`n")
}
function Set-Block($file, $content) {
    New-Item -ItemType Directory -Force -Path (Split-Path $file) | Out-Null
    $old = ''
    if (Test-Path $file) { $old = [IO.File]::ReadAllText($file); Copy-Item $file "$file.bak-wisjoy" -Force }
    $rest = (Remove-Block $old).Trim()
    $new = $MARK_A + "`r`n" + $content.Trim() + "`r`n" + $MARK_B + "`r`n"
    if ($rest) { $new = $rest + "`r`n`r`n" + $new }
    [IO.File]::WriteAllText($file, $new, $utf8Bom)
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
function Has-NerdFont {
    foreach ($d in @((Join-Path $env:LOCALAPPDATA 'Microsoft\Windows\Fonts'), (Join-Path $env:WINDIR 'Fonts'))) {
        if (-not $d -or -not (Test-Path $d)) { continue }
        if (Get-ChildItem -LiteralPath $d -ErrorAction SilentlyContinue | Where-Object { $_.Name -like '*JetBrains*Nerd*' } | Select-Object -First 1) { return $true }
    }
    return $false
}
function Is-PkgInstalled($p) {
    if ($p.Cmd -and (Has $p.Cmd)) { return $true }
    switch ($p.Key) {
        'clink'           { return [bool](Find-Clink) }
        'nerd-font'       { return (Has-NerdFont) }
        'claude'          { return (Test-Path (Join-Path $env:USERPROFILE '.local\bin\claude.exe')) }
        'codex'           { return (Test-Path (Join-Path $env:LOCALAPPDATA 'Programs\OpenAI\Codex\bin\codex.exe')) }
        'agy'             { return ((Test-Path (Join-Path $env:LOCALAPPDATA 'agy\bin\agy.exe')) -or (Test-Path (Join-Path $env:USERPROFILE '.agy\bin\agy.exe'))) }
        'antigravity-ide' { return (Test-Path (Join-Path $env:LOCALAPPDATA 'Programs\Antigravity IDE\Antigravity IDE.exe')) }
    }
    return $false
}

$PROFILE_TEXT = @'
# Tao boi wj tools install cli. Chay lai se ghi de khoi nay.
# Muon them cau hinh rieng thi viet BEN NGOAI khoi (truoc dong >>> hoac sau dong <<<).
function _has($c) { [bool](Get-Command $c -CommandType Application -ErrorAction SilentlyContinue) }
$_wjLocalBin = Join-Path $env:USERPROFILE '.local\bin'
if (($env:Path -split ';') -notcontains $_wjLocalBin) { $env:Path = "$_wjLocalBin;$env:Path" }

# UTF-8 cho Windows PowerShell 5.1 (hien dung icon Nerd Font, Starship, eza va tieng Viet)
if ($PSVersionTable.PSVersion.Major -lt 6) {
    $_wjUtf8 = New-Object System.Text.UTF8Encoding $false
    $OutputEncoding = $_wjUtf8
    try {
        if (-not [Console]::IsOutputRedirected) { [Console]::OutputEncoding = $_wjUtf8 }
        if (-not [Console]::IsInputRedirected)  { [Console]::InputEncoding  = $_wjUtf8 }
    } catch {}
}

# Goi y lenh theo lich su (mui ten phai de nhan), Tab hien menu, mui ten len/xuong tim theo chu da go
$_wjInteractive = ($Host.Name -eq 'ConsoleHost') -and (-not [Console]::IsOutputRedirected) -and (-not [Console]::IsInputRedirected)
if ($_wjInteractive -and (Get-Module -ListAvailable PSReadLine)) {
    Import-Module PSReadLine -ErrorAction SilentlyContinue
    $_wjPsrl = Get-Module PSReadLine | Select-Object -First 1
    if ($_wjPsrl -and $_wjPsrl.Version -ge [version]'2.2.0') {
        try { Set-PSReadLineOption -PredictionSource History -PredictionViewStyle InlineView -ErrorAction Stop } catch {}
    }
    try {
        Set-PSReadLineKeyHandler -Key Tab -Function MenuComplete
        Set-PSReadLineKeyHandler -Key UpArrow -Function HistorySearchBackward
        Set-PSReadLineKeyHandler -Key DownArrow -Function HistorySearchForward
    } catch {}
}

if (_has fnm)      { fnm env --use-on-cd --shell powershell | Out-String | Invoke-Expression }
# Starship phai nap TRUOC zoxide (starship ghi de prompt, zoxide boc lai prompt)
if (_has starship) { Invoke-Expression (& starship init powershell | Out-String) }
if (_has zoxide)   { Invoke-Expression (& { (zoxide init powershell | Out-String) }) }
if ($_wjInteractive -and (_has fzf) -and (Get-Module -ListAvailable PSFzf)) {
    try {
        Import-Module PSFzf -ErrorAction Stop
        Set-PsFzfOption -PSReadlineChordProvider 'Ctrl+t' -PSReadlineChordReverseHistory 'Ctrl+r'
    } catch {}
}

# ---- Xem file ----
if (_has eza) {
    Remove-Item Alias:ls -Force -ErrorAction SilentlyContinue
    function ls { eza --icons --group-directories-first @args }
    function ll { eza -la --icons --git --group-directories-first @args }
    function lt { eza --tree --level=2 --icons --git-ignore @args }
} else {
    function ll { Get-ChildItem -Force @args }
}
function .. { Set-Location .. }
function ... { Set-Location ..\.. }
function mkcd($p) { New-Item -ItemType Directory -Force -Path $p | Out-Null; Set-Location $p }
function touch($p) { if (Test-Path $p) { (Get-Item $p).LastWriteTime = Get-Date } else { New-Item -ItemType File -Path $p | Out-Null } }
function which($c) { Get-Command $c -ErrorAction SilentlyContinue | Select-Object -ExpandProperty Source }
function reload { . $PROFILE.CurrentUserAllHosts }

# ---- Git ----
function g { git @args }
function gs { git status -sb @args }
function gd { git diff @args }
function glog { git log --oneline --graph --decorate -20 @args }
function lg { lazygit @args }

# ---- Coding agent ----
function cl { claude @args }
function clr { claude --resume @args }
function cx { codex @args }

function tips {
    $t = @(
        '',
        '  XEM FILE       ls / ll / lt      danh sach, chi tiet + git, dang cay',
        '                 bat file          xem file co to mau',
        '  DI CHUYEN      z ten             nhay toi thu muc hay vao (vd: z proj)',
        '                 zi                chon thu muc bang danh sach',
        '                 .. / ... / mkcd   len 1 cap / 2 cap / tao va vao thu muc',
        '  TIM KIEM       rg chu            tim chu trong toan bo code',
        '                 fd ten            tim file theo ten',
        '                 Ctrl+R / Ctrl+T   tim lenh cu / tim file (fzf)',
        '                 mui ten phai      nhan goi y lenh mo mo',
        '  GIT            g / gs / gd       git / status gon / diff',
        '                 glog / lg         lich su dang cay / lazygit',
        '  AGENT          cl / clr          claude / mo lai phien cu',
        '                 cx / agy          codex / antigravity',
        '  KHAC           btop / jq / which / touch / reload',
        ''
    )
    $t | ForEach-Object { Write-Host $_ }
}
'@

$CLINK_STARSHIP = @'
-- Tao boi wj tools install cli: prompt Starship cho CMD
if os.getenv("WISJOY_NO_STARSHIP") == nil then
  local f = io.popen("starship init cmd")
  if f then
    local s = f:read("*a")
    f:close()
    if s and #s > 0 then load(s)() end
  end
end
'@

function Get-ClinkAliasesLua([bool]$useEza) {
    $lines = @(
        '-- Tao boi wj tools install cli: lenh tat cho CMD, giong PowerShell',
        'local a = {'
    )
    if ($useEza) {
        $lines += '  ls   = "eza --icons --group-directories-first $*",'
        $lines += '  ll   = "eza -la --icons --git --group-directories-first $*",'
        $lines += '  lt   = "eza --tree --level=2 --icons --git-ignore $*",'
    }
    $lines += @(
        '  [".."]  = "cd ..",',
        '  ["..."] = "cd ..\\..",',
        '  g    = "git $*",',
        '  gs   = "git status -sb $*",',
        '  gd   = "git diff $*",',
        '  glog = "git log --oneline --graph --decorate -20 $*",',
        '  lg   = "lazygit $*",',
        '  cl   = "claude $*",',
        '  clr  = "claude --resume $*",',
        '  cx   = "codex $*",',
        '  which = "where $*",',
        '}',
        'if os.setalias then',
        '  for k, v in pairs(a) do os.setalias(k, v) end',
        'end'
    )
    return ($lines -join "`r`n") + "`r`n"
}

# ======================================================================
#  CHON CONG CU (rieng tung muc qua WJ_ITEMS, hoac theo nhom qua WJ_GROUPS)
# ======================================================================
$doConfig = ($env:WJ_CONFIGURE -ne '0')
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
    if ($sel.Count -eq 0) { $sel = @('1', '2', '3', '4') }
    Write-Host ("  -> Cai nhom: {0}" -f ($sel -join ', ')) -ForegroundColor Green
    foreach ($g in $sel) {
        $selectedPkgs += @($PKGS | Where-Object { "$($_.G)" -eq $g })
    }
} else {
    Write-Host ''
    Write-Host '  CAI CONG CU DONG LENH (Windows PowerShell 5.1 + CMD)' -ForegroundColor Cyan
    $lastG = ''
    for ($i = 0; $i -lt $PKGS.Count; $i++) {
        $p = $PKGS[$i]
        if ("$($p.G)" -ne $lastG) {
            $lastG = "$($p.G)"
            Write-Host ("`n  -- {0} --" -f $GROUPS[$lastG]) -ForegroundColor Yellow
        }
        $st = if (Is-PkgInstalled $p) { '[da co]' } else { '[chua cai]' }
        Write-Host ("   {0,2}. {1,-26} {2}" -f ($i + 1), $p.Name, $st)
    }
    $pick = Read-Host "`n  Chon so (vd: 1 2 7, 1-6), all = tat ca, Enter = chi cau hinh shell, 0 = huy"
    if ($pick -match '^\s*0\s*$') { Write-Host '  Da huy, khong cai gi.'; exit 0 }
    if ($pick.Trim() -match '^(all|a|\*)$') {
        $selectedPkgs = @($PKGS)
    } elseif ($pick.Trim()) {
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

$results = New-Object System.Collections.ArrayList
function Note($name, $status) { [void]$results.Add([pscustomobject]@{ 'Phan mem' = $name; 'Ket qua' = $status }) }

function Install-Pkg($p, [bool]$skipAsk) {
    if (Is-PkgInstalled $p) { Note $p.Name 'da co'; return }
    if ($p.Ask -and -not $skipAsk) {
        $a = Read-Host ("   Cai {0}? Nang (~1GB) va can WSL2. (y/N)" -f $p.Name)
        if ($a -notmatch '^[yY]') { Note $p.Name 'bo qua'; return }
    }
    Write-Host ("   Cai {0} ..." -f $p.Name) -NoNewline
    if ($p.Id -eq 'NATIVE-CLAUDE') {
        # Ban cai chinh thuc cua Anthropic, tu cap nhat
        $code = 0
        try {
            powershell.exe -NoProfile -ExecutionPolicy Bypass -Command "[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12; irm https://claude.ai/install.ps1 | iex" | Out-Null
            $code = $LASTEXITCODE
        } catch { $code = 1 }
    } else {
        winget install --id $p.Id -e --source winget --silent --accept-package-agreements --accept-source-agreements | Out-Null
        $code = $LASTEXITCODE
    }
    Refresh-Path
    if ((Is-PkgInstalled $p) -or $code -eq 0 -or $code -eq -1978335189) {
        Write-Host ' OK' -ForegroundColor Green; Note $p.Name 'OK'
    } else {
        Write-Host (" LOI ({0})" -f $code) -ForegroundColor Red; Note $p.Name ("loi {0}" -f $code)
    }
}

# ======================================================================
#  CAI PHAN MEM
# ======================================================================
if ($selectedPkgs.Count -gt 0) {
    $done = @{}
    # Claude Code tren Windows can Git Bash -> tu cai Git truoc neu chon claude ma chua co git
    $hasClaude = @($selectedPkgs | Where-Object { $_.Key -eq 'claude' }).Count -gt 0
    $hasGitSel = @($selectedPkgs | Where-Object { $_.Key -eq 'git' }).Count -gt 0
    if ($hasClaude -and -not $hasGitSel -and -not (Has git)) {
        $gitPkg = $PKGS | Where-Object { $_.Key -eq 'git' } | Select-Object -First 1
        if ($gitPkg) {
            Say 'Git (can cho Claude Code)'
            $done[$gitPkg.Id] = $true
            Install-Pkg $gitPkg $true
        }
    }
    $lastGroup = ''
    foreach ($p in $selectedPkgs) {
        if ($done[$p.Id]) { continue }
        $done[$p.Id] = $true
        if ("$($p.G)" -ne $lastGroup) {
            $lastGroup = "$($p.G)"
            Say ("Nhom {0}: {1}" -f $lastGroup, $GROUPS[$lastGroup])
        }
        Install-Pkg $p $explicitItems
    }
    Refresh-Path
}

# ======================================================================
#  CAU HINH (Windows PowerShell 5.1 + CMD/Clink + Windows Terminal + Git + Node)
# ======================================================================
if ($doConfig) {
    Say 'Cau hinh (Windows PowerShell 5.1 + CMD)'

    # 1. Cho phep Windows PowerShell 5.1 chay file profile (mac dinh Windows chan)
    try { Set-ExecutionPolicy -Scope CurrentUser -ExecutionPolicy RemoteSigned -Force -ErrorAction Stop; Write-Host '   ExecutionPolicy: RemoteSigned (chi tai khoan nay)' }
    catch { Write-Host '   Khong doi duoc ExecutionPolicy (may cong ty khoa?) -> profile co the khong tu chay.' -ForegroundColor Yellow }

    # 2. Profile Windows PowerShell 5.1 (ghi UTF-8 BOM de PS 5.1 doc dung)
    foreach ($f in $OLD_PROFILES) { [void](Clear-Block $f) }   # chuyen tu cho cu, giu phan ban tu viet
    Set-Block $PS5_PROFILE $PROFILE_TEXT
    Write-Host "   Profile PS 5.1: $PS5_PROFILE"
    if ((Has pwsh) -and (Test-Path $PS7_PROFILE)) {
        Set-Block $PS7_PROFILE $PROFILE_TEXT
        Write-Host "   Profile PS 7 (da co san): $PS7_PROFILE"
    }

    # 2b. Starship: cho quet thu muc lau hon (thu muc nguoi dung nhieu file -> canh bao scan_timeout)
    $ssCfg = Join-Path $env:USERPROFILE '.config\starship.toml'
    if ((Has starship) -and -not (Test-Path $ssCfg)) {
        New-Item -ItemType Directory -Force -Path (Split-Path $ssCfg) | Out-Null
        [IO.File]::WriteAllText($ssCfg, "# Tao boi wj tools install cli`r`nscan_timeout = 200`r`ncommand_timeout = 1000`r`n", $utf8)
        Write-Host '   Starship: ~/.config/starship.toml (het canh bao scan_timeout)'
    }

    # 3. PSReadLine >= 2.2 (goi y lenh mo theo lich su cho PS 5.1) + PSFzf (Ctrl+R / Ctrl+T)
    $psrlTop = Get-Module -ListAvailable PSReadLine -ErrorAction SilentlyContinue | Sort-Object Version -Descending | Select-Object -First 1
    $needPsrl = (-not $psrlTop) -or ($psrlTop.Version -lt [version]'2.2.0')
    $needFzf = (Has fzf) -and (-not (Get-Module -ListAvailable PSFzf -ErrorAction SilentlyContinue))
    if ($needPsrl -or $needFzf) {
        # PowerShellGet 1.0.0.1 co san trong Windows PowerShell 5.1 khong co -AllowClobber / -SkipPublisherCheck
        # -> can nang cap NuGet + PowerShellGet truoc, roi moi mo tien trinh PS 5.1 moi de cai PSReadLine / PSFzf.
        $pgTop = Get-Module -ListAvailable PowerShellGet -ErrorAction SilentlyContinue | Sort-Object Version -Descending | Select-Object -First 1
        $needPg = (-not $pgTop) -or ($pgTop.Version -lt [version]'2.0.0')
        $prepCmd = @'
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
if (-not (Get-PackageProvider -ListAvailable NuGet -ErrorAction SilentlyContinue | Where-Object { $_.Version -ge [version]'2.8.5.201' })) {
    Install-PackageProvider -Name NuGet -MinimumVersion 2.8.5.201 -Scope CurrentUser -Force | Out-Null
}
if ((Get-PSRepository -Name PSGallery -ErrorAction SilentlyContinue).InstallationPolicy -ne 'Trusted') {
    Set-PSRepository -Name PSGallery -InstallationPolicy Trusted -ErrorAction SilentlyContinue
}
'@
        function Invoke-PS5($code) {
            $enc = [Convert]::ToBase64String([Text.Encoding]::Unicode.GetBytes($code))
            powershell.exe -NoProfile -ExecutionPolicy Bypass -EncodedCommand $enc 2>&1
        }
        if ($needPg) {
            $pgErr = Invoke-PS5 ($prepCmd + "`nInstall-Module -Name PowerShellGet -Scope CurrentUser -Force | Out-Null")
            if ($LASTEXITCODE -ne 0) {
                Write-Host ("   PowerShellGet: chua cap nhat duoc ({0})" -f (($pgErr | Out-String).Trim() -split "`r?`n" | Select-Object -First 1)) -ForegroundColor Yellow
            }
        } else {
            Invoke-PS5 $prepCmd | Out-Null
        }

        $installHelper = @'
$ErrorActionPreference = 'Stop'
[Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
$pg = Get-Module -ListAvailable PowerShellGet -ErrorAction SilentlyContinue | Sort-Object Version -Descending | Select-Object -First 1
if ($pg) { Import-Module $pg.Path -Force -ErrorAction SilentlyContinue }
$p = @{ Name = $TARGET_MOD; Scope = 'CurrentUser'; Force = $true }
$cmdParams = (Get-Command Install-Module).Parameters
if ($cmdParams.ContainsKey('AllowClobber')) { $p['AllowClobber'] = $true }
if ($TARGET_SKIP -and $cmdParams.ContainsKey('SkipPublisherCheck')) { $p['SkipPublisherCheck'] = $true }
Install-Module @p | Out-Null
'@
        if ($needPsrl) {
            $cmd = '$TARGET_MOD = ''PSReadLine''; $TARGET_SKIP = $true' + "`n" + $installHelper
            $errOut = Invoke-PS5 $cmd
            $psrlNow = Get-Module -ListAvailable PSReadLine -ErrorAction SilentlyContinue | Sort-Object Version -Descending | Select-Object -First 1
            if ($psrlNow -and $psrlNow.Version -ge [version]'2.2.0') {
                Write-Host ("   PSReadLine {0}: OK (goi y lenh mo cho PowerShell 5.1)" -f $psrlNow.Version)
            } else {
                $reason = (($errOut | Out-String).Trim() -split "`r?`n" | Select-Object -First 1)
                Write-Host ("   PSReadLine: chua cap nhat duoc ({0})" -f $(if ($reason) { $reason } else { 'bo qua' })) -ForegroundColor Yellow
            }
        }
        if ($needFzf) {
            $cmd = '$TARGET_MOD = ''PSFzf''; $TARGET_SKIP = $false' + "`n" + $installHelper
            $errOut = Invoke-PS5 $cmd
            if (Get-Module -ListAvailable PSFzf -ErrorAction SilentlyContinue) {
                Write-Host '   PSFzf: OK (Ctrl+R, Ctrl+T trong PowerShell 5.1)'
            } else {
                $reason = (($errOut | Out-String).Trim() -split "`r?`n" | Select-Object -First 1)
                Write-Host ("   PSFzf: khong cai duoc ({0})" -f $(if ($reason) { $reason } else { 'bo qua' })) -ForegroundColor Yellow
            }
        }
    } else {
        if ($psrlTop) { Write-Host ("   PSReadLine {0}: da san sang" -f $psrlTop.Version) }
        if ((Has fzf) -and (Get-Module -ListAvailable PSFzf -ErrorAction SilentlyContinue)) { Write-Host '   PSFzf: da san sang (Ctrl+R, Ctrl+T)' }
    }

    # 4. CMD: Clink tu chay + Starship + goi y lenh mo (autosuggest) + to mau + alias giong PowerShell
    $clink = Find-Clink
    if ($clink) {
        New-Item -ItemType Directory -Force -Path $CLINK_DIR | Out-Null
        [IO.File]::WriteAllText((Join-Path $CLINK_DIR 'wisjoy-starship.lua'), $CLINK_STARSHIP, $utf8)
        [IO.File]::WriteAllText((Join-Path $CLINK_DIR 'wisjoy-aliases.lua'), (Get-ClinkAliasesLua (Has eza)), $utf8)
        & $clink autorun install 2>&1 | Out-Null
        & $clink set autosuggest.enable true 2>&1 | Out-Null
        & $clink set autosuggest.strategy match_prev_cmd history completion 2>&1 | Out-Null
        & $clink set clink.colorize_input true 2>&1 | Out-Null
        Write-Host '   CMD: Clink + Starship + goi y lenh mo + alias (mo cua so CMD moi de thay)'
    }

    # 5. Windows Terminal: font Nerd Font + mo shell mac dinh (Windows PowerShell 5.1 hoac CMD theo WJ_SHELL)
    $targetShell = if ($env:WJ_SHELL -eq 'cmd') { 'cmd' } else { 'powershell' }
    $targetGuid = if ($targetShell -eq 'cmd') { '{0caa0dad-35be-5f56-a8ff-afceeeaa6101}' } else { '{61c54bbd-c2c6-5271-96e7-009a87ff44bf}' }
    $targetLabel = if ($targetShell -eq 'cmd') { 'CMD (Command Prompt)' } else { 'Windows PowerShell 5.1' }
    $wtFiles = @(
        (Join-Path $env:LOCALAPPDATA 'Packages\Microsoft.WindowsTerminal_8wekyb3d8bbwe\LocalState\settings.json'),
        (Join-Path $env:LOCALAPPDATA 'Packages\Microsoft.WindowsTerminalPreview_8wekyb3d8bbwe\LocalState\settings.json'),
        (Join-Path $env:LOCALAPPDATA 'Microsoft\Windows Terminal\settings.json')
    )
    $wtDone = $false
    foreach ($p in $wtFiles) {
        if (-not (Test-Path $p)) { continue }
        $raw = [IO.File]::ReadAllText($p)
        $clean = ($raw -split "`r?`n" | Where-Object { $_ -notmatch '^\s*//' }) -join "`n"
        try { $j = $clean | ConvertFrom-Json -ErrorAction Stop } catch { Write-Host "   Windows Terminal: khong doc duoc file cai dat -> tu chon font trong Settings" -ForegroundColor Yellow; continue }
        if ($j.profiles -isnot [pscustomobject]) { continue }
        Copy-Item $p "$p.bak-wisjoy" -Force
        if (-not $j.profiles.PSObject.Properties['defaults']) { $j.profiles | Add-Member -NotePropertyName defaults -NotePropertyValue ([pscustomobject]@{}) }
        if (-not $j.profiles.defaults.PSObject.Properties['font'] -or $j.profiles.defaults.font -isnot [pscustomobject]) {
            if ($j.profiles.defaults.PSObject.Properties['font']) { $j.profiles.defaults.font = [pscustomobject]@{} }
            else { $j.profiles.defaults | Add-Member -NotePropertyName font -NotePropertyValue ([pscustomobject]@{}) }
        }
        if ($j.profiles.defaults.font.PSObject.Properties['face']) { $j.profiles.defaults.font.face = 'JetBrainsMono Nerd Font' }
        else { $j.profiles.defaults.font | Add-Member -NotePropertyName face -NotePropertyValue 'JetBrainsMono Nerd Font' }
        if (@($j.profiles.list | Where-Object { $_.guid -eq $targetGuid }).Count -gt 0) {
            if ($j.PSObject.Properties['defaultProfile']) { $j.defaultProfile = $targetGuid }
            else { $j | Add-Member -NotePropertyName defaultProfile -NotePropertyValue $targetGuid }
        }
        # Bo phim tat Alt+Enter full man hinh mac dinh cua Windows Terminal (van dung F11 duoc) de khong xung dot voi Komorebi
        if (-not $j.PSObject.Properties['actions'] -or $null -eq $j.actions) {
            if ($j.PSObject.Properties['actions']) { $j.actions = @() }
            else { $j | Add-Member -NotePropertyName actions -NotePropertyValue @() }
        }
        $hasAltEnter = @($j.actions | Where-Object { $_.keys -eq 'alt+enter' }).Count -gt 0
        if (-not $hasAltEnter) {
            $j.actions = @($j.actions) + @([pscustomobject]@{ command = 'unbound'; keys = 'alt+enter' })
        }
        [IO.File]::WriteAllText($p, ($j | ConvertTo-Json -Depth 50), $utf8)
        $wtDone = $true
    }
    if ($wtDone) { Write-Host ("   Windows Terminal: font JetBrainsMono Nerd Font, mo {0} mac dinh" -f $targetLabel) }
    elseif (Has wt) { Write-Host '   Windows Terminal: chua co file cai dat -> mo Windows Terminal 1 lan roi chay lai' -ForegroundColor Yellow }

    # 6. Git
    if (Has git) {
        git config --global init.defaultBranch main
        if (Has delta) {
            git config --global core.pager delta
            git config --global interactive.diffFilter 'delta --color-only'
            git config --global delta.navigate true
            git config --global merge.conflictstyle zdiff3
        }
        if (-not (git config --global user.name)) { $n = Read-Host '   Ten hien thi cho git (Enter = bo qua)'; if ($n) { git config --global user.name $n } }
        if (-not (git config --global user.email)) { $e = Read-Host '   Email cho git (Enter = bo qua)'; if ($e) { git config --global user.email $e } }
        Write-Host '   Git: nhanh mac dinh main' $(if (Has delta) { '+ diff bang delta' })
    }

    # 7. Node LTS qua fnm
    if (Has fnm) {
        $hasNode = (fnm list 2>$null | Out-String) -match 'v\d'
        if (-not $hasNode) { Write-Host '   Node.js: cai ban LTS...'; fnm install --lts 2>&1 | Out-Null }
        fnm default lts-latest 2>&1 | Out-Null
        Write-Host '   Node.js: da co ban LTS (fnm)'
    }
}

# ======================================================================
#  KET QUA
# ======================================================================
Say 'Ket qua' 'Green'
if ($results.Count -gt 0) {
    $results | Format-Table -AutoSize | Out-String | Write-Host
} elseif ($doConfig) {
    Write-Host '  Da cap nhat cau hinh Windows PowerShell 5.1 / CMD.'
}
Write-Host '  Dong cua so nay, mo Windows Terminal (hoac PowerShell / CMD) moi, go  tips  de xem cac lenh tat.' -ForegroundColor Green
$bad = @($results | Where-Object { $_.'Ket qua' -like 'loi*' })
if ($bad.Count) {
    Write-Host '  Cai loi phan nao: chay lai wj tools install cli.' -ForegroundColor Yellow
    exit 1
}
exit 0
