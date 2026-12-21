# Windows service and troubleshooting

## Service name

The Windows service is `SingularityMDMAgent`. The on-disk binary is always `singularity-agent.exe`.

- Install location: `C:\Program Files\Singularity MDM Agent\singularity-agent.exe`
- Data directory: `C:\ProgramData\Singularity MDM Agent\`
- Registry settings: `HKLM\SOFTWARE\Singularity MDM\Agent`

## Autostart (service + tray)

Install/upgrade runs `singularity-agent.exe -install`, which:

- Ensures the `SingularityMDMAgent` Windows service uses **Automatic** start and **Restart** recovery actions (after 1 minute)
- Registers tray autostart for all users: `HKLM\SOFTWARE\Microsoft\Windows\CurrentVersion\Run\SingularityMDMTray` → `"<exe>" -tray`

Uninstall (`singularity-agent.exe -uninstall`) removes the `SingularityMDMTray` Run value.

Release builds link with `-H windowsgui` so the tray helper starts as a Windows GUI process without a console window. At runtime the `-tray` helper also detaches stdin to avoid blocking when launched from the Run key without a terminal.

For local debugging without `-H windowsgui`, use `go run . -debug` from source instead of the release binary.

To repair autostart on an existing machine, run the following commands.

```powershell
cd "C:\Program Files\Singularity MDM Agent"
.\singularity-agent.exe -install
```

## Debug logs (console)

Run PowerShell **as Administrator**, stop the service, then start the agent in console mode:

```powershell
Stop-Service SingularityMDMAgent
cd "C:\Program Files\Singularity MDM Agent"
.\singularity-agent.exe -debug
```

If the service cannot be stopped, the debug instance may fail to write `state.json` while the service (LocalSystem) is still running.

After debugging:

```powershell
Start-Service SingularityMDMAgent
```

## Device information page

The tray helper menu item **Device Information** opens a public page on the MDM server at `{ServerURL}/device-info/{DeviceID}` (for example `https://mdm.example.com/device-info/<hardware-id>`). The page shows hostname, MDM server URL, agent version, and last sync time from the central server — no local HTTP listener is used on the device.

If the menu still opens `127.0.0.1:49152`, an old tray helper process is still running. Restart the `SingularityMDMAgent` service (or sign out and back in) after deploying a new agent build so the updated `-tray` helper is launched.

If multiple tray icons accumulate after service restarts, kill orphaned helpers and restart the service:

```powershell
Get-CimInstance Win32_Process -Filter "Name='singularity-agent.exe'" |
  Where-Object { $_.CommandLine -like '*-tray*' } |
  Stop-Process -Force
Restart-Service SingularityMDMAgent
```

Current agent builds enforce a single tray instance (global mutex) and stop stale `-tray` processes before launching a new helper.
