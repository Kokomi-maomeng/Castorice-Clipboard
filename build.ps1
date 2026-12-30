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
    if ($version -notmatch '^\d+\.\d+(\.\d+)?$') { throw 'Invalid VERSION' }
    $releaseName = "Castorice-Clipboard-${version}-windows-x64"
    $release = Join-Path $OutputDirectory $releaseName
    New-Item -ItemType Directory -Force -Path $release | Out-Null

    go run github.com/tc-hib/go-winres@v0.3.3 make --arch amd64 --product-version $version --file-version $version
    if ($LASTEXITCODE) { throw 'Windows resource generation failed.' }

    go build -buildvcs=false -trimpath -tags desktop,production -ldflags '-s -w -H=windowsgui' -o (Join-Path $release 'Castorice-Clipboard.exe') .
    if ($LASTEXITCODE) { throw 'Go build failed.' }

    Copy-Item -LiteralPath LICENSE -Destination $release
    $readme = (Get-Content -Raw -LiteralPath README.md -Encoding UTF8) -replace '(?s)<!-- github:start -->.*?<!-- github:end -->\r?\n?', ''
    $readme | Set-Content -LiteralPath (Join-Path $release 'README.md') -Encoding UTF8
    $goRoot = go env GOROOT
    if ($LASTEXITCODE) { throw 'Cannot locate the Go license.' }
    $modules = go list -deps -tags desktop,production -f '{{with .Module}}{{if not .Main}}{{.Path}}|{{.Version}}|{{.Dir}}{{end}}{{end}}' .
    if ($LASTEXITCODE) { throw 'Cannot list binary dependencies.' }
    $licensePath = Join-Path $release 'THIRD-PARTY-LICENSES.txt'
    $notices = @('Go standard library', '', (Get-Content -Raw -LiteralPath (Join-Path $goRoot 'LICENSE') -Encoding UTF8))
    $notices += @('', 'Castorice-WebRuleAnalyzer (theme and motion styles)', '', (Get-Content -Raw -LiteralPath 'licenses/WebRuleAnalyzer-MIT.txt' -Encoding UTF8))
    $notices += foreach ($module in ($modules | Where-Object { $_ } | Sort-Object -Unique)) {
        $name, $moduleVersion, $directory = $module.Split('|')
        ''
        "$name $moduleVersion"
        Get-ChildItem -LiteralPath $directory -File |
            Where-Object { $_.Name -match '^(LICEN[CS]E|COPYING|NOTICE|PATENTS)' } |
            ForEach-Object { '', $_.Name, (Get-Content -LiteralPath $_.FullName -Raw -Encoding UTF8) }
    }
    $notices | Set-Content -LiteralPath $licensePath -Encoding UTF8

    $info = (Get-Item -LiteralPath (Join-Path $release 'Castorice-Clipboard.exe')).VersionInfo
    if ($info.ProductVersion -ne $version -or $info.FileVersion -ne $version) { throw 'Version mismatch' }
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
