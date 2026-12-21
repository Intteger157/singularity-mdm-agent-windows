# Windows agent releases

## Build all three files

Use Windows with Go 1.25 or newer, PowerShell and WiX supporting the v4 schema.
The build was tested with WiX 6.0.1. The icon script uses `rsrc` and installs it
with Go when missing.

1. Set `AgentVersion` in `internal/brand/identity.go` to the new
   three-part version, for example `1.0.31`. WiX uses that value with a trailing
   `.0`. Keep the existing UpgradeCode and increase one of the first three parts.
2. Run the command below from the repository root with your MDM server URL.
3. At the masked prompt enter the organization enrollment token from
   **Devices → Windows → Add device**. The Autopilot password has a separate role.

```powershell
.\build-agent.ps1 -Release -ServerUrl "https://mdm.example.com"
```

The script compiles one x64 EXE and embeds it in both MSI packages.
Find the files in `installer/dist/<version>/`. Rebuilding the same
version replaces those files. Keep the enrollment MSI private because the
organization token can be read from it. Keep tokens out of Git and shell history.

## Distribute a release

- **Autopilot** — upload the versioned EXE via **Windows Management → Enrollment →
  Replace agent binary**. The server can read the version from the filename.
  The bootstrap script downloads the EXE during enrollment. Existing devices
  receive updates through a separate deployment.
- **New PCs** — install the enrollment MSI from a restricted share or through
  managed distribution. After registration the service stores a device credential.
- **Enrolled PCs** — deploy the update MSI over the installed agent on the
  same server. Leave the existing service and device record in place. A PC
  missing its device credential needs enrollment first.

For a managed update from 1.0.30, add the update MSI in **Windows Management →
Applications** under the name `Singularity MDM Agent` with the target version
(e.g. `1.0.31`). Assign this version as a required application to a pilot
configuration. Leave install arguments empty for the default `/quiet /norestart`.
Version 1.0.30 starts Windows Installer in a separate process and reports success
when that process starts. Verify the new agent version and a fresh check-in on
the device page before expanding the assignment.

## Individual builds

```powershell
# Update only, no enrollment token required
.\build-agent.ps1 -UpdateOnly -ServerUrl "https://mdm.example.com"

# EXE only
.\build-agent.ps1
```

The update-only command writes `installer/dist/singularity-agent-update.msi`.
The existing `-Msi -ServerUrl ... -Token ...` interface writes
`installer/dist/singularity-agent.msi`. Both use
`installer/staging/singularity-agent.exe`. The lower-level
`installer/build-msi.ps1 -SkipBuild` reuses that staging file.

Pass `-AutopilotDir C:\path\to\singularity-autopilot` to copy the EXE to a
local deployment directory. The default build stays inside this checkout.
`-SkipAutopilotPublish` suppresses the extra copy when both flags are set.
The script does not upload anything to the MDM server.
