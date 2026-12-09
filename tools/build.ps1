<#
.SYNOPSIS
Builds govax for Windows: tools/build's counterpart in PowerShell.

.DESCRIPTION
Builds cmd/govax into govax.exe with its version number (from
cmd/govax/tools/buildver.txt) and the build's UTC time injected, so that
"govax --version" and the VMS version string report the build.

As tools/build does, it first runs "go generate ./..." and then
"go run ./internal/embedzip/gen", which writes a compressed copy of each
package's embedded files (embed.zip, never committed), and it builds with
the govax_zip tag, which embeds those copies instead of the files
themselves. The binary is stripped of its symbol table and DWARF debugging
information (-ldflags "-s -w") and built with -trimpath, which keeps this
machine's directory names out of it. A panic's traceback and --cpu-profile
still name functions and lines: they use Go's own tables, which stay.

It runs from any directory, and always builds the repository it lives in.
With PowerShell 7 (pwsh) on macOS or Linux it cross-builds a Windows
govax.exe.

.PARAMETER Increment
Adds one to the build number in buildver.txt before building (-i).

.PARAMETER Symbols
Keeps the symbol table and debugging information, for a debugger such as
dlv (-g). The binary is then about 40% larger.

.PARAMETER Arch
The Windows architecture to build for, amd64 or arm64. The default is the
architecture Go reports for this machine ("go env GOARCH").

.PARAMETER Output
The file to write, relative to the current directory. The default is
govax.exe in the repository's root.

.PARAMETER NoGenerate
Skips "go generate ./...", which rebuilds the committed RTL images and
libraries (they are already current in a clean checkout). The embedded
files' archives are still written.

.EXAMPLE
tools\build.ps1

.EXAMPLE
tools\build.ps1 -i -Arch arm64
#>

# No [CmdletBinding()]: that would add PowerShell's common parameters
# (-Debug, -Verbose, ...), which this script's own short names would clash
# with.
param(
    [Alias('i')]
    [switch]$Increment,

    [Alias('g')]
    [switch]$Symbols,

    [ValidateSet('', 'amd64', 'arm64')]
    [string]$Arch = '',

    [Alias('o')]
    [string]$Output = '',

    [switch]$NoGenerate,

    [Alias('h')]
    [switch]$Help
)

$ErrorActionPreference = 'Stop'

if ($Help) {
    Get-Help $PSCommandPath -Detailed
    exit 0
}

# Invoke-Go runs the go command with the arguments given and stops the
# script if it fails. A native program's failure doesn't raise a
# PowerShell error by itself; its exit status is in $LASTEXITCODE.
function Invoke-Go {
    param([string[]]$GoArgs)

    Write-Host "go $($GoArgs -join ' ')"
    & go @GoArgs
    if ($LASTEXITCODE -ne 0) {
        throw "go $($GoArgs[0]) failed (exit status $LASTEXITCODE)"
    }
}

if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'The go command is not on the PATH. Install Go 1.26 or later from https://go.dev.'
}

# The repository's root is this script's directory's parent (tools\..).
$root = Split-Path -Parent $PSScriptRoot

# Resolve -Output against the directory the script was run from, before
# moving to the root. Path.Combine keeps an absolute -Output as it is.
if ($Output -eq '') {
    $outFile = Join-Path $root 'govax.exe'
} else {
    $outFile = [System.IO.Path]::Combine((Get-Location).ProviderPath, $Output)
}

if ($Arch -eq '') {
    $Arch = (& go env GOARCH).Trim()
}

$verFile = Join-Path $root 'cmd/govax/tools/buildver.txt'
if (-not (Test-Path $verFile)) {
    throw "Missing $verFile"
}

# The version is MAJOR.MINOR-BUILD, e.g. 1.2-1496.
$version = (Get-Content -Raw $verFile).Trim()

if ($Increment) {
    $parts = $version -split '-'
    $version = '{0}-{1}' -f $parts[0], ([int]$parts[1] + 1)

    # WriteAllText writes UTF-8 with no byte order mark, and "`n" keeps the
    # file's Unix line ending, so git sees only the number change.
    [System.IO.File]::WriteAllText($verFile, "$version`n")
}

$buildTime = [DateTime]::UtcNow.ToString('yyyyMMddHHmmss')

Push-Location $root
try {
    # A checkout with Windows line endings (git's core.autocrlf) gives
    # govax's text files CR LF, which go generate's compilers reject
    # (%FORT-E-BADCHAR) and which would be built into the executable. The
    # repository's .gitattributes prevents it in a clone made since it was
    # added; an older clone may still have them.
    $probe = [System.IO.File]::ReadAllText((Join-Path $root 'internal/bootdata/files/console.dcl'))
    if ($probe.Contains("`r`n")) {
        Write-Warning ('This checkout has Windows (CR LF) line endings, and the build will fail. ' +
            'Clone the repository again: its .gitattributes keeps the files as they are committed.')
    }

    Write-Host "Build govax $version on windows $Arch -> $outFile"

    # The generators run on this machine, so GOOS and GOARCH are set only
    # for the build itself, below.
    if (-not $NoGenerate) {
        Invoke-Go @('generate', './...')
    }
    Invoke-Go @('run', './internal/embedzip/gen')

    $ldflags = "-X main.BuildVersion=$version -X main.BuildTime=$buildTime"
    $buildArgs = @('build', '-tags', 'govax_zip')
    if (-not $Symbols) {
        $ldflags = "-s -w $ldflags"
        $buildArgs += '-trimpath'
    }
    # One argument, "-ldflags=...": PowerShell quotes it for the spaces.
    $buildArgs += @("-ldflags=$ldflags", '-o', $outFile, './cmd/govax')

    $oldOS = $env:GOOS
    $oldArch = $env:GOARCH
    try {
        $env:GOOS = 'windows'
        $env:GOARCH = $Arch
        Invoke-Go $buildArgs
    } finally {
        $env:GOOS = $oldOS
        $env:GOARCH = $oldArch
    }

    $size = (Get-Item $outFile).Length
    Write-Host ('Wrote {0} ({1:N1} MB)' -f $outFile, ($size / 1MB))
} finally {
    Pop-Location
}
