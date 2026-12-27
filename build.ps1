$ErrorActionPreference = "Stop"
Set-Location -LiteralPath $PSScriptRoot
New-Item -ItemType Directory -Path dist -Force | Out-Null
& .\node_modules\.bin\esbuild.cmd app.tsx --bundle --minify --outfile=public/app.js
if ($LASTEXITCODE) { throw "UI build failed" }
go run github.com/akavel/rsrc -arch amd64 -manifest pulse.manifest -ico pulse.ico -o pulse_windows_amd64.syso
if ($LASTEXITCODE) { throw "Resource compilation failed" }
go build -tags "desktop,production" -ldflags "-H windowsgui -s -w" -o dist\Pulse.exe .
if ($LASTEXITCODE) { throw "Close Pulse and retry the build" }
go build -tags "desktop,production" -ldflags "-H windowsgui -s -w -X main.setup=yes" -o dist\PulseSetup.exe .
if ($LASTEXITCODE) { throw "Setup build failed" }
