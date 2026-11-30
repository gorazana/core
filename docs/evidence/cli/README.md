# CLI root help

Both screenshots show the root help from candidate ea507eb4e183358993f79d1a7eb0c15371611990, compiled on the respective OS with Go 1.26.11. The build used `go build -buildvcs=false` so the unreleased checkout reports the development version, v0.6.0.

## Bash on Linux

The command ran in an interactive Bash PTY in a GTK/VTE terminal on an isolated X display. The capture contains the actual terminal window and its output.

![Bash root help](bash-root-help.png)

## Windows PowerShell

Windows PowerShell 5.1 invoked the native Windows executable in a dedicated Console Host window. The capture uses the window's own pixels.

![Windows PowerShell root help](powershell-root-help.png)
