param([string]$OutputDirectory = 'dist')

$ErrorActionPreference = 'Stop'
$previousArch = $env:GOARCH
$previousOS = $env:GOOS
$previousCGO = $env:CGO_ENABLED

Push-Location $PSScriptRoot
try {
    $env:GOARCH = 'amd64'
    $env:GOOS = 'windows'
    $env:CGO_ENABLED = '0'
    $version = (Get-Content -Raw -LiteralPath 'VERSION').Trim()
    $releaseName = "Castorice-Clipboard-${version}-windows-x64"
    $release = Join-Path $OutputDirectory $releaseName
    New-Item -ItemType Directory -Force -Path $release | Out-Null

    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --product-version $version --file-version $version
    if ($LASTEXITCODE) { throw 'Windows resource generation failed.' }

    go build -trimpath -tags desktop,production -ldflags '-s -w -H=windowsgui' -o (Join-Path $release 'Castorice-Clipboard.exe') .
    if ($LASTEXITCODE) { throw 'Go build failed.' }

    Copy-Item -LiteralPath LICENSE, README.md -Destination $release
    $goRoot = go env GOROOT
    if ($LASTEXITCODE) { throw 'Cannot locate the Go license.' }
    $modules = go list -deps -tags desktop,production -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' .
    if ($LASTEXITCODE) { throw 'Cannot list binary dependencies.' }
    $licensePath = Join-Path $release 'THIRD-PARTY-LICENSES.txt'
    $notices = @('Go standard library', '', (Get-Content -Raw -LiteralPath (Join-Path $goRoot 'LICENSE') -Encoding UTF8))
    $notices += foreach ($module in ($modules | Where-Object { $_ } | Sort-Object -Unique)) {
        $name, $version, $directory = $module.Split('|')
        ''
        "$name $version"
        Get-ChildItem -LiteralPath $directory -File |
            Where-Object { $_.Name -match '^(LICEN[CS]E|COPYING|NOTICE|PATENTS)' } |
            ForEach-Object { '', $_.Name, (Get-Content -LiteralPath $_.FullName -Raw -Encoding UTF8) }
    }
    $notices | Set-Content -LiteralPath $licensePath -Encoding UTF8

    $archive = Join-Path $OutputDirectory "$releaseName.zip"
    $packageFiles = 'Castorice-Clipboard.exe', 'README.md', 'LICENSE', 'THIRD-PARTY-LICENSES.txt' |
        ForEach-Object { Join-Path $release $_ }
    Compress-Archive -LiteralPath $packageFiles -DestinationPath $archive -Force
    $digest = (Get-FileHash -LiteralPath $archive -Algorithm SHA256).Hash.ToLowerInvariant()
    "$digest  $releaseName.zip" | Set-Content -LiteralPath "$archive.sha256" -Encoding ascii
    Get-Item -LiteralPath $archive
} finally {
    $env:GOARCH = $previousArch
    $env:GOOS = $previousOS
    $env:CGO_ENABLED = $previousCGO
    Pop-Location
}
