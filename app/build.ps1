# Builds Ninety.exe into ..\dist. The web part is built outside OneDrive, so its
# node_modules never sync.
param([string]$Version = "0.2.1")
$ErrorActionPreference = "Stop"
$app = $PSScriptRoot
$work = Join-Path $env:LOCALAPPDATA "Ninety-build\frontend"
New-Item -ItemType Directory -Force $work | Out-Null
robocopy (Join-Path $app "frontend") $work /MIR /XD node_modules dist /NFL /NDL /NJH /NJS /NP | Out-Null
Push-Location $work
try {
  npm ci --no-audit --no-fund --loglevel=error
  npx vite build --logLevel warn
} finally { Pop-Location }
robocopy (Join-Path $work "dist") (Join-Path $app "frontend\dist") /MIR /XF .gitkeep /NFL /NDL /NJH /NJS /NP | Out-Null
$winres = Join-Path (go env GOPATH) "bin\go-winres.exe"
if (-not (Test-Path $winres)) { go install github.com/tc-hib/go-winres@latest }
Push-Location $app
try {
  & $winres make --in winres/winres.json --arch amd64,arm64 --product-version "$Version.0" --file-version "$Version.0"
  $env:CGO_ENABLED = "0"
  New-Item -ItemType Directory -Force ..\dist | Out-Null
  go build -tags production -trimpath -ldflags "-s -w -H windowsgui -X main.version=$Version" -o ..\dist\Ninety.exe .
} finally { Pop-Location }
Get-Item (Join-Path $app "..\dist\Ninety.exe") | Select-Object Name, Length
