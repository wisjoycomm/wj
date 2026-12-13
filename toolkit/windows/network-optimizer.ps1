#Requires -Version 5.1
<#
.SYNOPSIS
    Windows Network & Stability Optimizer Toolkit (embedded in wj).
    Supports: diagnose | optimize | verify | revert, with -Json and -DryRun modes.
#>

[CmdletBinding()]
param(
    [Parameter(Mandatory = $true)]
    [ValidateSet("diagnose", "optimize", "verify", "revert")]
    [string]$Action,

    [string]$AdapterName = "",
    [string[]]$DnsServers = @("1.1.1.1", "8.8.8.8"),
    [switch]$EnableDoH,
    [switch]$DisableRsc,
    [switch]$DisableFastStartup,
    [switch]$CleanTemp,
    [string[]]$DisableStartupApps = @(),
    [switch]$DryRun,
    [ValidateRange(2, 20)]
    [int]$PingCount = 5,
    [string]$BackupPath = "",
    [switch]$Json,
    [switch]$NoPause
)

$ErrorActionPreference = "Stop"

# Normalize comma-separated array arguments passed via powershell.exe -File.
$DnsServers = @($DnsServers | ForEach-Object { "$_".Split(',') } | ForEach-Object { $_.Trim() } | Where-Object { $_ })
$DisableStartupApps = @($DisableStartupApps | ForEach-Object { "$_".Split(',') } | ForEach-Object { $_.Trim() } | Where-Object { $_ })

if ([string]::IsNullOrWhiteSpace($BackupPath)) {
    $BackupPath = Join-Path $env:USERPROFILE ".wj\network-backup.json"
}

function Test-IsAdmin {
    $identity = [Security.Principal.WindowsIdentity]::GetCurrent()
    $principal = New-Object Security.Principal.WindowsPrincipal($identity)
    return $principal.IsInRole([Security.Principal.WindowsBuiltInRole]::Administrator)
}

function Invoke-SelfElevate {
    $argList = @(
        "-NoProfile",
        "-ExecutionPolicy", "Bypass",
        "-File", "`"$PSCommandPath`"",
        "-Action", $Action,
        "-PingCount", $PingCount,
        "-BackupPath", "`"$BackupPath`""
    )
    if ($AdapterName) { $argList += @("-AdapterName", "`"$AdapterName`"") }
    if ($DnsServers -and $DnsServers.Count -gt 0) { $argList += @("-DnsServers", "`"$($DnsServers -join ',')`"") }
    if ($EnableDoH) { $argList += "-EnableDoH" }
    if ($DisableRsc) { $argList += "-DisableRsc" }
    if ($DisableFastStartup) { $argList += "-DisableFastStartup" }
    if ($CleanTemp) { $argList += "-CleanTemp" }
    if ($DisableStartupApps -and $DisableStartupApps.Count -gt 0) {
        $argList += @("-DisableStartupApps", "`"$($DisableStartupApps -join ',')`"")
    }
    if ($DryRun) { $argList += "-DryRun" }
    if ($Json) { $argList += "-Json" }
    # In a new UAC console window (non-Json), leave pause enabled so the user can read the report before it closes.
    if ($Json -and $NoPause) { $argList += "-NoPause" }

    try {
        $proc = Start-Process -FilePath "powershell.exe" -ArgumentList ($argList -join " ") -Verb RunAs -Wait -PassThru -ErrorAction Stop
        return $proc.ExitCode
    } catch {
        Write-Host "Da huy quyen Admin (UAC) -> khong thay doi he thong." -ForegroundColor Yellow
        return 1
    }
}

function Get-PrimaryAdapter {
    param([string]$RequestedName)
    if (-not [string]::IsNullOrWhiteSpace($RequestedName)) {
        $a = Get-NetAdapter -Name $RequestedName -ErrorAction SilentlyContinue
        if ($a) { return $a }
    }
    $route = Get-NetRoute -DestinationPrefix "0.0.0.0/0" -ErrorAction SilentlyContinue |
        Sort-Object -Property RouteMetric, InterfaceMetric |
        Select-Object -First 1
    if ($route) {
        $a = Get-NetAdapter -InterfaceIndex $route.InterfaceIndex -ErrorAction SilentlyContinue
        if ($a) { return $a }
    }
    return (Get-NetAdapter | Where-Object { $_.Status -eq "Up" } | Select-Object -First 1)
}

function Get-DefaultGateway {
    param([int]$InterfaceIndex)
    $r = Get-NetRoute -InterfaceIndex $InterfaceIndex -DestinationPrefix "0.0.0.0/0" -ErrorAction SilentlyContinue |
        Sort-Object -Property RouteMetric | Select-Object -First 1
    if ($r) { return $r.NextHop }
    return $null
}

function Measure-PingStats {
    param([string]$Target, [int]$Count = 5)
    if ([string]::IsNullOrWhiteSpace($Target)) { return $null }
    try {
        $results = Test-Connection -ComputerName $Target -Count $Count -ErrorAction SilentlyContinue
        $times = @()
        foreach ($r in $results) {
            if ($null -ne $r.PSObject.Properties["ResponseTime"] -and $null -ne $r.ResponseTime) {
                $times += [double]$r.ResponseTime
            } elseif ($null -ne $r.PSObject.Properties["Latency"] -and $r.Status -eq "Success") {
                $times += [double]$r.Latency
            }
        }
        if ($times.Count -eq 0) {
            return [ordered]@{
                target = $Target; sent = $Count; received = 0; loss_pct = 100
                min_ms = $null; avg_ms = $null; max_ms = $null; jitter_ms = $null
            }
        }
        $stats = $times | Measure-Object -Minimum -Maximum -Average
        return [ordered]@{
            target    = $Target
            sent      = $Count
            received  = $times.Count
            loss_pct  = [math]::Round((($Count - $times.Count) / $Count) * 100, 1)
            min_ms    = [math]::Round($stats.Minimum, 1)
            avg_ms    = [math]::Round($stats.Average, 1)
            max_ms    = [math]::Round($stats.Maximum, 1)
            jitter_ms = [math]::Round(($stats.Maximum - $stats.Minimum), 1)
        }
    } catch {
        return [ordered]@{ target = $Target; error = $_.Exception.Message }
    }
}

function Measure-DnsSpeed {
    param([string]$Server, [string]$Domain = "github.com")
    try {
        $ms = (Measure-Command {
            if ([string]::IsNullOrWhiteSpace($Server)) {
                Resolve-DnsName -Name $Domain -DnsOnly -NoHostsFile -ErrorAction Stop | Out-Null
            } else {
                Resolve-DnsName -Name $Domain -Server $Server -DnsOnly -NoHostsFile -ErrorAction Stop | Out-Null
            }
        }).TotalMilliseconds
        return [math]::Round($ms, 1)
    } catch {
        return $null
    }
}

function Get-WirelessPowerIndex {
    $out = powercfg /q SCHEME_CURRENT 19cbb8fa-5279-450e-9fac-8a3d5fedd0c1 12bbebe6-58d6-4636-95bb-3217ef867c1a 2>$null
    $ac = $null; $dc = $null
    foreach ($line in $out) {
        if ($line -match "Current AC Power Setting Index:\s*0x([0-9a-fA-F]+)") {
            $ac = [Convert]::ToInt32($Matches[1], 16)
        }
        if ($line -match "Current DC Power Setting Index:\s*0x([0-9a-fA-F]+)") {
            $dc = [Convert]::ToInt32($Matches[1], 16)
        }
    }
    return [ordered]@{ ac_index = $ac; dc_index = $dc }
}

function Get-AdapterTuningCandidates {
    param([string]$Name)
    $props = Get-NetAdapterAdvancedProperty -Name $Name -ErrorAction SilentlyContinue
    $candidates = @()
    foreach ($p in $props) {
        $kw = $p.RegistryKeyword
        $dn = $p.DisplayName
        $valid = @($p.ValidDisplayValues)
        $targetVal = $null

        if ($kw -match "ROAM" -or $dn -match "Roaming") {
            foreach ($pref in @("1. Lowest", "Lowest", "Low")) {
                if ($valid -contains $pref) { $targetVal = $pref; break }
            }
        } elseif ($kw -match "LpsEn" -or $dn -match "Leisure Power Save|MIMO Power Save|Power Saving Mode|U-APSD") {
            foreach ($pref in @("No SMPS", "Low", "Disabled", "CAM")) {
                if ($valid -contains $pref) { $targetVal = $pref; break }
            }
        }

        if ($null -ne $targetVal) {
            $candidates += [ordered]@{
                display_name     = $dn
                registry_keyword = $kw
                current_value    = $p.DisplayValue
                recommended      = $targetVal
                valid_values     = $valid
            }
        }
    }
    return $candidates
}

function Get-SystemDiagnostics {
    param([int]$Count)
    $adapter = Get-PrimaryAdapter -RequestedName $AdapterName
    if (-not $adapter) { throw "No active network adapter found." }

    $ifName = $adapter.Name
    $gateway = Get-DefaultGateway -InterfaceIndex $adapter.ifIndex
    $dnsV4 = @((Get-DnsClientServerAddress -InterfaceAlias $ifName -AddressFamily IPv4 -ErrorAction SilentlyContinue).ServerAddresses)
    $dnsV6 = @((Get-DnsClientServerAddress -InterfaceAlias $ifName -AddressFamily IPv6 -ErrorAction SilentlyContinue).ServerAddresses)
    $rsc = Get-NetAdapterRsc -Name $ifName -ErrorAction SilentlyContinue

    $dohList = @()
    if (Get-Command Get-DnsClientDohServerAddress -ErrorAction SilentlyContinue) {
        $dohRaw = Get-DnsClientDohServerAddress -ErrorAction SilentlyContinue |
            Where-Object { $_.ServerAddress -in $DnsServers }
        foreach ($d in $dohRaw) {
            $dohList += [ordered]@{
                server             = $d.ServerAddress
                auto_upgrade       = [bool]$d.AutoUpgrade
                allow_udp_fallback = [bool]$d.AllowFallbackToUdp
            }
        }
    }

    $nti = (Get-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile" -Name "NetworkThrottlingIndex" -ErrorAction SilentlyContinue).NetworkThrottlingIndex
    $doMode = (Get-ItemProperty -Path "HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization" -Name "DODownloadMode" -ErrorAction SilentlyContinue).DODownloadMode
    $fastStartup = (Get-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power" -Name "HiberbootEnabled" -ErrorAction SilentlyContinue).HiberbootEnabled
    $wirelessPower = Get-WirelessPowerIndex

    $os = Get-CimInstance Win32_OperatingSystem
    $cs = Get-CimInstance Win32_ComputerSystem
    $uptime = (Get-Date) - $os.LastBootUpTime
    $totalRamGB = [math]::Round($os.TotalVisibleMemorySize / 1MB, 1)
    $freeRamGB = [math]::Round($os.FreePhysicalMemory / 1MB, 1)
    $ramUsedPct = if ($totalRamGB -gt 0) { [math]::Round((($totalRamGB - $freeRamGB) / $totalRamGB) * 100, 1) } else { 0 }
    $tempSum = (Get-ChildItem $env:TEMP -Recurse -Force -ErrorAction SilentlyContinue | Measure-Object -Property Length -Sum).Sum
    $tempBytes = if ($null -ne $tempSum) { [double]$tempSum } else { 0.0 }
    $tempMB = [math]::Round($tempBytes / 1MB, 1)

    $dnsBench = [ordered]@{}
    if ($dnsV4.Count -gt 0) {
        $dnsBench[$dnsV4[0]] = Measure-DnsSpeed -Server $dnsV4[0]
    }
    foreach ($srv in $DnsServers) {
        if (-not $dnsBench.Contains($srv)) {
            $dnsBench[$srv] = Measure-DnsSpeed -Server $srv
        }
    }

    $candidates = @(Get-AdapterTuningCandidates -Name $ifName)
    $findings = @()
    if ($dnsV4.Count -gt 0 -and $dnsBench[$dnsV4[0]] -and $dnsBench["1.1.1.1"] -and ($dnsBench[$dnsV4[0]] -gt ($dnsBench["1.1.1.1"] * 2)) -and ($dnsBench[$dnsV4[0]] -gt 80)) {
        $findings += "Slow active DNS ($($dnsV4[0]): $($dnsBench[$dnsV4[0]]) ms vs 1.1.1.1: $($dnsBench['1.1.1.1']) ms)"
    }
    foreach ($c in $candidates) {
        if ($c.current_value -ne $c.recommended) {
            $findings += "Adapter '$($c.display_name)' is '$($c.current_value)' (recommended: '$($c.recommended)')"
        }
    }
    if ($null -ne $wirelessPower.ac_index -and $wirelessPower.ac_index -ne 0) {
        $findings += "AC Wireless Power Saving is enabled (index=$($wirelessPower.ac_index), recommended: 0)"
    }
    if ($null -ne $nti -and $nti -ne 4294967295 -and $nti -ne -1) {
        $findings += "NetworkThrottlingIndex is throttled ($nti)"
    }
    if ($null -eq $doMode -or $doMode -ne 0) {
        $findings += "Windows Update Delivery Optimization P2P is not disabled"
    }
    if ($tempMB -gt 500) {
        $findings += "User TEMP folder has $tempMB MB of temporary files"
    }

    return [ordered]@{
        timestamp       = (Get-Date).ToString("o")
        is_admin        = Test-IsAdmin
        system          = [ordered]@{
            os           = "$($os.Caption) ($($os.BuildNumber))"
            manufacturer = $cs.Manufacturer
            model        = $cs.Model
            uptime_hours = [math]::Round($uptime.TotalHours, 1)
            ram_free_gb  = $freeRamGB
            ram_total_gb = $totalRamGB
            ram_used_pct = $ramUsedPct
            temp_mb      = $tempMB
            fast_startup = ($fastStartup -eq 1)
        }
        adapter         = [ordered]@{
            name           = $ifName
            description    = $adapter.InterfaceDescription
            link_speed     = $adapter.LinkSpeed
            driver_version = $adapter.DriverVersion
            driver_date    = if ($adapter.DriverDate -is [datetime]) { $adapter.DriverDate.ToString("yyyy-MM-dd") } elseif ($adapter.DriverDate) { [string]$adapter.DriverDate } else { $null }
            gateway        = $gateway
            dns_ipv4       = $dnsV4
            dns_ipv6       = $dnsV6
            rsc_ipv4       = if ($rsc) { [bool]$rsc.IPv4Enabled } else { $null }
            rsc_ipv6       = if ($rsc) { [bool]$rsc.IPv6Enabled } else { $null }
            tuning_props   = $candidates
        }
        windows_network = [ordered]@{
            wireless_power_ac_index  = $wirelessPower.ac_index
            wireless_power_dc_index  = $wirelessPower.dc_index
            network_throttling_index = $nti
            delivery_opt_mode        = $doMode
            doh                      = $dohList
        }
        benchmarks      = [ordered]@{
            dns_resolve_ms = $dnsBench
            ping_gateway   = Measure-PingStats -Target $gateway -Count $Count
            ping_internet  = Measure-PingStats -Target "1.1.1.1" -Count $Count
        }
        findings        = $findings
    }
}

function Disable-StartupItems {
    param([string[]]$Names, [switch]$WhatIfMode)
    $changes = @()
    if (-not $Names -or $Names.Count -eq 0) { return $changes }
    $runPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Run"
    $approvedPath = "HKCU:\Software\Microsoft\Windows\CurrentVersion\Explorer\StartupApproved\Run"
    $skipProps = @("PSPath", "PSParentPath", "PSChildName", "PSDrive", "PSProvider")
    $runProps = @((Get-ItemProperty -Path $runPath -ErrorAction SilentlyContinue).PSObject.Properties.Name | Where-Object { $skipProps -notcontains $_ })
    $disabledBytes = [byte[]](0x03,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00,0x00)

    foreach ($t in $Names) {
        $matched = $runProps | Where-Object { $_ -eq $t -or $_ -like "$t*" }
        foreach ($m in $matched) {
            if (-not $WhatIfMode) {
                if (-not (Test-Path $approvedPath)) { New-Item -Path $approvedPath -Force | Out-Null }
                Set-ItemProperty -Path $approvedPath -Name $m -Type Binary -Value $disabledBytes
            }
            $changes += "Startup disabled: $m"
        }
    }
    return $changes
}

function Clear-UserTemp {
    param([switch]$WhatIfMode)
    $beforeSum = (Get-ChildItem $env:TEMP -Recurse -Force -ErrorAction SilentlyContinue | Measure-Object -Property Length -Sum).Sum
    $before = if ($null -ne $beforeSum) { [double]$beforeSum } else { 0.0 }
    if ($WhatIfMode) {
        return [ordered]@{ action = "clean_temp"; dry_run = $true; current_mb = [math]::Round($before / 1MB, 1) }
    }
    Get-ChildItem $env:TEMP -Force -ErrorAction SilentlyContinue | ForEach-Object {
        Remove-Item $_.FullName -Recurse -Force -ErrorAction SilentlyContinue
    }
    $afterSum = (Get-ChildItem $env:TEMP -Recurse -Force -ErrorAction SilentlyContinue | Measure-Object -Property Length -Sum).Sum
    $after = if ($null -ne $afterSum) { [double]$afterSum } else { 0.0 }
    return [ordered]@{
        action       = "clean_temp"
        freed_mb     = [math]::Round(($before - $after) / 1MB, 1)
        remaining_mb = [math]::Round($after / 1MB, 1)
    }
}

function Invoke-Optimize {
    if (-not $DryRun -and -not (Test-IsAdmin)) {
        if ($Json) {
            $err = [ordered]@{
                status  = "elevation_required"
                message = "Administrator privileges are required for 'optimize'. Re-run elevated or without -Json to trigger UAC."
            }
            $err | ConvertTo-Json -Depth 5
            exit 2
        }
        Write-Host "Dang xin quyen Administrator (UAC)..." -ForegroundColor Yellow
        $code = Invoke-SelfElevate
        exit $code
    }

    $before = Get-SystemDiagnostics -Count $PingCount
    $ifName = $before.adapter.name
    $applied = @()

    if (-not $DryRun -and -not (Test-Path $BackupPath)) {
        $backupDir = Split-Path -Path $BackupPath -Parent
        if ($backupDir -and -not (Test-Path $backupDir)) {
            New-Item -ItemType Directory -Force -Path $backupDir | Out-Null
        }
        $utf8NoBom = New-Object Text.UTF8Encoding $false
        [IO.File]::WriteAllText($BackupPath, ($before | ConvertTo-Json -Depth 8), $utf8NoBom)
        $applied += "Saved backup snapshot to $BackupPath"
    }

    # 1. Configure IPv4 DNS
    if ($DnsServers -and $DnsServers.Count -gt 0) {
        if (-not $DryRun) {
            Set-DnsClientServerAddress -InterfaceAlias $ifName -ServerAddresses $DnsServers
        }
        $applied += "Set IPv4 DNS on '$ifName' -> $($DnsServers -join ', ')"
    }

    # 2. Optional DNS-over-HTTPS with UDP fallback
    if ($EnableDoH -and (Get-Command Set-DnsClientDohServerAddress -ErrorAction SilentlyContinue)) {
        $dohTemplates = @{
            "1.1.1.1" = "https://cloudflare-dns.com/dns-query"
            "1.0.0.1" = "https://cloudflare-dns.com/dns-query"
            "8.8.8.8" = "https://dns.google/dns-query"
            "8.8.4.4" = "https://dns.google/dns-query"
        }
        foreach ($srv in $DnsServers) {
            if ($dohTemplates.ContainsKey($srv)) {
                if (-not $DryRun) {
                    $existing = Get-DnsClientDohServerAddress -ServerAddress $srv -ErrorAction SilentlyContinue
                    if ($existing) {
                        Set-DnsClientDohServerAddress -ServerAddress $srv -AllowFallbackToUdp $true -AutoUpgrade $true -ErrorAction SilentlyContinue
                    } else {
                        Add-DnsClientDohServerAddress -ServerAddress $srv -DohTemplate $dohTemplates[$srv] -AllowFallbackToUdp $true -AutoUpgrade $true -ErrorAction SilentlyContinue
                    }
                }
                $applied += "Enabled DoH (AutoUpgrade + UDP Fallback) for $srv"
            }
        }
    }

    # 3. Tune adapter advanced power/roaming properties dynamically
    foreach ($c in $before.adapter.tuning_props) {
        if ($c.current_value -ne $c.recommended) {
            if (-not $DryRun) {
                Set-NetAdapterAdvancedProperty -Name $ifName -RegistryKeyword $c.registry_keyword -DisplayValue $c.recommended -ErrorAction SilentlyContinue
            }
            $applied += "Adapter '$ifName': $($c.display_name) ($($c.current_value) -> $($c.recommended))"
        }
    }

    # 4. AC Wireless Power Saving -> Maximum Performance (0)
    if ($null -ne $before.windows_network.wireless_power_ac_index -and $before.windows_network.wireless_power_ac_index -ne 0) {
        if (-not $DryRun) {
            powercfg /setacvalueindex SCHEME_CURRENT 19cbb8fa-5279-450e-9fac-8a3d5fedd0c1 12bbebe6-58d6-4636-95bb-3217ef867c1a 0 | Out-Null
            powercfg /setactive SCHEME_CURRENT | Out-Null
        }
        $applied += "Power Plan AC Wireless Power Saving -> Maximum Performance (0)"
    }

    # 5. Disable Windows NetworkThrottlingIndex & Delivery Optimization P2P
    if (-not $DryRun) {
        Set-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile" -Name "NetworkThrottlingIndex" -Type DWord -Value 0xffffffff
        $doPath = "HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization"
        if (-not (Test-Path $doPath)) { New-Item -Path $doPath -Force | Out-Null }
        Set-ItemProperty -Path $doPath -Name "DODownloadMode" -Type DWord -Value 0
    }
    $applied += "NetworkThrottlingIndex -> 0xFFFFFFFF (Disabled); DeliveryOptimization DODownloadMode -> 0 (HTTP only)"

    # 6. Optional: Disable RSC
    if ($DisableRsc) {
        if (-not $DryRun) {
            Disable-NetAdapterRsc -Name $ifName -ErrorAction SilentlyContinue
        }
        $applied += "Disabled RSC on '$ifName'"
    }

    # 7. Optional: Disable Fast Startup
    if ($DisableFastStartup) {
        if (-not $DryRun) {
            Set-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power" -Name "HiberbootEnabled" -Type DWord -Value 0
        }
        $applied += "Disabled Windows Fast Startup (HiberbootEnabled = 0)"
    }

    # 8. Optional: Disable Startup Apps
    $startupChanges = @(Disable-StartupItems -Names $DisableStartupApps -WhatIfMode:$DryRun)
    $applied += $startupChanges

    # 9. Optional: Clean User TEMP
    $tempResult = $null
    if ($CleanTemp) {
        $tempResult = Clear-UserTemp -WhatIfMode:$DryRun
        $applied += "Cleaned user %TEMP%"
    }

    # 10. Flush DNS cache
    if (-not $DryRun) {
        Clear-DnsClientCache
        Start-Sleep -Seconds 1
    }

    $after = if ($DryRun) { $null } else { Get-SystemDiagnostics -Count $PingCount }
    return [ordered]@{
        action           = "optimize"
        dry_run          = [bool]$DryRun
        backup_path      = $BackupPath
        changes          = $applied
        temp_cleanup     = $tempResult
        restart_required = (-not $DryRun)
        before           = $before
        after            = $after
    }
}

function Invoke-Revert {
    if (-not $DryRun -and -not (Test-IsAdmin)) {
        if ($Json) {
            [ordered]@{
                status  = "elevation_required"
                message = "Administrator privileges are required for 'revert'."
            } | ConvertTo-Json -Depth 5
            exit 2
        }
        Write-Host "Dang xin quyen Administrator (UAC)..." -ForegroundColor Yellow
        $code = Invoke-SelfElevate
        exit $code
    }

    $backup = if (Test-Path $BackupPath) { [IO.File]::ReadAllText($BackupPath) | ConvertFrom-Json } else { $null }
    $reqAdapter = if ($backup -and $backup.adapter -and $backup.adapter.name) { $backup.adapter.name } else { $AdapterName }
    $adapter = Get-PrimaryAdapter -RequestedName $reqAdapter
    if (-not $adapter) { throw "No active network adapter found." }
    $ifName = $adapter.Name
    $reverted = @()

    # 1. Revert DNS (reset to DHCP)
    if (-not $DryRun) {
        Set-DnsClientServerAddress -InterfaceAlias $ifName -ResetServerAddresses
    }
    $reverted += "Reset DNS on '$ifName' to DHCP (automatic)"

    # 2. Revert adapter advanced properties from backup
    if ($backup -and $backup.adapter.tuning_props) {
        foreach ($p in $backup.adapter.tuning_props) {
            if (-not $DryRun) {
                Set-NetAdapterAdvancedProperty -Name $ifName -RegistryKeyword $p.registry_keyword -DisplayValue $p.current_value -ErrorAction SilentlyContinue
            }
            $reverted += "Adapter '$ifName': $($p.display_name) -> $($p.current_value)"
        }
    }

    # 3. Revert RSC if it was enabled in backup
    if ($backup -and ($backup.adapter.rsc_ipv4 -or $backup.adapter.rsc_ipv6)) {
        if (-not $DryRun) {
            Enable-NetAdapterRsc -Name $ifName -ErrorAction SilentlyContinue
        }
        $reverted += "Re-enabled RSC on '$ifName'"
    }

    # 4. Revert Wireless AC Power Index
    $origAc = if ($backup -and $null -ne $backup.windows_network.wireless_power_ac_index) { [int]$backup.windows_network.wireless_power_ac_index } else { 0 }
    if (-not $DryRun) {
        powercfg /setacvalueindex SCHEME_CURRENT 19cbb8fa-5279-450e-9fac-8a3d5fedd0c1 12bbebe6-58d6-4636-95bb-3217ef867c1a $origAc | Out-Null
        powercfg /setactive SCHEME_CURRENT | Out-Null
    }
    $reverted += "Restored Power Plan AC Wireless index -> $origAc"

    # 5. Revert NetworkThrottlingIndex & DeliveryOptimization
    $origNti = 10
    if ($backup -and $null -ne $backup.windows_network.network_throttling_index) {
        $rawNti = [int64]$backup.windows_network.network_throttling_index
        if ($rawNti -lt 0 -or $rawNti -ge 4294967295) { $origNti = 0xffffffff } else { $origNti = [int]$rawNti }
    }
    if (-not $DryRun) {
        Set-ItemProperty -Path "HKLM:\SOFTWARE\Microsoft\Windows NT\CurrentVersion\Multimedia\SystemProfile" -Name "NetworkThrottlingIndex" -Type DWord -Value $origNti
        Remove-ItemProperty -Path "HKLM:\SOFTWARE\Policies\Microsoft\Windows\DeliveryOptimization" -Name "DODownloadMode" -ErrorAction SilentlyContinue
        if ($backup -and $backup.system.fast_startup) {
            Set-ItemProperty -Path "HKLM:\SYSTEM\CurrentControlSet\Control\Session Manager\Power" -Name "HiberbootEnabled" -Type DWord -Value 1
        }
        Clear-DnsClientCache
    }
    $reverted += "Restored NetworkThrottlingIndex -> $origNti; removed DeliveryOptimization policy override"

    return [ordered]@{
        action      = "revert"
        dry_run     = [bool]$DryRun
        used_backup = ($null -ne $backup)
        reverted    = $reverted
    }
}

function Write-HumanReport {
    param($Data, [string]$Mode)
    if ($Mode -in @("diagnose", "verify")) {
        Write-Host "=== WINDOWS NETWORK $($Mode.ToUpper()) ===" -ForegroundColor Cyan
        Write-Host ("Adapter : {0} ({1}) | Link: {2} | Driver: {3} ({4})" -f $Data.adapter.name, $Data.adapter.description, $Data.adapter.link_speed, $Data.adapter.driver_version, $Data.adapter.driver_date)
        Write-Host ("DNS IPv4: {0} | Gateway: {1} | RSC(v4/v6): {2}/{3}" -f ($Data.adapter.dns_ipv4 -join ", "), $Data.adapter.gateway, $Data.adapter.rsc_ipv4, $Data.adapter.rsc_ipv6)
        Write-Host ("Power AC/DC: {0}/{1} | Throttling: {2} | DeliveryOpt: {3} | FastStartup: {4}" -f $Data.windows_network.wireless_power_ac_index, $Data.windows_network.wireless_power_dc_index, $Data.windows_network.network_throttling_index, $Data.windows_network.delivery_opt_mode, $Data.system.fast_startup)
        Write-Host ("System  : RAM {0}/{1} GB free ({2}% used) | TEMP: {3} MB | Uptime: {4}h" -f $Data.system.ram_free_gb, $Data.system.ram_total_gb, $Data.system.ram_used_pct, $Data.system.temp_mb, $Data.system.uptime_hours)
        Write-Host "`n--- Benchmarks ---" -ForegroundColor Yellow
        foreach ($k in $Data.benchmarks.dns_resolve_ms.Keys) {
            Write-Host ("  DNS {0,-15}: {1} ms" -f $k, $Data.benchmarks.dns_resolve_ms[$k])
        }
        foreach ($p in @($Data.benchmarks.ping_gateway, $Data.benchmarks.ping_internet)) {
            if ($p) {
                Write-Host ("  Ping {0,-14}: Loss {1}% | Min {2}ms | Avg {3}ms | Max {4}ms | Jitter {5}ms" -f $p.target, $p.loss_pct, $p.min_ms, $p.avg_ms, $p.max_ms, $p.jitter_ms)
            }
        }
        Write-Host "`n--- Findings ---" -ForegroundColor Yellow
        if ($Data.findings.Count -eq 0) {
            Write-Host "  No major network bottlenecks detected." -ForegroundColor Green
        } else {
            foreach ($f in $Data.findings) { Write-Host "  - $f" -ForegroundColor DarkYellow }
        }
    } elseif ($Mode -eq "optimize") {
        Write-Host "=== OPTIMIZE $(if($Data.dry_run){'(DRY RUN)'}else{'COMPLETE'}) ===" -ForegroundColor Cyan
        foreach ($c in $Data.changes) { Write-Host "  + $c" -ForegroundColor Green }
        if ($Data.temp_cleanup -and $null -ne $Data.temp_cleanup.freed_mb) {
            Write-Host ("  + TEMP freed: {0} MB (remaining: {1} MB)" -f $Data.temp_cleanup.freed_mb, $Data.temp_cleanup.remaining_mb) -ForegroundColor Green
        }
        if ($Data.after) {
            Write-Host ""
            Write-HumanReport -Data $Data.after -Mode "verify"
        }
        if (-not $Data.dry_run) {
            Write-Host ("`nBackup: {0} (khoi phuc: wj net revert)" -f $Data.backup_path) -ForegroundColor Cyan
            Write-Host "Khoi dong lai may de NetworkThrottlingIndex ap dung tron ven." -ForegroundColor Yellow
        }
    } elseif ($Mode -eq "revert") {
        Write-Host "=== REVERT $(if($Data.dry_run){'(DRY RUN)'}else{'COMPLETE'}) ===" -ForegroundColor Cyan
        foreach ($r in $Data.reverted) { Write-Host "  - $r" -ForegroundColor Yellow }
    }
}

# --- Entrypoint ---
$output = switch ($Action) {
    "diagnose" { Get-SystemDiagnostics -Count $PingCount }
    "verify"   { Get-SystemDiagnostics -Count $PingCount }
    "optimize" { Invoke-Optimize }
    "revert"   { Invoke-Revert }
}

if ($Json) {
    $output | ConvertTo-Json -Depth 10
} else {
    Write-HumanReport -Data $output -Mode $Action
    if (-not $NoPause -and $Action -in @("optimize", "revert") -and -not $DryRun -and (Test-IsAdmin)) {
        Read-Host "`nPress Enter to close"
    }
}
