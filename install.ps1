# Installs cmshell on Windows. In PowerShell:
#
#   irm https://raw.githubusercontent.com/abhishekkumar236/CMShell/main/install.ps1 | iex
#
# Downloads the latest release, checks its checksum, puts cmshell.exe in
# %LOCALAPPDATA%\Programs\cmshell and adds that folder to your PATH. Run it again to update.
# Needs no administrator rights.

function Install-Cmshell {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue' # Windows PowerShell 5.1 downloads far slower with a progress bar
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $release = 'https://github.com/abhishekkumar236/CMShell/releases/latest/download'
    $dir = Join-Path $env:LOCALAPPDATA 'Programs\cmshell'

    # A 32-bit PowerShell on 64-bit Windows reports x86; the real CPU is in PROCESSOR_ARCHITEW6432.
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    switch ($cpu) {
        'AMD64' { $arch = 'amd64' }
        'ARM64' { $arch = 'arm64' }
        default { throw "cmshell has no Windows build for a $cpu processor." }
    }
    $name = "cmshell_windows_$arch.zip"

    $tmp = Join-Path ([IO.Path]::GetTempPath()) ('cmshell-' + [guid]::NewGuid())
    New-Item -ItemType Directory -Path $tmp | Out-Null
    try {
        Write-Host "Downloading $name ..."
        Invoke-WebRequest -UseBasicParsing -Uri "$release/$name" -OutFile (Join-Path $tmp $name)
        Invoke-WebRequest -UseBasicParsing -Uri "$release/checksums.txt" -OutFile (Join-Path $tmp 'checksums.txt')

        # checksums.txt has one "<sha256>  <file name>" line per file.
        $want = $null
        foreach ($line in Get-Content (Join-Path $tmp 'checksums.txt')) {
            if ($line -match "^([0-9a-f]{64})  $([regex]::Escape($name))$") { $want = $Matches[1]; break }
        }
        $got = (Get-FileHash (Join-Path $tmp $name) -Algorithm SHA256).Hash.ToLower()
        if (-not $want -or $want -ne $got) {
            throw "The download of $name does not match its checksum. Nothing was installed."
        }

        Expand-Archive -Path (Join-Path $tmp $name) -DestinationPath (Join-Path $tmp 'files') -Force
        New-Item -ItemType Directory -Path $dir -Force | Out-Null
        try {
            Copy-Item (Join-Path $tmp 'files\cmshell.exe') (Join-Path $dir 'cmshell.exe') -Force
        } catch {
            throw "Could not replace $dir\cmshell.exe. If cmshell is open, close it and run the installer again."
        }
    } finally {
        Remove-Item -Recurse -Force $tmp -ErrorAction SilentlyContinue
    }

    Add-CmshellToPath $dir
    Write-Host ''
    Write-Host "Installed: $(& (Join-Path $dir 'cmshell.exe') --version)"
    Write-Host 'Try it:    cmshell notes.txt'
}

# Adds $dir to the user's PATH once. The registry is read and written directly so entries
# such as %USERPROFILE%\bin stay as they are instead of being expanded.
function Add-CmshellToPath($dir) {
    $key = [Microsoft.Win32.Registry]::CurrentUser.OpenSubKey('Environment', $true)
    try {
        $path = [string]$key.GetValue('Path', '', [Microsoft.Win32.RegistryValueOptions]::DoNotExpandEnvironmentNames)
        $parts = $path -split ';' | Where-Object { $_ }
        if ($parts | Where-Object { $_.TrimEnd('\') -ieq $dir }) { return }
        $key.SetValue('Path', (($parts + $dir) -join ';'), [Microsoft.Win32.RegistryValueKind]::ExpandString)
    } finally {
        $key.Close()
    }
    # Setting any variable through .NET tells open programs (Explorer, new terminals) that the
    # environment changed; this one is removed straight away.
    [Environment]::SetEnvironmentVariable('CMSHELL_INSTALL', '1', 'User')
    [Environment]::SetEnvironmentVariable('CMSHELL_INSTALL', $null, 'User')
    $env:Path = "$env:Path;$dir" # this window too, so cmshell works right away
    Write-Host "Added $dir to your PATH."
}

Install-Cmshell
