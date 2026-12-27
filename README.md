# Pulse

Pulse is a desktop load tester for HTTP and HTTPS APIs on Windows x64. Build a multi-step workflow, try it with one user, then run it under load and inspect latency, throughput and errors by step.

## Download Pulse for Windows x64

Choose one of the following builds from the [latest release](https://github.com/MohnishReddy/pulse-load-testing-tool/releases/latest).

| Download | How to use it |
| --- | --- |
| [Windows installer (PulseSetup.exe)](https://github.com/MohnishReddy/pulse-load-testing-tool/releases/latest/download/PulseSetup.exe) | Run once to install Pulse for your Windows account and add a Start menu shortcut. |
| [Portable app (Pulse.exe)](https://github.com/MohnishReddy/pulse-load-testing-tool/releases/latest/download/Pulse.exe) | Save the file and double-click it to run without installing. |

Both builds are unsigned, require Microsoft Edge WebView2 Runtime and share the same local workflows. You only need one executable. The [SHA-256 checksums](https://github.com/MohnishReddy/pulse-load-testing-tool/releases/latest/download/SHA256SUMS.txt) let you verify your download.

For your first run, select **Local demo** and click **Try once → Start**. The sample workflow runs inside Pulse.

**[Read the user guide](GUIDE.md)** · [Run the local demo](GUIDE.md#run-the-demo) · [Build from source](#build-from-source)

## What you can do

- Chain requests by saving response values and reusing them in later steps.
- Simulate different users with independent cookies, CSV rows, generated values, waits and conditional steps.
- Configure fixed users or arrival rates, then control batch sizes, pauses, concurrency and rate limits per step.
- Track a running test, compare results with thresholds and export CSV or JSON summaries.

Pulse uses Go, Wails, React and SQLite. The UI and demo run inside the desktop app. No browser tab or local control server is required.

## Build from source

Use Windows x64, Git, Go 1.22 or newer, Node.js with npm, and Windows PowerShell. Run these commands in PowerShell.

```powershell
git clone https://github.com/MohnishReddy/pulse-load-testing-tool.git
cd pulse-load-testing-tool
npm ci
npm run build
npm test
npm run smoke
.\dist\Pulse.exe
```

Close any running copy from this folder before rebuilding. The build script bundles the React app, embeds the Windows icon and manifest and writes both executables to `dist\`. The Wails CLI is optional. Tests use a temporary directory and local test endpoints. The smoke check verifies both packaged GUI binaries and their generator subprocesses.

## Data and permissions

Only test services you own or have permission to test. Begin with **Local demo → Try once**. Review approved origins, concurrency, duration and request limits before using another environment.

Pulse saves drafts and history in `%LOCALAPPDATA%\Pulse\pulse.db`. Keep the database, CSV files and report exports private. [Learn how to back up or migrate your workflows](GUIDE.md#data-and-backups).
