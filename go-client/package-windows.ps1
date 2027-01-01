# Package a previously built Windows client. Never copy a live installation directory.
[CmdletBinding()]
param(
    [string]$Binary = (Join-Path $PSScriptRoot 'build/bin/go-client.exe'),
    [string]$OutDir,
    [switch]$Installer,
    [string]$IsccPath
)
Set-StrictMode -Version Latest
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.IO.Compression.FileSystem
Add-Type -AssemblyName System.IO.Compression

if ($Installer) {
    if (!$IsccPath) {
        $IsccPath = @(
            (Get-Command ISCC.exe -CommandType Application -ErrorAction SilentlyContinue | Select-Object -First 1 -ExpandProperty Source)
            "$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe"
            "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe"
        ) | Where-Object { $_ -and (Test-Path -LiteralPath $_ -PathType Leaf) } | Select-Object -First 1
    }
    if (!$IsccPath) { throw 'Install Inno Setup 6 or pass -IsccPath.' }
    $IsccPath = (Get-Item -LiteralPath $IsccPath).FullName
}

$version = (Get-Content -Raw -Encoding utf8 -LiteralPath "$PSScriptRoot/wails.json" | ConvertFrom-Json).info.productVersion
$app = Get-Item -LiteralPath $Binary
if ($version -notmatch '^\d+\.\d+\.\d+$' -or $app.VersionInfo.ProductName -ne 'GGDesk' -or
    $app.VersionInfo.ProductVersion -ne $version -or $app.VersionInfo.FileVersion -ne $version -or
    !(Select-String -LiteralPath "$PSScriptRoot/app.go" -SimpleMatch ('const appVersion = "' + $version + '"') -Quiet)) {
    throw 'Mismatch: app.go, wails.json and the Windows executable must be from the same version.'
}
if (!$OutDir) { $OutDir = "$PSScriptRoot/build/bin/release-$version" }
if (Test-Path -LiteralPath $OutDir) { throw 'Choose a new output directory.' }

$files = [ordered]@{
    'GGDeskGo.exe' = $app.FullName
    'LICENSE' = "$PSScriptRoot/../LICENSE"
    'START-HERE.md' = "$PSScriptRoot/START-HERE.md"
    'plugins/catalog.json' = "$PSScriptRoot/plugins/catalog.json"
    'plugins/manifest.schema.json' = "$PSScriptRoot/plugins/manifest.schema.json"
    'plugins/README.md' = "$PSScriptRoot/plugins/README.md"
    'plugins/examples/demo.reference-1.0.0.ggplugin' = "$PSScriptRoot/plugins/examples/demo.reference-1.0.0.ggplugin"
    'plugins/examples/demo.study-1.0.0.ggplugin' = "$PSScriptRoot/plugins/examples/demo.study-1.0.0.ggplugin"
}
$catalog = Get-Content -LiteralPath $files['plugins/catalog.json'] -Encoding utf8 -Raw | ConvertFrom-Json
foreach ($plugin in $catalog) {
    if ($plugin.id -notmatch '^[a-z][a-z0-9-]*(\.[a-z][a-z0-9-]*)+$' -or $plugin.version -notmatch '^\d+\.\d+\.\d+$') {
        throw 'Invalid package name'
    }
    $name = 'plugins/packages/{0}-{1}.ggplugin' -f $plugin.id, $plugin.version
    $file = Get-Item -LiteralPath (Join-Path $PSScriptRoot $name)
    if ($file.Length -ne $plugin.size -or (Get-FileHash -LiteralPath $file.FullName).Hash -ne $plugin.sha256) {
        throw "Invalid package: $name"
    }
    $files.Add($name, $file.FullName)
}

$dir = (New-Item -ItemType Directory -Path $OutDir).FullName
$exe = Join-Path $dir 'GGDeskGo.exe'
Copy-Item -LiteralPath $app.FullName -Destination $exe
$sha = (Get-FileHash -LiteralPath $app.FullName).Hash.ToLowerInvariant()
if ((Get-FileHash -LiteralPath $exe).Hash -ne $sha) { throw 'Copy failed' }
Set-Content -LiteralPath "$exe.sha256" -Encoding ascii -Value "$sha  GGDeskGo.exe"
$files.Add('GGDeskGo.exe.sha256', "$exe.sha256")
$files.Add('config/config.ini', $null)

$zip = Join-Path $dir "GGDesk-$version-windows-amd64.zip"
$archive = [IO.Compression.ZipFile]::Open($zip, [IO.Compression.ZipArchiveMode]::Create)
try {
    foreach ($name in $files.Keys) {
        if ($name -eq 'config/config.ini') {
            $writer = [IO.StreamWriter]::new($archive.CreateEntry($name).Open())
            try { $writer.WriteLine('[Settings]') } finally { $writer.Dispose() }
        } else {
            [void][IO.Compression.ZipFileExtensions]::CreateEntryFromFile($archive, $files[$name], $name)
        }
    }
} finally { $archive.Dispose() }

$archive = [IO.Compression.ZipFile]::OpenRead($zip)
try {
    if ($archive.Entries.Count -ne $files.Count) { throw 'Unexpected ZIP contents' }
    foreach ($name in $files.Keys) {
        $stream = $archive.GetEntry($name).Open()
        try {
            if ($name -eq 'config/config.ini') {
                $reader = [IO.StreamReader]::new($stream)
                try { if ($reader.ReadToEnd().Trim() -ne '[Settings]') { throw 'Nonempty settings' } }
                finally { $reader.Dispose() }
            } elseif ((Get-FileHash -InputStream $stream).Hash -ne (Get-FileHash -LiteralPath $files[$name]).Hash) {
                throw "Corrupt archive entry: $name"
            }
        } finally { $stream.Dispose() }
    }
} finally { $archive.Dispose() }
$zipHash = (Get-FileHash -LiteralPath $zip).Hash.ToLowerInvariant()
Set-Content -LiteralPath "$zip.sha256" -Encoding ascii -Value "$zipHash  $([IO.Path]::GetFileName($zip))"
"GGDesk $version | $($catalog.Count) packages | $($files.Count) ZIP entries verified"
"EXE: $exe $sha"
"ZIP: $zip $zipHash"

if ($Installer) {
    & $IsccPath "/DAppVersion=$version" "/DReleaseDir=$dir" "$PSScriptRoot/build/windows/installer/ggdesk.iss"
    if ($LASTEXITCODE -ne 0) { throw "Setup compiler failed: $LASTEXITCODE" }
    $setup = Join-Path $dir "GGDesk-$version-windows-amd64-setup.exe"
    $setupHash = (Get-FileHash -LiteralPath $setup).Hash.ToLowerInvariant()
    Set-Content -LiteralPath "$setup.sha256" -Encoding ascii -Value "$setupHash  $([IO.Path]::GetFileName($setup))"
    "SETUP: $setup $setupHash"
}
