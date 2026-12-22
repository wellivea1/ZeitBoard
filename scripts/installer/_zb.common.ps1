# _zb.common.ps1 - shared support library for the ZeitBoard install/update
# tooling (docs/install-update-design.md). Dot-source this first from every
# entry script:  . "$PSScriptRoot\_zb.common.ps1"
#
# Windows PowerShell 5.1 is the floor: no ternary, no ?., no &&, no null
# coalescing. Nothing here acts on load - only function/variable definitions.
# StrictMode is deliberately NOT set here: this file is dot-sourced, so it must
# not change the calling scope's strictness. Entry scripts opt in themselves.

# --- Paths -----------------------------------------------------------------

function Get-ZbPaths {
    # The single source of truth for every location the tooling touches.
    $installerDir = $PSScriptRoot
    $scriptsDir = Split-Path -Parent $installerDir
    $repoRoot = Split-Path -Parent $scriptsDir
    $localAppData = [Environment]::GetFolderPath('LocalApplicationData')
    $appData = [Environment]::GetFolderPath('ApplicationData')
    [pscustomobject]@{
        RepoRoot   = $repoRoot
        Installer  = $installerDir
        Tools      = Join-Path $repoRoot '.tools'
        ToolsBin   = Join-Path $repoRoot '.tools\bin'
        InstallDir = Join-Path $localAppData 'Programs\ZeitBoard'
        DataDir    = Join-Path $appData 'ZeitBoard'
        LogDir     = Join-Path $env:TEMP 'zeitboard-install'
        Pins       = Join-Path $installerDir 'pins.psd1'
    }
}

function Get-ZbPins {
    $paths = Get-ZbPaths
    if (-not (Test-Path -LiteralPath $paths.Pins)) {
        throw "Pin manifest not found: $($paths.Pins)"
    }
    $pins = Import-PowerShellDataFile -LiteralPath $paths.Pins
    $problems = @(Test-ZbPins -Pins $pins)
    if ($problems.Count -gt 0) {
        throw "Pin manifest is invalid:`n - $($problems -join "`n - ")"
    }
    return $pins
}

function Test-ZbPins {
    # Structural check (used by the test runner and CI): every Url/Sha256Url is
    # https, and every downloadable entry carries exactly one integrity source.
    # Returns a list of problem strings; empty means valid.
    param([hashtable]$Pins)
    if (-not $Pins) { $Pins = Get-ZbPins }
    $problems = @()
    foreach ($name in $Pins.Keys) {
        $entry = $Pins[$name]
        if ($entry -isnot [hashtable]) { continue }
        if (-not $entry.ContainsKey('Url')) { continue } # system-only entry
        if ($entry.Url -notmatch '^https://') { $problems += "$name.Url is not https" }
        $hasLiteral = $entry.ContainsKey('Sha256') -and $entry.Sha256
        $hasUrl = $entry.ContainsKey('Sha256Url') -and $entry.Sha256Url
        if ($hasLiteral -and $hasUrl) { $problems += "$name has both Sha256 and Sha256Url (pick one)" }
        if (-not $hasLiteral -and -not $hasUrl) { $problems += "$name has neither Sha256 nor Sha256Url" }
        if ($hasUrl -and $entry.Sha256Url -notmatch '^https://') { $problems += "$name.Sha256Url is not https" }
        if ($hasLiteral -and $entry.Sha256 -notmatch '^[0-9a-fA-F]{64}$') {
            $problems += "$name.Sha256 is not a verified 64-character SHA-256"
        }
        $dirName = [string]$entry.DirName
        if (-not $entry.ContainsKey('DirName') -or [string]::IsNullOrWhiteSpace($dirName)) {
            $problems += "$name.DirName is required"
        }
        elseif ($dirName -notmatch '^[A-Za-z0-9][A-Za-z0-9._+-]*$') {
            $problems += "$name.DirName must be one safe directory name"
        }
        $probePath = [string]$entry.ProbePath
        if (-not $entry.ContainsKey('ProbePath') -or [string]::IsNullOrWhiteSpace($probePath)) {
            $problems += "$name.ProbePath is required"
        }
        elseif ([IO.Path]::IsPathRooted($probePath) -or $probePath -match '[*?]' -or @($probePath -split '[\\/]' | Where-Object { $_ -eq '..' }).Count -gt 0) {
            $problems += "$name.ProbePath must stay inside the extracted tool directory"
        }
    }
    return $problems
}

# --- Logging ---------------------------------------------------------------

$script:ZbLogFile = $null

function Set-ZbUtf8File {
    # Windows PowerShell 5.1's `Set-Content -Encoding UTF8` writes a BOM,
    # which Go's strict JSON decoder rejects. Use BOM-free UTF-8 explicitly.
    param(
        [Parameter(Mandatory)][string]$Path,
        [Parameter(Mandatory)][AllowEmptyString()][string]$Content
    )
    $encoding = New-Object System.Text.UTF8Encoding($false)
    [IO.File]::WriteAllText($Path, $Content, $encoding)
}

function Start-ZbLog {
    param([string]$Name = 'install', [switch]$DryRun)
    if ($DryRun) {
        $script:ZbLogFile = $null
        return $null
    }
    $paths = Get-ZbPaths
    New-Item -ItemType Directory -Force -Path $paths.LogDir | Out-Null
    $stamp = "$(Get-Date -Format 'yyyyMMdd-HHmmssfff')-$PID"
    $script:ZbLogFile = Join-Path $paths.LogDir "$Name-$stamp.log"
    Set-ZbUtf8File -Path $script:ZbLogFile -Content "ZeitBoard $Name log - $(Get-Date -Format o)`n"
    $script:ZbLogFile
}

function Write-ZbLog {
    param(
        [Parameter(Mandatory)][string]$Message,
        [ValidateSet('info', 'warn', 'fail', 'ok', 'step')][string]$Level = 'info'
    )
    $prefixes = @{ info = '  '; warn = '! '; fail = 'X '; ok = '+ '; step = '> ' }
    $colors = @{ info = 'Gray'; warn = 'Yellow'; fail = 'Red'; ok = 'Green'; step = 'Cyan' }
    Write-Host "$($prefixes[$Level])$Message" -ForegroundColor $colors[$Level]
    if ($script:ZbLogFile) {
        "[$Level] $Message" | Add-Content -Encoding UTF8 -LiteralPath $script:ZbLogFile
    }
}

function Enter-ZbLifecycleLock {
    $mutex = New-Object Threading.Mutex($false, 'Local\ZeitBoardInstallerLifecycle')
    $acquired = $false
    try {
        try { $acquired = $mutex.WaitOne(0) }
        catch [Threading.AbandonedMutexException] { $acquired = $true }
        if (-not $acquired) {
            throw 'Another ZeitBoard install, update, Android build, server install, or uninstall is already running in this Windows session.'
        }
        return $mutex
    }
    catch {
        if (-not $acquired) { $mutex.Dispose() }
        throw
    }
}

function Exit-ZbLifecycleLock {
    param([Threading.Mutex]$Mutex)
    if (-not $Mutex) { return }
    try {
        $Mutex.ReleaseMutex()
    }
    finally {
        $Mutex.Dispose()
    }
}

# --- Step runner -----------------------------------------------------------

function Invoke-ZbStep {
    <#
      Runs one named phase. -Check {} returning $true marks the step already
      satisfied (skipped). -DryRun prints the plan without running -Action.
      On failure: last log lines + the resume command, then rethrow.
    #>
    param(
        [Parameter(Mandatory)][string]$Name,
        [Parameter(Mandatory)][scriptblock]$Action,
        [scriptblock]$Check,
        [switch]$DryRun,
        [string]$ResumeHint
    )
    Write-ZbLog -Level step -Message $Name
    if ($Check) {
        $already = $false
        try { $already = [bool](& $Check) } catch { $already = $false }
        if ($already) {
            Write-ZbLog -Level ok -Message "already satisfied - skipped"
            return
        }
    }
    if ($DryRun) {
        Write-ZbLog -Level info -Message "[dry-run] would run: $Name"
        return
    }
    $start = Get-Date
    try {
        & $Action
        $elapsed = [int]((Get-Date) - $start).TotalSeconds
        Write-ZbLog -Level ok -Message "done (${elapsed}s)"
    }
    catch {
        Write-ZbLog -Level fail -Message "step failed: $Name"
        Write-ZbLog -Level fail -Message $_.Exception.Message
        if ($script:ZbLogFile) {
            Write-Host ''
            Write-Host '--- last log lines ---' -ForegroundColor DarkGray
            Get-Content -LiteralPath $script:ZbLogFile -Tail 20 | ForEach-Object { Write-Host $_ -ForegroundColor DarkGray }
            Write-Host "--- full log: $script:ZbLogFile ---" -ForegroundColor DarkGray
        }
        if ($ResumeHint) {
            Write-Host ''
            Write-ZbLog -Level warn -Message "resume with: $ResumeHint"
        }
        throw
    }
}

# --- Choices (interactive, flag-overridable, CI-safe) ----------------------

function Read-ZbChoice {
    <#
      Yes/no question. Precedence: an explicit -Override (from a flag) wins;
      then -NonInteractive returns -Default; otherwise prompt. This lets every
      decision-tree branch be answered from the command line or a CI run.
    #>
    param(
        [Parameter(Mandatory)][string]$Question,
        [bool]$Default = $false,
        [switch]$NonInteractive,
        [Nullable[bool]]$Override = $null
    )
    if ($null -ne $Override) { return [bool]$Override }
    if ($NonInteractive) { return $Default }
    if ($Default) { $hint = '[Y/n]' } else { $hint = '[y/N]' }
    $answer = Read-Host "$Question $hint"
    if ([string]::IsNullOrWhiteSpace($answer)) { return $Default }
    return @('y', 'yes') -contains $answer.Trim().ToLowerInvariant()
}

# --- Dependency probing and installation -----------------------------------

function Add-ZbToolPath {
    param([Parameter(Mandatory)][string]$Directory)
    if (Test-Path -LiteralPath $Directory) {
        # Prepend to the PROCESS PATH only - the machine is never polluted.
        if (($env:PATH -split ';') -notcontains $Directory) {
            $env:PATH = "$Directory;$env:PATH"
        }
    }
}

function Get-ZbExpectedHash {
    param([Parameter(Mandatory)][hashtable]$Pin)
    if ($Pin.ContainsKey('Sha256') -and $Pin.Sha256) {
        if ($Pin.Sha256 -like 'REPLACE_*') {
            throw "Pin '$($Pin.Version)' has an unverified placeholder checksum. Fill Sha256 in pins.psd1 (see the file header) before installing this component."
        }
        $hash = $Pin.Sha256.ToLowerInvariant()
        if ($hash -notmatch '^[0-9a-f]{64}$') {
            throw "Pin '$($Pin.Version)' does not contain a valid 64-character SHA-256."
        }
        return $hash
    }
    if ($Pin.ContainsKey('Sha256Url') -and $Pin.Sha256Url) {
        $text = (Invoke-WebRequest -UseBasicParsing -Uri $Pin.Sha256Url).Content
        $match = ''
        if ($Pin.ContainsKey('Match')) { $match = $Pin.Match }
        if ([string]::IsNullOrEmpty($match)) {
            # Bare "<hash>" (optionally "<hash>  <file>") - take the first token.
            $hash = (($text.Trim() -split '\s+') | Select-Object -First 1).ToLowerInvariant()
            if ($hash -notmatch '^[0-9a-f]{64}$') { throw 'Vendor checksum response did not contain a SHA-256.' }
            return $hash
        }
        $escaped = [regex]::Escape($match)
        $line = ($text -split "`n") | Where-Object { $_ -match "\s$escaped\s*$" -or $_ -match "\b$escaped\b" } | Select-Object -First 1
        if (-not $line) { throw "No checksum line for '$match' in $($Pin.Sha256Url)." }
        $hash = (($line.Trim() -split '\s+') | Select-Object -First 1).ToLowerInvariant()
        if ($hash -notmatch '^[0-9a-f]{64}$') { throw "Checksum line for '$match' did not contain a SHA-256." }
        return $hash
    }
    throw "Pin is missing both Sha256 and Sha256Url."
}

function Install-ZbArchivePin {
    <#
      Downloads Pin.Url into .tools\, verifies SHA-256 (literal or vendor
      checksum file), and renames a fully extracted payload into place.
      A complete existing install is reused; an incomplete one is quarantined.
    #>
    param([Parameter(Mandatory)][hashtable]$Pin)
    $paths = Get-ZbPaths
    $target = Join-Path $paths.Tools $Pin.DirName
    $probe = if ($Pin.ContainsKey('ProbePath')) { Join-Path $target $Pin.ProbePath } else { $target }
    if (Test-Path -LiteralPath $target) {
        if (Test-Path -LiteralPath $probe -PathType Leaf) { return $target }
        $quarantine = "$target.incomplete-$(Get-Date -Format 'yyyyMMddHHmmssfff')-$([guid]::NewGuid().ToString('N').Substring(0, 8))"
        Write-ZbLog -Level warn -Message "incomplete tool directory found; preserving it at $quarantine"
        Move-Item -LiteralPath $target -Destination $quarantine
    }

    New-Item -ItemType Directory -Force -Path $paths.Tools | Out-Null
    $fileName = Split-Path -Leaf ([Uri]$Pin.Url).AbsolutePath
    $archive = Join-Path $paths.Tools $fileName
    $temp = Join-Path $paths.Tools ("_extract-" + [guid]::NewGuid().ToString('N'))
    try {
        Write-ZbLog -Message "downloading $fileName"
        Invoke-WebRequest -UseBasicParsing -Uri $Pin.Url -OutFile $archive

        $expected = Get-ZbExpectedHash -Pin $Pin
        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $archive).Hash.ToLowerInvariant()
        if ($actual -ne $expected) {
            throw "Checksum mismatch for $fileName. Expected $expected, got $actual. Refusing to install."
        }
        Write-ZbLog -Level ok -Message 'checksum verified'

        Expand-Archive -LiteralPath $archive -DestinationPath $temp -Force
        Move-ZbExtractedArchive -ExtractedPath $temp -TargetPath $target -ProbePath $Pin.ProbePath
        $installedProbe = if ($Pin.ContainsKey('ProbePath')) { Join-Path $target $Pin.ProbePath } else { $target }
        if (-not (Test-Path -LiteralPath $installedProbe -PathType Leaf)) {
            throw "Extracted $fileName but expected tool is missing: $installedProbe"
        }
        return $target
    }
    finally {
        if (Test-Path -LiteralPath $archive) { Remove-Item -LiteralPath $archive -Force -ErrorAction SilentlyContinue }
        if (Test-Path -LiteralPath $temp) { Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue }
    }
}

function Move-ZbExtractedArchive {
    param(
        [Parameter(Mandatory)][string]$ExtractedPath,
        [Parameter(Mandatory)][string]$TargetPath,
        [string]$ProbePath
    )
    $entries = @(Get-ChildItem -LiteralPath $ExtractedPath -Force)
    $payload = $ExtractedPath
    if ($entries.Count -eq 1 -and $entries[0].PSIsContainer) {
        # Node, Go, and Temurin name their one top-level directory exactly like
        # our target. Move that directory itself; moving the extraction parent
        # would otherwise create target\target\... and hide the executable.
        $payload = $entries[0].FullName
    }
    if (-not [string]::IsNullOrWhiteSpace($ProbePath)) {
        $probe = Join-Path $payload $ProbePath
        if (-not (Test-Path -LiteralPath $probe -PathType Leaf)) {
            throw "Extracted payload is missing its expected tool before publication: $probe"
        }
    }
    Move-Item -LiteralPath $payload -Destination $TargetPath
}

function Test-ZbCommand {
    param([Parameter(Mandatory)][string]$Name)
    $null -ne (Get-Command $Name -ErrorAction SilentlyContinue)
}

function Test-ZbGoVersion {
    # Whether `go version` named Go 1.26 at the pinned patch or a later one.
    # Security fixes come in patch releases, so an older patch is not enough.
    param([string]$Reported, [Parameter(Mandatory)][string]$Pinned)
    if ($Pinned -notmatch '^go1\.26\.([0-9]+)$') { throw "Unexpected Go pin: $Pinned" }
    $patch = [int]$Matches[1]
    return ($Reported -match '\bgo1\.26\.([0-9]+)\b') -and ([int]$Matches[1] -ge $patch)
}

function Get-ZbGoVersion {
    # Asked from the repository, Go answers with the version it will build with:
    # go.work names the oldest one allowed, and an older Go fetches that itself
    # unless it is told not to. It says so on stderr, which is not a failure.
    param([Parameter(Mandatory)][string]$RepoRoot)
    $previousPreference = $ErrorActionPreference
    Push-Location -LiteralPath $RepoRoot
    try {
        $ErrorActionPreference = 'Continue'
        return ((& go version 2>&1) | Out-String).Trim()
    }
    finally {
        $ErrorActionPreference = $previousPreference
        Pop-Location
    }
}

function Assert-ZbGo {
    # The .tools pin first, then an acceptable system Go, else download the pin.
    param([switch]$DryRun)
    $paths = Get-ZbPaths
    $pins = Get-ZbPins
    $localGoBin = Join-Path $paths.Tools (Join-Path $pins.Go.DirName 'bin')
    if (Test-Path (Join-Path $localGoBin 'go.exe')) { Add-ZbToolPath $localGoBin }
    if (Test-ZbCommand 'go') {
        $v = Get-ZbGoVersion -RepoRoot $paths.RepoRoot
        if (Test-ZbGoVersion -Reported $v -Pinned $pins.Go.Version) { Write-ZbLog -Level ok -Message $v; return }
        Write-ZbLog -Level warn -Message "the Go found cannot build this version; $($pins.Go.Version) is needed"
    }
    if ($DryRun) { Write-ZbLog -Message '[dry-run] would fetch pinned Go'; return }
    $dir = Install-ZbArchivePin -Pin $pins.Go
    Add-ZbToolPath (Join-Path $dir 'bin')
    if (-not (Test-ZbCommand 'go')) { throw 'Go install failed - go not on PATH after extraction.' }
}

function Assert-ZbNode {
    param([switch]$DryRun)
    $paths = Get-ZbPaths
    $pins = Get-ZbPins
    $localNode = Join-Path $paths.Tools $pins.Node.DirName
    if (Test-Path (Join-Path $localNode 'node.exe')) {
        Add-ZbToolPath $localNode
        $v = (& node --version) 2>&1 | Out-String
        if ($v.Trim() -eq $pins.Node.Version) { Write-ZbLog -Level ok -Message "Node $($v.Trim()) (vendored)"; return }
        throw "Vendored Node at $localNode is not $($pins.Node.Version). Remove or repair that directory."
    }
    if (Test-ZbCommand 'node') {
        $v = (& node --version) 2>&1 | Out-String
        if ($v.Trim() -eq $pins.Node.Version) { Write-ZbLog -Level ok -Message "Node $($v.Trim())"; return }
    }
    if ($DryRun) { Write-ZbLog -Message '[dry-run] would fetch pinned Node'; return }
    $dir = Install-ZbArchivePin -Pin $pins.Node
    Add-ZbToolPath $dir
}

function Assert-ZbWails {
    param([switch]$DryRun)
    $paths = Get-ZbPaths
    $pins = Get-ZbPins
    $wails = Join-Path $paths.ToolsBin 'wails.exe'
    if (Test-Path -LiteralPath $wails) {
        Add-ZbToolPath $paths.ToolsBin
        $previousPreference = $ErrorActionPreference
        try {
            $ErrorActionPreference = 'Continue'
            $output = @(& $wails version 2>&1)
            $exitCode = $LASTEXITCODE
        }
        finally {
            $ErrorActionPreference = $previousPreference
        }
        $reported = if ($output.Count -gt 0) { [string]$output[0] } else { '' }
        if ($exitCode -eq 0 -and $reported.Trim() -eq $pins.Wails.Version) {
            Write-ZbLog -Level ok -Message "Wails $($pins.Wails.Version) (vendored)"
            return
        }
        Write-ZbLog -Level warn -Message "vendored Wails is not $($pins.Wails.Version); it will be replaced"
    }
    if ($DryRun) { Write-ZbLog -Message '[dry-run] would go install the pinned Wails CLI'; return }
    New-Item -ItemType Directory -Force -Path $paths.ToolsBin | Out-Null
    $env:GOBIN = $paths.ToolsBin
    & go install $pins.Wails.Module
    if ($LASTEXITCODE -ne 0 -or -not (Test-Path -LiteralPath $wails)) { throw 'Wails CLI install failed.' }
    Add-ZbToolPath $paths.ToolsBin
}

function Assert-ZbWebView2 {
    param([switch]$DryRun, [switch]$NonInteractive, [Nullable[bool]]$MachineWide = $null)
    # WebView2 Evergreen is detected via its client registry key (per-user or
    # machine). Windows 11 ships it, so this is usually a no-op.
    $keys = @(
        'HKCU:\Software\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
        'HKLM:\SOFTWARE\WOW6432Node\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}',
        'HKLM:\SOFTWARE\Microsoft\EdgeUpdate\Clients\{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}'
    )
    foreach ($k in $keys) {
        if (Test-Path $k) {
            $pv = (Get-ItemProperty -Path $k -ErrorAction SilentlyContinue).pv
            if ($pv) { Write-ZbLog -Level ok -Message "WebView2 Runtime $pv"; return }
        }
    }
    Write-ZbLog -Level warn -Message 'WebView2 Runtime not detected.'
    if ($DryRun) { Write-ZbLog -Message '[dry-run] would offer a per-user WebView2 install'; return }
    $go = Read-ZbChoice -Question 'Install the WebView2 Runtime now (per-user)?' -Default $true -NonInteractive:$NonInteractive
    if (-not $go) { throw 'WebView2 is required for the desktop app. Install it manually, then rerun the installer.' }
    if (Test-ZbCommand 'winget') {
        & winget install --id Microsoft.EdgeWebView2Runtime --scope user --accept-source-agreements --accept-package-agreements
        if ($LASTEXITCODE -eq 0) { Write-ZbLog -Level ok -Message 'WebView2 installed via winget'; return }
    }
    throw 'WebView2 installation did not complete. Install Evergreen Standalone from https://developer.microsoft.com/microsoft-edge/webview2/ and rerun the installer.'
}

# --- Repo / version helpers ------------------------------------------------

function Assert-ZbRepoClean {
    param([switch]$AllowDirty)
    $paths = Get-ZbPaths
    Push-Location $paths.RepoRoot
    try {
        $status = (& git status --porcelain) 2>&1 | Out-String
        if ($status.Trim()) {
            if ($AllowDirty) {
                Write-ZbLog -Level warn -Message 'working tree is dirty (-AllowDirty set):'
                $status.Trim().Split("`n") | ForEach-Object { Write-ZbLog -Level warn -Message "  $_" }
            }
            else {
                throw "Working tree is not clean. Commit/stash first, or pass -AllowDirty. Changes:`n$status"
            }
        }
    }
    finally { Pop-Location }
}

function Get-ZbVersionStamp {
    $paths = Get-ZbPaths
    Push-Location $paths.RepoRoot
    try {
        $commit = (& git rev-parse --short HEAD) 2>&1 | Out-String
        $date = (& git show -s --format=%ci HEAD) 2>&1 | Out-String
        [pscustomobject]@{ Commit = $commit.Trim(); Date = $date.Trim() }
    }
    finally { Pop-Location }
}

function Backup-ZbData {
    # Zip the entire data directory, including SQLite sidecars and hidden files.
    param(
        [string]$Reason = 'update',
        [string]$SourceDir,
        [string]$DestinationDir
    )
    $paths = Get-ZbPaths
    if ([string]::IsNullOrWhiteSpace($SourceDir)) { $SourceDir = $paths.DataDir }
    if ([string]::IsNullOrWhiteSpace($DestinationDir)) { $DestinationDir = $paths.LogDir }
    if (-not (Test-Path -LiteralPath $SourceDir)) {
        Write-ZbLog -Message 'no data directory yet - nothing to back up'
        return $null
    }
    New-Item -ItemType Directory -Force -Path $DestinationDir | Out-Null
    $stamp = Get-Date -Format 'yyyyMMdd-HHmmssfff'
    $zip = Join-Path $DestinationDir "zeitboard-data-$Reason-$stamp.zip"
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    [IO.Compression.ZipFile]::CreateFromDirectory(
        $SourceDir,
        $zip,
        [IO.Compression.CompressionLevel]::Optimal,
        $false
    )
    Write-ZbLog -Level ok -Message "data backed up: $zip"
    $zip
}
function Assert-ZbExecutableStopped {
    param(
        [Parameter(Mandatory)][string]$TargetPath,
        [string]$ProcessName = ([IO.Path]::GetFileNameWithoutExtension($TargetPath)),
        [string]$Message
    )
    $target = [IO.Path]::GetFullPath($TargetPath)
    $running = @(Get-Process -Name $ProcessName -ErrorAction SilentlyContinue | Where-Object {
        try { $_.Path -and ([IO.Path]::GetFullPath($_.Path) -eq $target) } catch { $false }
    })
    if ($running.Count -gt 0) {
        if ([string]::IsNullOrWhiteSpace($Message)) { $Message = "$ProcessName is still running from $TargetPath. Stop it and retry." }
        throw $Message
    }
}

function Assert-ZbAppStopped {
    param([Parameter(Mandatory)][string]$TargetPath)
    Assert-ZbExecutableStopped -TargetPath $TargetPath -ProcessName 'ZeitBoard' -Message 'ZeitBoard is still running (closing the window leaves it in the tray). Choose Quit from the tray icon, then run this command again.'
}

function Get-ZbCommandExecutable {
    param([Parameter(Mandatory)][string]$CommandLine)
    $trimmed = $CommandLine.Trim()
    if ($trimmed.StartsWith('"')) {
        $closingQuote = $trimmed.IndexOf('"', 1)
        if ($closingQuote -lt 2) { throw "Invalid quoted service command line: $CommandLine" }
        return $trimmed.Substring(1, $closingQuote - 1)
    }
    $match = [regex]::Match($trimmed, '^\S+')
    if (-not $match.Success) { throw 'Service command line does not contain an executable path.' }
    return $match.Value
}

function Get-ZbServiceExecutablePath {
    param([Parameter(Mandatory)][string]$ServiceName)
    $service = Get-CimInstance -ClassName Win32_Service -Filter "Name='$ServiceName'" -ErrorAction SilentlyContinue
    if (-not $service) { return $null }
    $rawPath = Get-ZbCommandExecutable -CommandLine ([string]$service.PathName)
    return [IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables($rawPath))
}

function Assert-ZbServiceOwned {
    param(
        [Parameter(Mandatory)][string]$ServiceName,
        [Parameter(Mandatory)][string]$ExpectedExecutable
    )
    $actual = Get-ZbServiceExecutablePath -ServiceName $ServiceName
    if ([string]::IsNullOrWhiteSpace($actual)) {
        throw "Could not determine the executable owned by service '$ServiceName'."
    }
    $expected = [IO.Path]::GetFullPath($ExpectedExecutable)
    if (-not [string]::Equals($actual, $expected, [StringComparison]::OrdinalIgnoreCase)) {
        throw "Refusing to modify service '$ServiceName': it runs '$actual', not the managed ZeitBoard daemon '$expected'."
    }
}

function Get-ZbOwnedFirewallRules {
    param(
        [Parameter(Mandatory)][AllowEmptyCollection()][string[]]$DisplayNames,
        [Parameter(Mandatory)][string]$ExpectedProgram
    )
    if ($DisplayNames.Count -eq 0) { return }
    $expected = [IO.Path]::GetFullPath($ExpectedProgram)
    $candidates = @($DisplayNames | Select-Object -Unique | ForEach-Object {
        Get-NetFirewallRule -DisplayName $_ -ErrorAction SilentlyContinue
    })
    foreach ($rule in $candidates) {
        $owned = $false
        try {
            $applicationFilters = @($rule | Get-NetFirewallApplicationFilter -ErrorAction Stop)
            foreach ($filter in $applicationFilters) {
                if ([string]::IsNullOrWhiteSpace([string]$filter.Program) -or [string]$filter.Program -eq 'Any') {
                    continue
                }
                $actual = [IO.Path]::GetFullPath([Environment]::ExpandEnvironmentVariables([string]$filter.Program))
                if ([string]::Equals($actual, $expected, [StringComparison]::OrdinalIgnoreCase)) {
                    $owned = $true
                    break
                }
            }
        }
        catch {
            Write-ZbLog -Level warn -Message "could not inspect firewall rule '$($rule.DisplayName)'; it was preserved: $($_.Exception.Message)"
            continue
        }
        if ($owned) {
            Write-Output $rule
        }
        else {
            Write-ZbLog -Level warn -Message "firewall rule '$($rule.DisplayName)' points to another program and was preserved"
        }
    }
}

function Assert-ZbSafeServerRoot {
    param([Parameter(Mandatory)][string]$Path)
    $full = [IO.Path]::GetFullPath($Path).TrimEnd('\')
    $driveRoot = [IO.Path]::GetPathRoot($full).TrimEnd('\')
    if ([string]::Equals($full, $driveRoot, [StringComparison]::OrdinalIgnoreCase)) {
        throw "InstallRoot cannot be a drive root because its ACL is replaced recursively: $full"
    }

    $windowsRoot = [IO.Path]::GetFullPath($env:WINDIR).TrimEnd('\')
    if ($full.StartsWith($windowsRoot + '\', [StringComparison]::OrdinalIgnoreCase) -or
        [string]::Equals($full, $windowsRoot, [StringComparison]::OrdinalIgnoreCase)) {
        throw "InstallRoot cannot be inside the Windows directory: $full"
    }

    $protected = @(
        $env:ProgramData,
        $env:USERPROFILE,
        $env:ProgramFiles,
        ${env:ProgramFiles(x86)},
        [Environment]::GetFolderPath('Desktop'),
        [Environment]::GetFolderPath('MyDocuments')
    )
    foreach ($candidate in $protected) {
        if ($candidate -and [string]::Equals($full, ([IO.Path]::GetFullPath($candidate)).TrimEnd('\'), [StringComparison]::OrdinalIgnoreCase)) {
            throw "InstallRoot must be a dedicated subdirectory, not $candidate"
        }
    }
    $personalRoots = @(
        [Environment]::GetFolderPath('Desktop'),
        [Environment]::GetFolderPath('MyDocuments'),
        (Join-Path $env:USERPROFILE 'Downloads')
    )
    foreach ($candidate in $personalRoots) {
        if (-not $candidate) { continue }
        $personalRoot = ([IO.Path]::GetFullPath($candidate)).TrimEnd('\')
        if ([string]::Equals($full, $personalRoot, [StringComparison]::OrdinalIgnoreCase) -or
            $full.StartsWith($personalRoot + '\', [StringComparison]::OrdinalIgnoreCase)) {
            throw "InstallRoot cannot be inside a personal files directory because its ACL is replaced recursively: $full"
        }
    }

    if (Test-Path -LiteralPath $full) {
        $rootItem = Get-Item -LiteralPath $full -Force -ErrorAction Stop
        if (($rootItem.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0) {
            throw "InstallRoot cannot be a reparse point because its ACL is replaced recursively: $full"
        }
        $nestedReparsePoints = @(Get-ChildItem -LiteralPath $full -Force -Recurse -ErrorAction Stop |
            Where-Object { ($_.Attributes -band [IO.FileAttributes]::ReparsePoint) -ne 0 })
        if ($nestedReparsePoints.Count -gt 0) {
            throw "InstallRoot cannot contain reparse points because its ACL is replaced recursively: $full"
        }

        $entries = @(Get-ChildItem -LiteralPath $full -Force)
        if ($entries.Count -gt 0) {
            $managed = (Test-Path -LiteralPath (Join-Path $full '.zeitboard-server-root')) -or
                (Test-Path -LiteralPath (Join-Path $full 'zeitboardd.exe')) -or
                ((Test-Path -LiteralPath (Join-Path $full 'secrets\data-key.txt')) -and
                    (Test-Path -LiteralPath (Join-Path $full 'secrets\enrollment-secret.txt')))
            $existingConfigPath = Join-Path $full 'config.json'
            if (-not $managed -and (Test-Path -LiteralPath $existingConfigPath)) {
                try {
                    $candidateConfig = Get-Content -Raw -LiteralPath $existingConfigPath | ConvertFrom-Json
                    $managed = $candidateConfig.listenAddress -and $candidateConfig.dataDir -and $candidateConfig.dataKeyFile -and $candidateConfig.enrollmentSecretFile
                }
                catch { $managed = $false }
            }
            if (-not $managed) {
                throw "InstallRoot is non-empty and does not look like a ZeitBoard server root; refusing recursive ACL replacement: $full"
            }
        }
    }
    return $full
}

function Get-ZbVersionText {
    # Components are recorded so a later validation can demand them even if a
    # publish was interrupted before their hash lines were written.
    param([string[]]$Components = @())
    $stamp = Get-ZbVersionStamp
    $text = "commit=$($stamp.Commit)`ndate=$($stamp.Date)"
    $normalized = @($Components | ForEach-Object { "$_".Trim().ToLowerInvariant() } | Where-Object { $_ })
    if ($normalized.Count -gt 0) { $text = "$text`ncomponents=$($normalized -join ',')" }
    $text
}

function Publish-ZbVerifiedFile {
    # Atomically publish one file after verifying its staged copy. The displaced
    # file is retained at BackupPath for coherent rollback.
    param(
        [Parameter(Mandatory)][string]$SourcePath,
        [Parameter(Mandatory)][string]$DestinationPath,
        [Parameter(Mandatory)][string]$BackupPath
    )
    if (-not (Test-Path -LiteralPath $SourcePath)) { throw "Build output missing: $SourcePath" }
    Assert-ZbExecutableStopped -TargetPath $DestinationPath
    $destinationDir = Split-Path -Parent $DestinationPath
    $backupDir = Split-Path -Parent $BackupPath
    New-Item -ItemType Directory -Force -Path $destinationDir | Out-Null
    New-Item -ItemType Directory -Force -Path $backupDir | Out-Null
    $stage = Join-Path $destinationDir ('.' + (Split-Path -Leaf $DestinationPath) + '.staging-' + [guid]::NewGuid().ToString('N'))
    $restoreStage = $null
    $failedPublished = $null
    $hadDestination = Test-Path -LiteralPath $DestinationPath
    $published = $false
    try {
        Copy-Item -LiteralPath $SourcePath -Destination $stage
        $sourceHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $SourcePath).Hash.ToLowerInvariant()
        $stageHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $stage).Hash.ToLowerInvariant()
        if ($sourceHash -ne $stageHash) { throw "Staged copy failed its SHA-256 check: $DestinationPath" }
        if ($hadDestination) {
            if (Test-Path -LiteralPath $BackupPath) { Remove-Item -LiteralPath $BackupPath -Force }
            [IO.File]::Replace($stage, $DestinationPath, $BackupPath, $true)
        }
        else {
            Move-Item -LiteralPath $stage -Destination $DestinationPath
        }
        $published = $true
        $installedHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $DestinationPath).Hash.ToLowerInvariant()
        if ($installedHash -ne $sourceHash) { throw "Published file failed its SHA-256 check: $DestinationPath" }
        Write-ZbLog -Level ok -Message "published $(Split-Path -Leaf $DestinationPath) SHA-256 $installedHash"
        return $installedHash
    }
    catch {
        $publishError = $_
        if ($published) {
            try {
                if ($hadDestination) {
                    if (-not (Test-Path -LiteralPath $BackupPath)) { throw "Publication backup is missing: $BackupPath" }
                    $restoreStage = Join-Path $destinationDir ('.restore-' + [guid]::NewGuid().ToString('N'))
                    $failedPublished = Join-Path $backupDir ('.failed-publication-' + [guid]::NewGuid().ToString('N'))
                    Copy-Item -LiteralPath $BackupPath -Destination $restoreStage
                    $backupHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $BackupPath).Hash.ToLowerInvariant()
                    $restoreHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $restoreStage).Hash.ToLowerInvariant()
                    if ($backupHash -ne $restoreHash) { throw 'The publication backup copy failed its SHA-256 check.' }
                    [IO.File]::Replace($restoreStage, $DestinationPath, $failedPublished, $true)
                    $restoreStage = $null
                    $restoredHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $DestinationPath).Hash.ToLowerInvariant()
                    if ($restoredHash -ne $backupHash) { throw 'The restored destination failed its SHA-256 check.' }
                }
                elseif (Test-Path -LiteralPath $DestinationPath) {
                    Remove-Item -LiteralPath $DestinationPath -Force -ErrorAction Stop
                }
            }
            catch {
                throw "File publication failed ($($publishError.Exception.Message)); restoring the prior destination also failed: $($_.Exception.Message)"
            }
        }
        throw $publishError
    }
    finally {
        foreach ($temporary in @($stage, $restoreStage, $failedPublished)) {
            if ($temporary -and (Test-Path -LiteralPath $temporary)) {
                Remove-Item -LiteralPath $temporary -Force -ErrorAction SilentlyContinue
            }
        }
    }
}

function Copy-ZbSnapshotFile {
    # Copy one artifact into a staged snapshot and prove the copy is byte-exact.
    # Used to build a rollback set before anything in the live install moves.
    param(
        [Parameter(Mandatory)][string]$SourcePath,
        [Parameter(Mandatory)][string]$DestinationPath
    )
    Copy-Item -LiteralPath $SourcePath -Destination $DestinationPath -Force
    $sourceHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $SourcePath).Hash.ToLowerInvariant()
    $copyHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $DestinationPath).Hash.ToLowerInvariant()
    if ($sourceHash -ne $copyHash) {
        throw "Rollback snapshot copy failed its SHA-256 check: $DestinationPath"
    }
    return $copyHash
}

function Assert-ZbChildPath {
    param(
        [Parameter(Mandatory)][string]$Root,
        [Parameter(Mandatory)][string]$Path
    )
    $rootFull = [IO.Path]::GetFullPath($Root).TrimEnd('\', '/')
    $pathFull = [IO.Path]::GetFullPath($Path).TrimEnd('\', '/')
    $prefix = $rootFull + [IO.Path]::DirectorySeparatorChar
    if (-not $pathFull.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase)) {
        throw "Path must stay below its managed root: $pathFull (root $rootFull)"
    }
    return $pathFull
}

function Remove-ZbDirectoryUnderRoot {
    param(
        [Parameter(Mandatory)][string]$Root,
        [Parameter(Mandatory)][string]$Path
    )
    $safePath = Assert-ZbChildPath -Root $Root -Path $Path
    if (Test-Path -LiteralPath $safePath) {
        Remove-Item -LiteralPath $safePath -Recurse -Force
    }
}

function Invoke-ZbInstallerFault {
    param([Parameter(Mandatory)][string]$Point)
    if ($script:ZbInstallerFaultPoint -and $script:ZbInstallerFaultPoint -ceq $Point) {
        throw "Injected installer fault at $Point."
    }
}

function Copy-ZbReleaseSnapshot {
    param(
        [Parameter(Mandatory)][string]$SourceDir,
        [Parameter(Mandatory)][string]$DestinationDir,
        [switch]$AllowInvalid
    )
    if (Test-Path -LiteralPath $DestinationDir) {
        throw "Snapshot destination already exists: $DestinationDir"
    }
    New-Item -ItemType Directory -Path $DestinationDir | Out-Null
    foreach ($name in @('ZeitBoard.exe', 'zeitboard-local-mcp.exe', 'zeitboard-mcp.exe', 'version.txt')) {
        $source = Join-Path $SourceDir $name
        if (Test-Path -LiteralPath $source -PathType Leaf) {
            Copy-ZbSnapshotFile -SourcePath $source -DestinationPath (Join-Path $DestinationDir $name) | Out-Null
        }
    }
    if (-not (Test-Path -LiteralPath (Join-Path $DestinationDir 'ZeitBoard.exe') -PathType Leaf)) {
        if (-not $AllowInvalid) { throw "Release snapshot has no desktop executable: $SourceDir" }
        return
    }
    if (-not $AllowInvalid -and -not (Test-ZbInstalledBuild -InstallDir $DestinationDir)) {
        throw "Release snapshot failed validation: $SourceDir"
    }
}

function Test-ZbReleaseMatchesSnapshot {
    param(
        [Parameter(Mandatory)][string]$SnapshotDir,
        [Parameter(Mandatory)][string]$InstallDir
    )
    foreach ($name in @('ZeitBoard.exe', 'zeitboard-local-mcp.exe', 'zeitboard-mcp.exe', 'version.txt')) {
        $snapshot = Join-Path $SnapshotDir $name
        $installed = Join-Path $InstallDir $name
        $hasSnapshot = Test-Path -LiteralPath $snapshot -PathType Leaf
        $hasInstalled = Test-Path -LiteralPath $installed -PathType Leaf
        if ($hasSnapshot -ne $hasInstalled) { return $false }
        if ($hasSnapshot) {
            $snapshotHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $snapshot).Hash
            $installedHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $installed).Hash
            if ($snapshotHash -cne $installedHash) { return $false }
        }
    }
    return $true
}

function Set-ZbCurrentReleaseFromSnapshot {
    param(
        [Parameter(Mandatory)][string]$SnapshotDir,
        [Parameter(Mandatory)][string]$InstallDir,
        [string]$FaultPrefix
    )
    $backupDir = Join-Path $InstallDir ('.release-backup-' + [guid]::NewGuid().ToString('N'))
    try {
        New-Item -ItemType Directory -Path $backupDir | Out-Null
        foreach ($name in @('ZeitBoard.exe', 'zeitboard-local-mcp.exe', 'zeitboard-mcp.exe', 'version.txt')) {
            $source = Join-Path $SnapshotDir $name
            $destination = Join-Path $InstallDir $name
            $backup = Join-Path $backupDir $name
            if (Test-Path -LiteralPath $source -PathType Leaf) {
                Publish-ZbVerifiedFile -SourcePath $source -DestinationPath $destination -BackupPath $backup | Out-Null
            }
            elseif (Test-Path -LiteralPath $destination -PathType Leaf) {
                Move-Item -LiteralPath $destination -Destination $backup
            }
            if ($FaultPrefix) {
                Invoke-ZbInstallerFault -Point "$FaultPrefix-$name"
            }
        }
    }
    finally {
        if (Test-Path -LiteralPath $backupDir) {
            Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $backupDir
        }
    }
}

function Repair-ZbPreviousReleaseSwitch {
    param([Parameter(Mandatory)][string]$InstallDir)
    $previousDir = Join-Path $InstallDir 'previous'
    $staged = @(Get-ChildItem -LiteralPath $InstallDir -Directory -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -like '.previous-staging-*' })
    $retired = @(Get-ChildItem -LiteralPath $InstallDir -Directory -Force -ErrorAction SilentlyContinue | Where-Object { $_.Name -like '.previous-retired-*' })

    if (Test-Path -LiteralPath $previousDir) {
        if (-not (Test-ZbInstalledBuild -InstallDir $previousDir)) {
            throw "The rollback directory exists but is not a coherent release: $previousDir"
        }
    }
    else {
        $validStaged = @($staged | Where-Object { Test-ZbInstalledBuild -InstallDir $_.FullName })
        $validRetired = @($retired | Where-Object { Test-ZbInstalledBuild -InstallDir $_.FullName })
        if ($validStaged.Count -eq 1) {
            Move-Item -LiteralPath $validStaged[0].FullName -Destination $previousDir
        }
        elseif ($validStaged.Count -gt 1) {
            throw 'Multiple valid staged rollback snapshots exist; refusing to choose one automatically.'
        }
        elseif ($validRetired.Count -eq 1) {
            Move-Item -LiteralPath $validRetired[0].FullName -Destination $previousDir
        }
        elseif ($validRetired.Count -gt 1) {
            throw 'Multiple valid retired rollback snapshots exist; refusing to choose one automatically.'
        }
        elseif ($staged.Count -gt 0 -or $retired.Count -gt 0) {
            throw 'Interrupted rollback snapshot switch has no valid recovery directory.'
        }
    }

    if (Test-Path -LiteralPath $previousDir) {
        foreach ($temporary in @($staged + $retired)) {
            if (Test-Path -LiteralPath $temporary.FullName) {
                Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $temporary.FullName
            }
        }
    }
}

function Save-ZbPreviousRelease {
    param([Parameter(Mandatory)][string]$InstallDir)
    if (-not (Test-ZbInstalledBuild -InstallDir $InstallDir -IgnorePendingMarker -IgnorePendingComponents)) {
        throw 'The currently installed release is not coherent enough to use as a rollback snapshot.'
    }
    $stageDir = Join-Path $InstallDir ('.previous-staging-' + [guid]::NewGuid().ToString('N'))
    Repair-ZbPreviousReleaseSwitch -InstallDir $InstallDir
    $previousDir = Join-Path $InstallDir 'previous'
    $retiredDir = Join-Path $InstallDir ('.previous-retired-' + [guid]::NewGuid().ToString('N'))
    $previousRetired = $false
    try {
        Copy-ZbReleaseSnapshot -SourceDir $InstallDir -DestinationDir $stageDir
        Invoke-ZbInstallerFault -Point 'previous-after-stage'
        if (Test-Path -LiteralPath $previousDir) {
            Move-Item -LiteralPath $previousDir -Destination $retiredDir
            $previousRetired = $true
        }
        Invoke-ZbInstallerFault -Point 'previous-after-retire'
        Move-Item -LiteralPath $stageDir -Destination $previousDir
        if (-not (Test-ZbInstalledBuild -InstallDir $previousDir)) {
            throw 'The switched rollback snapshot failed validation.'
        }
        if ($previousRetired -and (Test-Path -LiteralPath $retiredDir)) {
            Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $retiredDir
            $previousRetired = $false
        }
    }
    catch {
        if (-not (Test-Path -LiteralPath $previousDir) -and $previousRetired -and (Test-Path -LiteralPath $retiredDir)) {
            Move-Item -LiteralPath $retiredDir -Destination $previousDir
            $previousRetired = $false
        }
        throw
    }
    finally {
        if (Test-Path -LiteralPath $stageDir) {
            Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $stageDir
        }
        if ((Test-Path -LiteralPath $retiredDir) -and
            (Test-Path -LiteralPath $previousDir) -and
            (Test-ZbInstalledBuild -InstallDir $previousDir)) {
            Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $retiredDir
        }
    }
}

function Set-ZbInstalledArtifactHash {
    param(
        [Parameter(Mandatory)][string]$InstallDir,
        [Parameter(Mandatory)][ValidatePattern('^[a-z0-9-]+$')][string]$Key,
        [Parameter(Mandatory)][ValidatePattern('^[0-9a-fA-F]{64}$')][string]$Hash
    )
    $versionFile = Join-Path $InstallDir 'version.txt'
    if (-not (Test-Path -LiteralPath $versionFile)) { throw "Version metadata missing: $versionFile" }
    $prefix = "$Key="
    $lines = @(Get-Content -LiteralPath $versionFile | Where-Object { -not $_.StartsWith($prefix, [StringComparison]::OrdinalIgnoreCase) })
    $content = (($lines + ($prefix + $Hash.ToLowerInvariant())) -join "`n") + "`n"
    $stage = Join-Path $InstallDir ('.version-' + [guid]::NewGuid().ToString('N') + '.txt')
    $backup = Join-Path $InstallDir ('.version-backup-' + [guid]::NewGuid().ToString('N') + '.txt')
    try {
        Set-ZbUtf8File -Path $stage -Content $content
        [IO.File]::Replace($stage, $versionFile, $backup, $true)
    }
    finally {
        if (Test-Path -LiteralPath $stage) { Remove-Item -LiteralPath $stage -Force -ErrorAction SilentlyContinue }
        if (Test-Path -LiteralPath $backup) { Remove-Item -LiteralPath $backup -Force -ErrorAction SilentlyContinue }
    }
}

function Publish-ZbDesktopBuild {
    # Stage and hash the new executable, then atomically replace an existing
    # install while retaining the old executable as the rollback target.
    param(
        [Parameter(Mandatory)][string]$SourceExe,
        [Parameter(Mandatory)][string]$InstallDir,
        [Parameter(Mandatory)][string]$VersionText
    )
    if (-not (Test-Path -LiteralPath $SourceExe)) { throw "Build output missing: $SourceExe" }
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $installedExe = Join-Path $InstallDir 'ZeitBoard.exe'
    Assert-ZbAppStopped -TargetPath $installedExe

    $stageDir = Join-Path $InstallDir ('.staging-' + [guid]::NewGuid().ToString('N'))
    $installedMcp = Join-Path $InstallDir 'zeitboard-mcp.exe'
    $installedLocalMcp = Join-Path $InstallDir 'zeitboard-local-mcp.exe'
    if (Test-Path -LiteralPath $installedMcp) { Assert-ZbExecutableStopped -TargetPath $installedMcp }
    if (Test-Path -LiteralPath $installedLocalMcp) { Assert-ZbExecutableStopped -TargetPath $installedLocalMcp }
    $stageExe = Join-Path $stageDir 'ZeitBoard.exe'
    $versionFile = Join-Path $InstallDir 'version.txt'
    $hadInstalledExe = Test-Path -LiteralPath $installedExe
    $failedCurrentExe = Join-Path $InstallDir ('.failed-current-' + [guid]::NewGuid().ToString('N') + '.exe')
    $desktopReplaced = $false
    try {
        New-Item -ItemType Directory -Force -Path $stageDir | Out-Null
        Copy-Item -LiteralPath $SourceExe -Destination $stageExe
        $sourceHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $SourceExe).Hash.ToLowerInvariant()
        $stageHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $stageExe).Hash.ToLowerInvariant()
        if ($sourceHash -ne $stageHash) { throw 'Staged desktop binary failed its SHA-256 copy check.' }
        Set-ZbUtf8File -Path (Join-Path $stageDir 'version.txt') -Content "$VersionText`nsha256=$stageHash`n"

        if ($hadInstalledExe) {
            Save-ZbPreviousRelease -InstallDir $InstallDir
            [IO.File]::Replace($stageExe, $installedExe, $failedCurrentExe, $true)
            $desktopReplaced = $true
        }
        else {
            Move-Item -LiteralPath $stageExe -Destination $installedExe
            $desktopReplaced = $true
        }
        Invoke-ZbInstallerFault -Point 'publish-after-desktop'
        Move-Item -LiteralPath (Join-Path $stageDir 'version.txt') -Destination $versionFile -Force
        $installedHash = (Get-FileHash -Algorithm SHA256 -LiteralPath $installedExe).Hash.ToLowerInvariant()
        if ($installedHash -ne $stageHash) { throw 'Published desktop binary failed its SHA-256 verification.' }
        Write-ZbLog -Level ok -Message "installed SHA-256 $stageHash"
    }
    catch {
        $publishError = $_
        if ($desktopReplaced) {
            if ($hadInstalledExe -and (Test-Path -LiteralPath (Join-Path $InstallDir 'previous\ZeitBoard.exe'))) {
                try {
                    Restore-ZbPreviousBuild -InstallDir $InstallDir
                }
                catch {
                    throw "Desktop publication failed ($($publishError.Exception.Message)); restoring the previous build also failed: $($_.Exception.Message)"
                }
            }
            elseif (-not $hadInstalledExe) {
                Remove-Item -LiteralPath $installedExe -Force -ErrorAction SilentlyContinue
                Remove-Item -LiteralPath $versionFile -Force -ErrorAction SilentlyContinue
            }
        }
        throw $publishError
    }
    finally {
        if (Test-Path -LiteralPath $stageDir) {
            Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $stageDir
        }
        if (Test-Path -LiteralPath $failedCurrentExe) { Remove-Item -LiteralPath $failedCurrentExe -Force -ErrorAction SilentlyContinue }
    }
}

function Restore-ZbPreviousBuild {
    param([Parameter(Mandatory)][string]$InstallDir)
    $installedExe = Join-Path $InstallDir 'ZeitBoard.exe'
    $previousDir = Join-Path $InstallDir 'previous'
    Repair-ZbPreviousReleaseSwitch -InstallDir $InstallDir
    $installedMcp = Join-Path $InstallDir 'zeitboard-mcp.exe'
    $installedLocalMcp = Join-Path $InstallDir 'zeitboard-local-mcp.exe'
    if (-not (Test-ZbInstalledBuild -InstallDir $previousDir)) {
        throw "No complete, verified previous build is available at $previousDir."
    }
    Assert-ZbAppStopped -TargetPath $installedExe
    if (Test-Path -LiteralPath $installedMcp) { Assert-ZbExecutableStopped -TargetPath $installedMcp }
    if (Test-Path -LiteralPath $installedLocalMcp) { Assert-ZbExecutableStopped -TargetPath $installedLocalMcp }
    $stageDir = Join-Path $InstallDir ('.rollback-staging-' + [guid]::NewGuid().ToString('N'))
    $currentDir = Join-Path $InstallDir ('.rollback-current-' + [guid]::NewGuid().ToString('N'))
    $pendingMarker = Get-ZbPendingMarkerPath -InstallDir $InstallDir
    $hadPendingMarker = Test-Path -LiteralPath $pendingMarker -PathType Leaf
    $pendingMarkerContent = if ($hadPendingMarker) { Get-Content -Raw -LiteralPath $pendingMarker } else { $null }
    $preserveCurrentSnapshot = $false
    try {
        Copy-ZbReleaseSnapshot -SourceDir $previousDir -DestinationDir $stageDir
        Copy-ZbReleaseSnapshot -SourceDir $InstallDir -DestinationDir $currentDir -AllowInvalid
        $components = Get-ZbDeclaredComponents -InstallDir $stageDir
        if ($components.Count -eq 0) { $components = @('desktop') }
        Start-ZbPublishTransaction -InstallDir $InstallDir -Components $components | Out-Null
        try {
            Set-ZbCurrentReleaseFromSnapshot -SnapshotDir $stageDir -InstallDir $InstallDir -FaultPrefix 'restore-after'
            if (-not (Test-ZbInstalledBuild -InstallDir $InstallDir -IgnorePendingMarker)) {
                throw 'The restored release failed post-publication validation.'
            }
            Complete-ZbPublishTransaction -InstallDir $InstallDir
        }
        catch {
            $restoreError = $_
            $savedFault = $script:ZbInstallerFaultPoint
            $script:ZbInstallerFaultPoint = $null
            try {
                Set-ZbCurrentReleaseFromSnapshot -SnapshotDir $currentDir -InstallDir $InstallDir
                if (-not (Test-ZbReleaseMatchesSnapshot -SnapshotDir $currentDir -InstallDir $InstallDir)) {
                    throw 'The failed current release could not be restored byte-for-byte.'
                }
                if ($hadPendingMarker) {
                    Set-ZbUtf8File -Path $pendingMarker -Content $pendingMarkerContent
                }
                elseif (Test-Path -LiteralPath $pendingMarker) {
                    Remove-Item -LiteralPath $pendingMarker -Force
                }
            }
            catch {
                $preserveCurrentSnapshot = $true
                throw "Rollback failed ($($restoreError.Exception.Message)); restoring the displaced current release also failed: $($_.Exception.Message)"
            }
            finally {
                $script:ZbInstallerFaultPoint = $savedFault
            }
            throw $restoreError
        }
        Write-ZbLog -Level ok -Message 'restored the previous ZeitBoard build'
    }
    finally {
        if ($preserveCurrentSnapshot -and (Test-Path -LiteralPath $currentDir)) {
            Write-ZbLog -Level fail -Message "preserved displaced current release for manual recovery at $currentDir"
        }
        $cleanupDirs = @($stageDir)
        if (-not $preserveCurrentSnapshot) { $cleanupDirs += $currentDir }
        foreach ($temporary in $cleanupDirs) {
            if (Test-Path -LiteralPath $temporary) {
                Remove-ZbDirectoryUnderRoot -Root $InstallDir -Path $temporary
            }
        }
    }
}

function Get-ZbPendingMarkerPath {
    param([Parameter(Mandatory)][string]$InstallDir)
    Join-Path $InstallDir '.install-pending'
}

function Start-ZbPublishTransaction {
    # Mark the installation as mid-publication so an interruption between
    # artifacts can never be mistaken for a complete, coherent install. The
    # marker also records which components this release is required to contain,
    # so validation can demand them even before their hashes are recorded.
    param(
        [Parameter(Mandatory)][string]$InstallDir,
        [Parameter(Mandatory)][string[]]$Components
    )
    New-Item -ItemType Directory -Force -Path $InstallDir | Out-Null
    $normalized = @($Components | ForEach-Object { "$_".Trim().ToLowerInvariant() } | Where-Object { $_ })
    if ($normalized -notcontains 'desktop') { $normalized = @('desktop') + $normalized }
    $content = "started=$([DateTimeOffset]::UtcNow.ToString('o'))`ncomponents=$($normalized -join ',')`n"
    Set-ZbUtf8File -Path (Get-ZbPendingMarkerPath -InstallDir $InstallDir) -Content $content
    return $normalized
}

function Complete-ZbPublishTransaction {
    # Verify every published artifact, then clear the pending marker. The marker
    # is only ever removed after the whole release validates, so a crash at any
    # earlier point leaves the install detectably incomplete.
    param([Parameter(Mandatory)][string]$InstallDir)
    if (-not (Test-ZbInstalledBuild -InstallDir $InstallDir -IgnorePendingMarker)) {
        throw 'An installed artifact failed its SHA-256 verification.'
    }
    $marker = Get-ZbPendingMarkerPath -InstallDir $InstallDir
    if (Test-Path -LiteralPath $marker) { Remove-Item -LiteralPath $marker -Force }
}

function Get-ZbDeclaredComponents {
    # Components a release claims to contain, from version.txt (authoritative
    # once written) or the in-flight pending marker.
    param(
        [Parameter(Mandatory)][string]$InstallDir,
        [switch]$IgnorePendingMarker
    )
    $files = @((Join-Path $InstallDir 'version.txt'))
    if (-not $IgnorePendingMarker) { $files += Get-ZbPendingMarkerPath -InstallDir $InstallDir }
    foreach ($file in $files) {
        if (-not (Test-Path -LiteralPath $file)) { continue }
        $line = @(Get-Content -LiteralPath $file) | Where-Object { $_ -match '^components=' } | Select-Object -First 1
        if (-not $line) { continue }
        $value = $line.Substring(11).Trim()
        if (-not $value) { continue }
        return @($value -split ',' | ForEach-Object { $_.Trim().ToLowerInvariant() } | Where-Object { $_ })
    }
    return @()
}

function Test-ZbInstalledBuild {
    param(
        [Parameter(Mandatory)][string]$InstallDir,
        [switch]$IgnorePendingMarker,
        [switch]$IgnorePendingComponents
    )
    $exe = Join-Path $InstallDir 'ZeitBoard.exe'
    $mcp = Join-Path $InstallDir 'zeitboard-mcp.exe'
    $localMcp = Join-Path $InstallDir 'zeitboard-local-mcp.exe'
    $version = Join-Path $InstallDir 'version.txt'
    # An install still inside a publish transaction is incomplete by definition.
    if (-not $IgnorePendingMarker) {
        if (Test-Path -LiteralPath (Get-ZbPendingMarkerPath -InstallDir $InstallDir)) { return $false }
    }
    if (-not (Test-Path -LiteralPath $exe)) { return $false }
    # Declared components must be present even if their hash lines were never
    # reached, which is what makes a half-published release fail closed.
    $declared = Get-ZbDeclaredComponents -InstallDir $InstallDir -IgnorePendingMarker:$IgnorePendingComponents
    if ($declared -contains 'local-mcp' -and -not (Test-Path -LiteralPath $localMcp)) { return $false }
    if ($declared -contains 'mcp' -and -not (Test-Path -LiteralPath $mcp)) { return $false }
    if (-not (Test-Path -LiteralPath $version)) { return $true } # Legacy install.
    $lines = @(Get-Content -LiteralPath $version)
    $componentLine = $lines | Where-Object { $_ -match '^components=' } | Select-Object -First 1
    if ($componentLine -and ($declared -notcontains 'desktop' -or $declared -notcontains 'local-mcp')) {
        return $false
    }
    $hashLine = $lines | Where-Object { $_ -match '^sha256=' } | Select-Object -First 1
    if (-not $hashLine) {
        $contentLines = @($lines | Where-Object { -not [string]::IsNullOrWhiteSpace($_) })
        $isLegacyStamp = $contentLines.Count -eq 1 -and
            $contentLines[0] -match '^[0-9a-fA-F]{7,40}\s{2}\d{4}-\d{2}-\d{2}\s'
        if (-not $isLegacyStamp) { return $false }
    }
    if ($hashLine) {
        $expected = $hashLine.Substring(7).Trim().ToLowerInvariant()
        if ($expected -notmatch '^[0-9a-f]{64}$') { return $false }
        $actual = (Get-FileHash -Algorithm SHA256 -LiteralPath $exe).Hash.ToLowerInvariant()
        if ($expected -ne $actual) { return $false }
    }
    # A declared component whose hash was never recorded is a half-published
    # release: the file on disk may be a stale copy from the prior install.
    $mcpHashLine = $lines | Where-Object { $_ -match '^mcp-sha256=' } | Select-Object -First 1
    if ($declared -contains 'mcp' -and -not $mcpHashLine) { return $false }
    if ($mcpHashLine) {
        if (-not (Test-Path -LiteralPath $mcp)) { return $false }
        $expectedMcp = $mcpHashLine.Substring(11).Trim().ToLowerInvariant()
        if ($expectedMcp -notmatch '^[0-9a-f]{64}$') { return $false }
        $actualMcp = (Get-FileHash -Algorithm SHA256 -LiteralPath $mcp).Hash.ToLowerInvariant()
        if ($expectedMcp -ne $actualMcp) { return $false }
    }
    $localMcpHashLine = $lines | Where-Object { $_ -match '^local-mcp-sha256=' } | Select-Object -First 1
    if ($declared -contains 'local-mcp' -and -not $localMcpHashLine) { return $false }
    if ($localMcpHashLine) {
        if (-not (Test-Path -LiteralPath $localMcp)) { return $false }
        $expectedLocalMcp = $localMcpHashLine.Substring(17).Trim().ToLowerInvariant()
        if ($expectedLocalMcp -notmatch '^[0-9a-f]{64}$') { return $false }
        $actualLocalMcp = (Get-FileHash -Algorithm SHA256 -LiteralPath $localMcp).Hash.ToLowerInvariant()
        if ($expectedLocalMcp -ne $actualLocalMcp) { return $false }
    }
    return $true
}

# --- Shortcuts / startup ---------------------------------------------------

function New-ZbShortcut {
    param(
        [Parameter(Mandatory)][string]$LinkPath,
        [Parameter(Mandatory)][string]$TargetPath,
        [string]$Description = 'ZeitBoard'
    )
    New-Item -ItemType Directory -Force -Path (Split-Path -Parent $LinkPath) | Out-Null
    $shell = New-Object -ComObject WScript.Shell
    $lnk = $null
    try {
        if (Test-Path -LiteralPath $LinkPath) {
            try {
                $existing = $shell.CreateShortcut($LinkPath)
                try { $actual = [IO.Path]::GetFullPath([string]$existing.TargetPath) }
                finally { [Runtime.InteropServices.Marshal]::ReleaseComObject($existing) | Out-Null }
                $expected = [IO.Path]::GetFullPath($TargetPath)
                if (-not [string]::Equals($actual, $expected, [StringComparison]::OrdinalIgnoreCase)) {
                    Write-ZbLog -Level warn -Message "shortcut points to '$actual' and was preserved: $LinkPath"
                    return
                }
            }
            catch {
                Write-ZbLog -Level warn -Message "existing shortcut could not be verified and was preserved: $LinkPath"
                return
            }
        }
        $lnk = $shell.CreateShortcut($LinkPath)
        $lnk.TargetPath = $TargetPath
        $lnk.WorkingDirectory = Split-Path -Parent $TargetPath
        $lnk.Description = $Description
        $lnk.Save()
        Write-ZbLog -Level ok -Message "shortcut: $LinkPath"
    }
    finally {
        if ($lnk) { [Runtime.InteropServices.Marshal]::ReleaseComObject($lnk) | Out-Null }
        [Runtime.InteropServices.Marshal]::ReleaseComObject($shell) | Out-Null
    }
}

function Remove-ZbShortcutIfOwned {
    param(
        [Parameter(Mandatory)][string]$LinkPath,
        [Parameter(Mandatory)][string]$ExpectedTarget
    )
    if (-not (Test-Path -LiteralPath $LinkPath)) { return }
    $shell = $null
    $link = $null
    try {
        $shell = New-Object -ComObject WScript.Shell
        $link = $shell.CreateShortcut($LinkPath)
        $actual = [IO.Path]::GetFullPath([string]$link.TargetPath)
        $expected = [IO.Path]::GetFullPath($ExpectedTarget)
        if (-not [string]::Equals($actual, $expected, [StringComparison]::OrdinalIgnoreCase)) {
            Write-ZbLog -Level warn -Message "shortcut points to '$actual' and was preserved: $LinkPath"
            return
        }
        Remove-Item -LiteralPath $LinkPath -Force
        Write-ZbLog -Level ok -Message "removed $LinkPath"
    }
    finally {
        if ($link) { [Runtime.InteropServices.Marshal]::ReleaseComObject($link) | Out-Null }
        if ($shell) { [Runtime.InteropServices.Marshal]::ReleaseComObject($shell) | Out-Null }
    }
}

function Set-ZbStartupEntry {
    # One current command shared with the app: quoted executable, optionally
    # --background. Installer startup always chooses the tray; the app also
    # supports an explicitly visible login launch. Tests use a non-startup key.
    param(
        [Parameter(Mandatory)][string]$TargetPath,
        [bool]$Enabled = $true,
        [string]$RunKey = 'HKCU:\Software\Microsoft\Windows\CurrentVersion\Run'
    )
    $entryName = 'ZeitBoard'
    $visibleCommand = "`"$TargetPath`""
    $backgroundCommand = "$visibleCommand --background"
    if ($Enabled -and ((-not [IO.Path]::IsPathRooted($TargetPath)) -or
            $TargetPath -match '["\r\n\x00]' -or
            (-not $TargetPath.EndsWith('.exe', [StringComparison]::OrdinalIgnoreCase)) -or
            $backgroundCommand.Length -gt 260)) {
        throw 'Windows login startup requires a quoted absolute executable path within its 260-character command limit.'
    }
    if (-not (Test-Path -LiteralPath $RunKey)) {
        if (-not $Enabled) { return }
        New-Item -Path $RunKey -Force | Out-Null
    }
    $properties = Get-ItemProperty -LiteralPath $RunKey -Name $entryName -ErrorAction SilentlyContinue
    if ($properties) {
        $current = [string]$properties.$entryName
        $owned = [string]::Equals($current, $visibleCommand, [StringComparison]::OrdinalIgnoreCase) -or
            [string]::Equals($current, $backgroundCommand, [StringComparison]::OrdinalIgnoreCase)
        if (-not $owned) {
            Write-ZbLog -Level warn -Message 'startup entry named ZeitBoard points elsewhere and was preserved'
            return
        }
    }
    if ($Enabled) {
        Set-ItemProperty -LiteralPath $RunKey -Name $entryName -Value $backgroundCommand -Force
        Write-ZbLog -Level ok -Message 'startup launch registered to tray (HKCU Run)'
    }
    elseif ($properties) {
        Remove-ItemProperty -LiteralPath $RunKey -Name $entryName -Force
        Write-ZbLog -Level ok -Message 'startup launch disabled'
    }
}

# --- Banners (ASCII-only for legacy consoles) ------------------------------

function Show-ZbBanner {
    $lines = @(
        '=================================================================',
        '  ZZZZZ EEEEE IIIII TTTTT BBBB   OOO   AAA  RRRR  DDDD',
        '     Z  E       I     T   B   B O   O A   A R   R D   D',
        '    Z   EEEE    I     T   BBBB  O   O AAAAA RRRR  D   D',
        '   Z    E       I     T   B   B O   O A   A R  R  D   D',
        '  ZZZZZ EEEEE IIIII   T   BBBB   OOO  A   A R   R DDDD',
        '              a planner for free-running rhythms',
        '================================================================='
    )
    Write-Host ''
    $lines | ForEach-Object { Write-Host $_ -ForegroundColor Cyan }
    Write-Host ''
}

function Show-ZbFinale {
    param([ValidateSet('install', 'update', 'android', 'server', 'uninstall')][string]$Kind = 'install')
    $marquee = @{
        install   = '~ your rhythm, your clock ~'
        update    = '~ up to date! ~'
        android   = '~ APK READY ~'
        server    = '~ server ready ~'
        uninstall = '~ removed ~'
    }
    Write-Host ''
    Write-Host '        .   *        .       *          .        *' -ForegroundColor DarkYellow
    Write-Host '   *        .   ________________   .          .' -ForegroundColor DarkYellow
    Write-Host '       .       /                \        *' -ForegroundColor Yellow
    Write-Host '  ------------|  Z E I T B O A R D  |------------------' -ForegroundColor Yellow
    Write-Host "               \___ $($Kind)! ___/" -ForegroundColor Yellow
    Write-Host "        (  -_-) zzZ   $($marquee[$Kind])  (^-^ )" -ForegroundColor Green
    Write-Host '   .        *        .        *       .        *      .' -ForegroundColor DarkYellow
    if ($Kind -eq 'install' -or $Kind -eq 'update') {
        Write-Host '   Every day is a little longer. Now your planner knows it.' -ForegroundColor Green
    }
    Write-Host '=================================================================' -ForegroundColor Cyan
}
