# Mouse Jiggler 2.0 — Windows x64

A local, manually started mouse-input test utility. Use only where permitted. It does not modify lock, sleep, security, presence, or endpoint management policies, and does not run on startup.

## Distribution
- MouseJiggler.exe: portable application.
- MouseJiggler-Setup.exe: per-user installer with embedded portable executable; creates a Start Menu shortcut and an Installed Apps uninstall entry. No elevation is requested by the code. Windows or enterprise policy can still block execution.
- Install directory: `%LOCALAPPDATA%\Programs\MouseJigglerLocal`.
- Uninstall: close the app and use Settings > Apps > Installed apps > Mouse Jiggler, or run `Uninstall.exe /uninstall` from the install directory. A temporary cleanup executable may remain in `%TEMP%`. If installation is already present, uninstall before reinstalling. If the Start Menu and application are on different volumes, shortcut creation can fail and setup rolls back.

## Operation
Open the application, select interval (5–3600 seconds) and relative movement (1–20 units), then click Start. Default: 30 seconds, 2 relative units. At each eligible interval two opposite relative movements are submitted together. Recent input and held mouse buttons cause that interval to be skipped. Stop stops the timer; minimizing hides the window in the notification area; right-click the tray icon to Stop or Exit. Closing the window exits. Lock/disconnect and sleep/resume notifications stop movement; manual Start is required again. If registration or input injection fails, the app fails closed. Windows may block synthetic input at security boundaries; two accepted input records are not proof that another app regards them as genuine activity. Pointer acceleration and clipping may alter actual displacement. No keyboard injection, network access, drivers, background service, auto-start, or policy changes are implemented.

## Build from source
Go 1.23.2 was available in the original build environment. For a maintained release, rebuild with a current supported Go toolchain. No third-party Go dependencies are required. On a Linux shell:

```sh
go test -count=1 ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H windowsgui -s -w' -o MouseJiggler.exe ./cmd/app
cp MouseJiggler.exe cmd/setup/payload.exe
GOOS=windows GOARCH=amd64 go vet ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-H windowsgui -s -w' -o MouseJiggler-Setup.exe ./cmd/setup
```

Build the application first and copy it to `cmd/setup/payload.exe` before vetting the complete Windows source or building the installer. The generated payload and executables are excluded from source control. A Windows SDK is not required for cross-compilation.

## Release verification
The original v2.0 Windows x64 binaries have SHA-256 hashes listed in [MouseJiggler-SHA256.txt](MouseJiggler-SHA256.txt). The checksums match the original release files; builds from other Go versions may differ. Check downloaded files with PowerShell:

```powershell
Get-FileHash .\MouseJiggler.exe -Algorithm SHA256
Get-FileHash .\MouseJiggler-Setup.exe -Algorithm SHA256
```

The binaries are not signed. Do not bypass SmartScreen, Defender, or enterprise policy blocks.

## Validation status
- Linux-hosted unit tests for timer/movement bounds and direction logic: passed.
- Windows x64 cross-compile of application and installer: passed.
- Windows-targeted go vet: passed.
- PE32+ x86-64 GUI executable format: verified.
- The project owner reported that the app works on Windows on 9 December 2026. Detailed acceptance results for installation, uninstall, tray interaction, session/sleep notifications, pointer behavior and security products have not been recorded. No Authenticode signature or independent malware scan. No claim of zero defects.

## Windows acceptance checklist (use a disposable Windows Sandbox/VM where available)
1. Verify SHA-256; scan with Defender without changing policy. Launch portable EXE as a standard user. Confirm it starts stopped.
2. Start with 5 seconds and 10 units; leave mouse and keyboard untouched; verify the accepted cycle counter advances. Observe movement if visible. Stop and confirm the count stops; wait two intervals.
3. Enter 4 seconds, 3601 seconds, 0 units, and nonnumeric input. Each should be rejected without starting.
4. Hold a mouse button or use the mouse around the timer tick; verify the cycle is skipped. Test on multiple monitors and display scaling. Confirm no clicks or keyboard events are generated.
5. Minimize; restore from notification area; stop from tray. Verify closing or Exit terminates the app. Launch twice; verify second instance is refused.
6. Start, lock Windows manually, unlock, and verify the app is stopped. Test sleep/resume and disconnect/reconnect as applicable. Do not change security settings.
7. Launch setup as standard user; confirm install location, Start Menu entry, Installed Apps entry and optional launch. Close app, uninstall and verify these entries are removed. Reinstall. A temporary cleanup EXE may remain after uninstall.
8. Confirm Defender/EDR policy behavior, normal foreground apps, and high-integrity windows. Do not bypass blocks. If any check fails, do not deploy; report exact behavior.

## Microsoft API references
- https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput
- https://learn.microsoft.com/en-us/windows/win32/api/winuser/ns-winuser-mouseinput
- https://learn.microsoft.com/en-us/windows/win32/termserv/wm-wtssession-change
- https://learn.microsoft.com/en-us/windows/win32/power/wm-powerbroadcast
- https://learn.microsoft.com/en-us/windows/apps/package-and-deploy/smartscreen-reputation
