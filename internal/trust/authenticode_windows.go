package trust

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

var ErrUnsignedInstaller = errors.New("Authenticode status: NotSigned")

func VerifyInstaller(path string) error {
	_, err := verify(path, false)
	return err
}

// VerifyAgentUpdate checks the published digest before reading the MSI ProductVersion.
func VerifyAgentUpdate(path, expectedSHA256 string) (string, error) {
	if !strings.EqualFold(filepath.Ext(path), ".msi") {
		return "", fmt.Errorf("the agent update must be an MSI")
	}
	digest, err := hex.DecodeString(expectedSHA256)
	if err != nil || len(digest) != sha256.Size {
		return "", fmt.Errorf("agent update requires a valid SHA-256 digest")
	}
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer file.Close()
	hasher := sha256.New()
	if _, err := io.Copy(hasher, file); err != nil {
		return "", err
	}
	if !strings.EqualFold(hex.EncodeToString(hasher.Sum(nil)), expectedSHA256) {
		return "", fmt.Errorf("agent update SHA-256 mismatch")
	}
	return verify(path, true)
}

func verify(path string, msiVersion bool) (string, error) {
	systemDir, err := windows.GetSystemDirectory()
	if err != nil {
		return "", err
	}
	script := `
$ErrorActionPreference = 'Stop'
$Path = $env:MDM_ARTIFACT_PATH
if ($env:MDM_ARTIFACT_VERSION -ne '1') {
  Import-Module ([IO.Path]::Combine($PSHOME, 'Modules\Microsoft.PowerShell.Security\Microsoft.PowerShell.Security.psd1'))
  $Signature = Get-AuthenticodeSignature -LiteralPath $Path
  if ($Signature.Status -eq 'NotSigned' -and $null -eq $Signature.SignerCertificate) {
    exit 3
  }
  if ($Signature.Status -ne 'Valid' -or $null -eq $Signature.SignerCertificate) {
    throw "Authenticode status: $($Signature.Status). $($Signature.StatusMessage)"
  }
} else {
  $Installer = New-Object -ComObject WindowsInstaller.Installer
  $Database = $Installer.OpenDatabase($Path, 0)
  $UpgradeView = $Database.OpenView("SELECT Value FROM Property WHERE Property = 'UpgradeCode'")
  $UpgradeView.Execute()
  $UpgradeRecord = $UpgradeView.Fetch()
  if ($null -eq $UpgradeRecord -or [Guid]$UpgradeRecord.StringData(1) -ne [Guid]'a1b2c3d4-e5f6-7890-abcd-ef1234567890') {
    throw 'The MSI belongs to a different product.'
  }
  $UpgradeView.Close()
  $View = $Database.OpenView("SELECT Value FROM Property WHERE Property = 'ProductVersion'")
  $View.Execute()
  $Record = $View.Fetch()
  if ($null -eq $Record) { throw 'The MSI has no ProductVersion.' }
  $Record.StringData(1)
}
`
	version := "0"
	if msiVersion {
		version = "1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, filepath.Join(systemDir, "WindowsPowerShell", "v1.0", "powershell.exe"), "-NoProfile", "-NonInteractive", "-Command", script)
	cmd.Env = append(os.Environ(), "MDM_ARTIFACT_PATH="+path, "MDM_ARTIFACT_VERSION="+version)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000}
	result, err := cmd.Output()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return "", fmt.Errorf("installer verification timed out after 90 seconds")
		}
		if exitErr, ok := err.(*exec.ExitError); ok {
			if !msiVersion && exitErr.ExitCode() == 3 {
				return "", fmt.Errorf("installer verification failed: %w", ErrUnsignedInstaller)
			}
			if details := strings.TrimSpace(string(exitErr.Stderr)); details != "" {
				return "", fmt.Errorf("installer verification failed: %w\n%s", err, details)
			}
		}
		return "", fmt.Errorf("installer verification failed: %w", err)
	}
	return strings.TrimSpace(string(result)), nil
}
