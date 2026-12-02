$ErrorActionPreference = 'Stop'
$root = Split-Path -Parent $MyInvocation.MyCommand.Path
Push-Location $root
try {
    $env:CGO_ENABLED = '0'
    New-Item -ItemType Directory -Path 'bin' -Force | Out-Null
    New-Item -ItemType Directory -Path 'skill\bin' -Force | Out-Null

    $flags = @('-trimpath', '-ldflags', '-s -w')

    $env:GOOS = 'windows'; $env:GOARCH = 'amd64'
    go build @flags -o 'bin\codewiki.exe' ./cmd/codewiki
    Write-Host "built bin\codewiki.exe"

    $env:GOOS = 'linux'; $env:GOARCH = 'amd64'
    go build @flags -o 'bin\codewiki-linux-amd64' ./cmd/codewiki
    Write-Host "built bin\codewiki-linux-amd64"

    $env:GOOS = 'darwin'; $env:GOARCH = 'arm64'
    go build @flags -o 'bin\codewiki-darwin-arm64' ./cmd/codewiki
    Write-Host "built bin\codewiki-darwin-arm64"

    Copy-Item 'bin\*' 'skill\bin\' -Force
    Write-Host "copied binaries to skill\bin"
}
finally {
    Pop-Location
}
