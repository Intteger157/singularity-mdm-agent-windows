//go:build windows

package apps

import (
	"path/filepath"
	"testing"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/system"
)

func TestMissingExecutableRequiresReliableEvidence(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	app := system.InstalledSoftwareInfo{Name: "Example 2.0", Version: "2.0", InstallLocation: dir}
	for _, icon := range []string{
		"", "Example.exe", filepath.Join(dir, "Example.ico"), filepath.Join(dir, "unins001.exe"),
		filepath.Join(dir, "other", "Example.exe"), `%ProgramFiles%\Example\Example.exe`,
		`\\server\share\Example.exe`,
	} {
		app.DisplayIcon = icon
		if got := EvaluateInstallPresence("Example", "2.0", []system.InstalledSoftwareInfo{app}); got != InstallUpToDate {
			t.Errorf("unreliable icon %q changed presence to %v", icon, got)
		}
	}
	app.DisplayIcon = filepath.Join(dir, "Example.exe")
	older := system.InstalledSoftwareInfo{Name: "Example 1.0", Version: "1.0"}
	if got := EvaluateInstallPresence("Example", "2.0", []system.InstalledSoftwareInfo{app, older}); got != InstallOutdated {
		t.Errorf("stale registration masked an older installation: %v", got)
	}
}

func TestEvaluateInstallPresence(t *testing.T) {
	t.Parallel()

	installed := []system.InstalledSoftwareInfo{
		{Name: "Vendor Example App", Version: "2.1.0"},
		{Name: "Other Tool", Version: "9.0.0"},
	}

	if got := EvaluateInstallPresence("Missing", "1.0.0", installed); got != InstallMissing {
		t.Fatalf("missing = %v", got)
	}
	if got := EvaluateInstallPresence("Example App", "2.0.0", installed); got != InstallUpToDate {
		t.Fatalf("up to date = %v", got)
	}
	if got := EvaluateInstallPresence("Example App", "2.1.0", installed); got != InstallUpToDate {
		t.Fatalf("equal = %v", got)
	}
	if got := EvaluateInstallPresence("Example App", "3.0.0", installed); got != InstallOutdated {
		t.Fatalf("outdated = %v", got)
	}
	if got := EvaluateInstallPresence("Example App", "", installed); got != InstallUpToDate {
		t.Fatalf("empty expected = %v", got)
	}
}
