//go:build windows

package apps

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/system"
	"golang.org/x/sys/windows"
)

// InstallPresence describes how a required app relates to local inventory.
type InstallPresence int

const (
	InstallMissing InstallPresence = iota
	InstallUpToDate
	InstallOutdated
)

// ExpectedVersion returns the policy version the agent should enforce.
func (app RequiredApp) ExpectedVersion() string {
	if v := strings.TrimSpace(app.ExpectedVersionField); v != "" {
		return v
	}
	return strings.TrimSpace(app.Version)
}

// EvaluateInstallPresence checks the registered version and available local evidence.
func EvaluateInstallPresence(name, expectedVersion string, installed []system.InstalledSoftwareInfo) InstallPresence {
	presence, _ := evaluateInstallPresence(name, expectedVersion, installed)
	return presence
}

func evaluateInstallPresence(name, expectedVersion string, installed []system.InstalledSoftwareInfo) (presence InstallPresence, missingExecutable bool) {
	targetName := strings.ToLower(strings.TrimSpace(name))
	if targetName == "" {
		return InstallMissing, false
	}

	expected := strings.TrimSpace(expectedVersion)
	var bestMatch *system.InstalledSoftwareInfo
	exactName := false

	for i := range installed {
		item := &installed[i]
		itemName := strings.ToLower(strings.TrimSpace(item.Name))
		if itemName == "" {
			continue
		}

		isExact := itemName == targetName
		isPartial := strings.Contains(itemName, targetName)
		if !isExact && !isPartial {
			continue
		}
		if registeredExecutableMissing(targetName, item) {
			missingExecutable = true
			continue
		}

		if bestMatch == nil {
			bestMatch = item
			exactName = isExact
			continue
		}
		// Prefer exact DisplayName matches over substring matches.
		if isExact && !exactName {
			bestMatch = item
			exactName = true
			continue
		}
		if isExact == exactName && CompareVersions(item.Version, bestMatch.Version) > 0 {
			bestMatch = item
		}
	}

	if bestMatch == nil {
		return InstallMissing, missingExecutable
	}
	if expected == "" || CompareVersions(bestMatch.Version, expected) >= 0 {
		return InstallUpToDate, false
	}
	return InstallOutdated, false
}

// DisplayIcon can be a shared icon, DLL or uninstaller. Only trust it as the
// main executable when it names the requested app inside its install directory.
func registeredExecutableMissing(name string, item *system.InstalledSoftwareInfo) bool {
	icon := strings.TrimSpace(item.DisplayIcon)
	if i := strings.LastIndexByte(icon, ','); i >= 0 {
		if _, err := strconv.Atoi(strings.TrimSpace(icon[i+1:])); err == nil {
			icon = strings.TrimSpace(icon[:i])
		}
	}
	exe := strings.Trim(icon, `"`)
	dir := strings.Trim(strings.TrimSpace(item.InstallLocation), `"`)
	if !filepath.IsAbs(exe) || len(filepath.VolumeName(exe)) != 2 ||
		strings.ContainsAny(exe[2:], ":%") || !strings.EqualFold(filepath.Base(exe), name+".exe") ||
		!strings.EqualFold(filepath.Dir(exe), filepath.Clean(dir)) {
		return false
	}
	root, err := windows.UTF16PtrFromString(filepath.VolumeName(exe) + `\`)
	if err != nil || windows.GetDriveType(root) != windows.DRIVE_FIXED {
		return false
	}
	// Access errors or unavailable metadata must not cause a reinstall.
	_, err = os.Lstat(exe)
	return os.IsNotExist(err)
}

// isAppInstalled reports whether a matching app meets or exceeds the expected version.
func isAppInstalled(name, version string, installed []system.InstalledSoftwareInfo) bool {
	return EvaluateInstallPresence(name, version, installed) == InstallUpToDate
}
