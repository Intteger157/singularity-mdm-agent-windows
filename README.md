<p align="center"><img src="logo.svg" width="86" alt=""></p>
<h1 align="center">Singularity MDM · Windows Agent</h1>
<p align="center"><strong>Windows service, system tray app and MSI installers</strong></p>
<p align="center">
  <a href="#build">Build the EXE</a> ·
  <a href="#release">Package an MSI</a> ·
  <a href="docs/service.md">Troubleshooting</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm">Server and console</a> ·
  <a href="https://github.com/Intteger157/singularity-mdm-agent-android">Android agent</a>
</p>

The Windows agent reports inventory, applies policies, installs software and returns command results to Singularity MDM. This repository includes the service, tray app, icons and installer sources.

<a id="build"></a>
## Build the EXE

Open PowerShell on **Windows x64** with **Go 1.25 or later**. The first build downloads Go dependencies and the `rsrc` icon tool.

```powershell
git clone https://github.com/Intteger157/singularity-mdm-agent-windows.git
cd singularity-mdm-agent-windows
.\build-agent.ps1
```

Find the executable at **`installer\staging\singularity-agent.exe`**. This build works without WiX, a server or an enrollment token. For a ZIP download, extract the archive and run the last command from the folder containing the script.

<a id="release"></a>
## Choose a package

| Task | Full release artifact | Distribution |
| --- | --- | --- |
| Autopilot | `singularity-agent-<version>.exe` | Upload to the enrollment page |
| Enroll a new PC | `singularity-agent-<version>-enrollment.msi` | Use a restricted channel |
| Update a managed PC | `singularity-agent-<version>-update.msi` | Install over the existing agent |

### Update only

Install WiX with support for the v4 schema. The build was tested with WiX 6.0.1. Use the same server where the PC is enrolled.

```powershell
.\build-agent.ps1 -UpdateOnly -ServerUrl "https://mdm.example.com"
```

The installer at `installer\dist\singularity-agent-update.msi` reuses the device's saved credentials.

### Full release

Open **Devices → Windows → Add device** in the console. Enter the organization token at the masked PowerShell prompt.

```powershell
.\build-agent.ps1 -Release -ServerUrl "https://mdm.example.com"
```

The script compiles one EXE and packages it in both MSI files. All three artifacts appear in `installer\dist\<version>\`.

> [!WARNING]
> The enrollment MSI contains a recoverable organization token. Keep it out of public releases, logs and CI artifacts.

## Verify the installation

```powershell
Get-Service SingularityMDMAgent
```

Expect **Running**. Check the version and last contact time in the console. For stale inventory or tray issues, see [service troubleshooting](docs/service.md).

## Development

- Run `go test ./...` on Windows.
- Increase `AgentVersion` in [identity.go](internal/brand/identity.go) before a release.
- To copy the EXE to an additional local directory, pass `-AutopilotDir`. See [release and upgrade instructions](installer/README.md).

[Singularity MDM](https://github.com/Intteger157/singularity-mdm) · [Apache License 2.0](LICENSE) · [NOTICE](NOTICE)
