//go:build windows

package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/procexec"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/system"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/trust"
	"golang.org/x/sys/windows"
)

var msiInstallFlagPattern = regexp.MustCompile(`(?i)/I([^\s"]*)`)
var innoUninstallerPattern = regexp.MustCompile(`(?i)^unins[0-9]+\.exe$`)

type uninstallAppPayload struct {
	AppName         string `json:"appName"`
	AppVersion      string `json:"appVersion"`
	UninstallString string `json:"uninstallString"`
}

func uninstallApp(payload string) Result {
	var req uninstallAppPayload
	if err := json.Unmarshal([]byte(strings.TrimSpace(payload)), &req); err != nil {
		return Result{Success: false, Message: fmt.Sprintf("invalid payload: %v", err)}
	}

	uninstallString := ""
	var registration system.InstalledSoftwareInfo
	for _, installed := range system.CollectMachineSoftware() {
		if strings.EqualFold(strings.TrimSpace(req.AppName), strings.TrimSpace(installed.Name)) &&
			(req.AppVersion == "" || req.AppVersion == installed.Version) &&
			normalizeUninstallString(installed.UninstallString) == normalizeUninstallString(req.UninstallString) {
			uninstallString = installed.UninstallString
			registration = installed
			break
		}
	}
	if uninstallString == "" {
		return Result{Success: false, Message: "No matching machine-wide uninstall registration"}
	}
	if registration.MSIProductCode != "" {
		uninstallString = "msiexec.exe /X" + registration.MSIProductCode
	}
	prepared := prepareUninstallCommand(uninstallString)
	exe, args, ok := parseUninstallCommandLine(prepared)
	if !ok {
		return Result{Success: false, Message: "Unsupported uninstall command"}
	}
	base := strings.ToLower(filepath.Base(exe))
	var release func()
	switch base {
	case "msiexec", "msiexec.exe":
		systemDir, err := windows.GetSystemDirectory()
		if err != nil {
			return Result{Success: false, Message: err.Error()}
		}
		exe = filepath.Join(systemDir, "msiexec.exe")
	case "cmd.exe", "powershell.exe", "pwsh.exe", "wscript.exe", "cscript.exe":
		return Result{Success: false, Message: "Shell-based uninstall commands require explicit PowerShell administration"}
	default:
		if !filepath.IsAbs(exe) || !strings.EqualFold(filepath.Ext(exe), ".exe") {
			return Result{Success: false, Message: "Uninstall program must be an absolute executable"}
		}
		err := trust.VerifyInstaller(exe)
		if errors.Is(err, trust.ErrUnsignedInstaller) {
			// Unsigned uninstallers must reside in an administrator-controlled
			// directory. Pin the path until Windows opens the executable.
			release, err = trust.LockUninstaller(exe)
			if err != nil {
				return Result{Success: false, Message: fmt.Sprintf("Uninstaller path verification failed: %v", err)}
			}
			defer release()
		} else if err != nil {
			return Result{Success: false, Message: fmt.Sprintf("Uninstaller verification failed: %s\n%v", exe, err)}
		}
	}

	ctx, cancel := context.WithTimeout(context.Background(), procexec.InstallTimeout)
	defer cancel()

	cmd := exec.Command(exe, args...)
	logLine := fmt.Sprintf("App: %s", strings.TrimSpace(req.AppName))
	if release != nil {
		systemDir, err := windows.GetSystemDirectory()
		if err != nil {
			return Result{Success: false, Message: fmt.Sprintf("Uninstaller verification failed: %v", err)}
		}
		cmd.Dir = filepath.Dir(exe)
		cmd.Env = append(cmd.Environ(), "PATH="+systemDir)
	}

	output, err := captureCommandOutputWithStartCallback(ctx, cmd, release)
	if err != nil {
		if procexec.IsTimeout(err) {
			return Result{Success: false, Message: strings.TrimSpace(logLine + "\n\n" + procexec.InstallTimeoutMessage)}
		}
		return Result{Success: false, Message: strings.TrimSpace(fmt.Sprintf("%s\n\nUninstaller failed: %v\n%s", logLine, err, output))}
	}
	if strings.TrimSpace(output) == "" {
		output = "uninstall command completed"
	}
	if err := waitForUninstallRegistrationRemoval(registration); err != nil {
		return Result{Success: false, Message: fmt.Sprintf("Uninstall not confirmed: %v\n\n%s", err, output)}
	}
	return Result{Success: true, Message: strings.TrimSpace(logLine + "\n\n" + output)}
}

func waitForUninstallRegistrationRemoval(registration system.InstalledSoftwareInfo) error {
	deadline := time.Now().Add(15 * time.Second)
	for {
		stillInstalled, err := system.MachineSoftwareRegistrationPresent(registration)
		if err != nil {
			return err
		}
		if !stillInstalled {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("Windows still lists %s", registration.Name)
		}
		time.Sleep(time.Second)
	}
}

func normalizeUninstallString(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}

	s = strings.ReplaceAll(s, `\"`, `"`)
	s = strings.ReplaceAll(s, `\\`, `\`)

	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		s = strings.TrimSpace(s[1 : len(s)-1])
	}

	return strings.TrimSpace(s)
}

func prepareUninstallCommand(raw string) string {
	line := normalizeUninstallString(raw)
	if line == "" {
		return line
	}

	if isMsiExecCommand(line) {
		line = msiInstallFlagPattern.ReplaceAllString(line, "/X$1")
		line = ensureMsiQuietFlags(line)
		return line
	}

	if !hasSilentUninstallFlag(line) {
		line = appendSilentUninstallFlags(line)
	}
	return line
}

func parseUninstallCommandLine(line string) (exe string, args []string, ok bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", nil, false
	}

	if strings.HasPrefix(line, `"`) {
		closeQuote := strings.Index(line[1:], `"`)
		if closeQuote >= 0 {
			exe = line[1 : closeQuote+1]
			rest := strings.TrimSpace(line[closeQuote+2:])
			if rest == "" {
				return exe, nil, true
			}
			return exe, splitCommandArgs(rest), true
		}
	}

	parts := splitCommandArgs(line)
	if len(parts) == 0 {
		return "", nil, false
	}
	if len(parts) == 1 {
		return parts[0], nil, true
	}
	return parts[0], parts[1:], true
}

func splitCommandArgs(s string) []string {
	var args []string
	var current strings.Builder
	inQuotes := false

	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '"':
			inQuotes = !inQuotes
		case ' ':
			if inQuotes {
				current.WriteByte(s[i])
				continue
			}
			if current.Len() > 0 {
				args = append(args, strings.Trim(current.String(), `"`))
				current.Reset()
			}
		default:
			current.WriteByte(s[i])
		}
	}

	if current.Len() > 0 {
		args = append(args, strings.Trim(current.String(), `"`))
	}
	return args
}

func isMsiExecCommand(line string) bool {
	lower := strings.ToLower(line)
	return strings.Contains(lower, "msiexec.exe") || strings.Contains(lower, " msiexec ")
}

func ensureMsiQuietFlags(line string) string {
	lower := strings.ToLower(line)
	if strings.Contains(lower, "/quiet") || strings.Contains(lower, "/qn") || strings.Contains(lower, "/q ") {
		if !strings.Contains(lower, "/norestart") {
			return strings.TrimSpace(line + " /norestart")
		}
		return line
	}
	return strings.TrimSpace(line + " /quiet /norestart")
}

func hasSilentUninstallFlag(line string) bool {
	_, args, _ := parseUninstallCommandLine(line)
	flags := []string{
		"/s", "/silent", "/verysilent", "/quiet", "/qn",
		"-s", "-silent", "/suppressmsgboxes", "/norestart",
	}
	for _, arg := range args {
		for _, flag := range flags {
			if strings.EqualFold(arg, flag) {
				return true
			}
		}
	}
	return false
}

func appendSilentUninstallFlags(line string) string {
	exe, _, _ := parseUninstallCommandLine(line)
	if innoUninstallerPattern.MatchString(filepath.Base(exe)) {
		return strings.TrimSpace(line + " /VERYSILENT /SUPPRESSMSGBOXES /NORESTART")
	}
	return strings.TrimSpace(line + " /S")
}
