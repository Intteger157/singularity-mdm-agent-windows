//go:build windows

package apps

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/brand"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/procexec"
)

const (
	exitCodeSuccessRebootRequired = 3010
	appInstallTimeout             = 20 * time.Minute
	createNoWindow                = 0x08000000
)

var exeSilentArgSets = [][]string{
	{"/S"},
	{"/VERYSILENT", "/SUPPRESSMSGBOXES", "/NORESTART"},
	{"/quiet", "/norestart"},
}

type installRunResult struct {
	ExitCode     int
	InstallerPID int
	CommandLine  string
	Stdout       string
	Stderr       string
}

func isInstallerSuccess(exitCode int) bool {
	return exitCode == 0 || exitCode == exitCodeSuccessRebootRequired
}

func isAgentSelfUpdatePackage(appName string) bool {
	normalized := strings.ToLower(strings.TrimSpace(appName))
	if normalized == "" {
		return false
	}
	compact := strings.ReplaceAll(normalized, " ", "")
	return strings.Contains(normalized, strings.ToLower(brand.ProductName)) ||
		strings.Contains(compact, strings.ToLower(brand.ServiceName))
}

func stageInstallerForDetachedRun(src string) (string, error) {
	ext := filepath.Ext(src)
	destFile, err := os.CreateTemp("", brand.InstallTempPrefix+"*"+ext)
	if err != nil {
		return "", err
	}
	destPath := destFile.Name()

	srcFile, err := os.Open(src)
	if err != nil {
		destFile.Close()
		os.Remove(destPath)
		return "", err
	}

	if _, err := io.Copy(destFile, srcFile); err != nil {
		srcFile.Close()
		destFile.Close()
		os.Remove(destPath)
		return "", err
	}
	if err := srcFile.Close(); err != nil {
		destFile.Close()
		os.Remove(destPath)
		return "", err
	}
	if err := destFile.Close(); err != nil {
		os.Remove(destPath)
		return "", err
	}
	return destPath, nil
}

func runDetachedURLInstaller(installerPath, installArgs string) (installRunResult, error) {
	ext := strings.ToLower(filepath.Ext(installerPath))
	customArgs := strings.TrimSpace(installArgs)

	var execPath string
	var execArgs []string
	var cmdLine string

	switch {
	case ext == ".msi":
		args := strings.Fields(customArgs)
		execPath, execArgs, cmdLine = buildInstallerCommandWithArgs(installerPath, args)
	case customArgs != "":
		args := strings.Fields(customArgs)
		execPath, execArgs, cmdLine = buildInstallerCommandWithArgs(installerPath, args)
	default:
		execPath, execArgs, cmdLine = buildInstallerCommandWithArgs(installerPath, []string{"/S"})
	}

	cmd := exec.Command(execPath, execArgs...)
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | createNoWindow,
	}

	if err := cmd.Start(); err != nil {
		return installRunResult{CommandLine: cmdLine}, fmt.Errorf("start detached installer: %w", err)
	}

	return installRunResult{
		ExitCode:    0,
		CommandLine: cmdLine,
		Stdout:      "Agent self-update installer launched in detached process",
	}, nil
}

func runURLInstaller(installerPath, installArgs string) (installRunResult, error) {
	ctx, cancel := context.WithTimeout(context.Background(), appInstallTimeout)
	defer cancel()

	ext := strings.ToLower(filepath.Ext(installerPath))
	customArgs := strings.TrimSpace(installArgs)

	if ext == ".msi" {
		args := strings.Fields(customArgs)
		execPath, execArgs, cmdLine := buildInstallerCommandWithArgs(installerPath, args)
		return runPreparedInstaller(ctx, execPath, execArgs, cmdLine, "", true)
	}

	if customArgs != "" {
		args := strings.Fields(customArgs)
		_, _, cmdLine := buildInstallerCommandWithArgs(installerPath, args)
		return runEXEInstaller(ctx, installerPath, args, cmdLine)
	}

	var attemptResults []installRunResult
	for _, args := range exeSilentArgSets {
		if ctx.Err() != nil {
			break
		}

		_, _, cmdLine := buildInstallerCommandWithArgs(installerPath, args)
		result, err := runEXEInstaller(ctx, installerPath, args, cmdLine)
		attemptResults = append(attemptResults, result)
		if err == nil {
			return result, nil
		}
		cleanupInstallerProcessTree(result.InstallerPID)
		if isInstallTimeout(err) {
			break
		}
	}

	if len(attemptResults) == 0 {
		return installRunResult{}, fmt.Errorf("%s", InstallTimeoutStatusMessage)
	}

	combined := formatInstallAttempts(attemptResults)
	last := attemptResults[len(attemptResults)-1]
	if combined != "" {
		last.Stdout = combined
	}
	if ctx.Err() == context.DeadlineExceeded {
		return last, fmt.Errorf("%s", InstallTimeoutStatusMessage)
	}
	cleanupManagedInstallerProcesses()
	return last, fmt.Errorf("all silent install attempts failed")
}

func runEXEInstaller(ctx context.Context, installerPath string, args []string, cmdLine string) (installRunResult, error) {
	execPath, execArgs, _ := buildInstallerCommandWithArgs(installerPath, args)
	return runPreparedInstaller(ctx, execPath, execArgs, cmdLine, "", false)
}

func buildInstallerCommandWithArgs(installerPath string, args []string) (execPath string, execArgs []string, cmdLine string) {
	ext := strings.ToLower(filepath.Ext(installerPath))

	switch ext {
	case ".msi":
		if len(args) == 0 {
			args = []string{"/quiet", "/norestart"}
		}
		msiArgs := append([]string{"/i", installerPath}, args...)
		cmdLine = fmt.Sprintf(`msiexec.exe %s`, strings.Join(quoteCommandParts(msiArgs), " "))
		return "msiexec.exe", msiArgs, cmdLine
	default:
		if len(args) == 0 {
			args = []string{"/S"}
		}
		cmdLine = fmt.Sprintf(`"%s" %s`, installerPath, strings.Join(quoteCommandParts(args), " "))
		return installerPath, args, cmdLine
	}
}

func runPreparedInstaller(ctx context.Context, execPath string, execArgs []string, cmdLine, workDir string, captureOutput bool) (installRunResult, error) {
	cmd := exec.CommandContext(ctx, execPath, execArgs...)
	if workDir != "" {
		cmd.Dir = workDir
	}

	runResult, err := procexec.Run(ctx, cmd, captureOutput)
	result := installRunResult{
		ExitCode:     runResult.ExitCode,
		InstallerPID: runResult.PID,
		CommandLine:  cmdLine,
		Stdout:       runResult.Stdout,
		Stderr:       runResult.Stderr,
	}

	success := err == nil && isInstallerSuccess(result.ExitCode)
	if !success {
		cleanupInstallerProcessTree(runResult.PID)
	}

	if procexec.IsTimeout(err) || errors.Is(ctx.Err(), context.DeadlineExceeded) {
		log.Printf("[app-install] execution timed out after %s: command=%q", appInstallTimeout, cmdLine)
		if result.Stderr != "" {
			result.Stderr += "\n"
		}
		result.Stderr += InstallTimeoutStatusMessage
		if result.ExitCode == 0 {
			result.ExitCode = -1
		}
		return result, fmt.Errorf("%s", InstallTimeoutStatusMessage)
	}

	if isInstallerSuccess(result.ExitCode) {
		return result, nil
	}

	if err != nil {
		return result, fmt.Errorf("installer failed: %s", formatInstallResult(result))
	}
	return result, fmt.Errorf("installer failed: %s", formatInstallResult(result))
}

func formatInstallAttempts(results []installRunResult) string {
	if len(results) == 0 {
		return ""
	}
	sections := make([]string, 0, len(results))
	for _, result := range results {
		sections = append(sections, formatInstallResult(result))
	}
	return strings.Join(sections, "\n\n--- Next attempt ---\n\n")
}

func formatInstallResult(result installRunResult) string {
	var b strings.Builder
	if result.CommandLine != "" {
		b.WriteString("Command: ")
		b.WriteString(result.CommandLine)
		b.WriteString("\n")
	}
	b.WriteString(fmt.Sprintf("ExitCode: %d\n", result.ExitCode))
	if result.Stdout != "" {
		b.WriteString("Stdout:\n")
		b.WriteString(result.Stdout)
		b.WriteString("\n")
	}
	if result.Stderr != "" {
		b.WriteString("Stderr:\n")
		b.WriteString(result.Stderr)
	}
	return strings.TrimSpace(b.String())
}

func quoteCommandParts(parts []string) []string {
	quoted := make([]string, 0, len(parts))
	for _, part := range parts {
		if strings.ContainsAny(part, " \t\"") {
			quoted = append(quoted, fmt.Sprintf(`"%s"`, part))
			continue
		}
		quoted = append(quoted, part)
	}
	return quoted
}
