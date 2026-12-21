package trust

import (
	"errors"
	"os"
	"testing"
)

func TestUninstallerRejectsNonLocalPaths(t *testing.T) {
	for _, path := range []string{`relative.exe`, `\\server\app\remove.exe`, `C:\App\..\remove.exe`, `C:\App\remove.exe:stream`} {
		if release, err := LockUninstaller(path); err == nil {
			release()
			t.Errorf("accepted %q", path)
		}
	}
}

func TestUnsignedUninstallerPreflight(t *testing.T) {
	path := os.Getenv("TEST_UNINSTALLER_PATH")
	if path == "" {
		t.Skip("set TEST_UNINSTALLER_PATH to verify a protected unsigned executable")
	}

	release, err := LockUninstaller(path)
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if err := VerifyInstaller(path); !errors.Is(err, ErrUnsignedInstaller) {
		t.Fatalf("expected the unsigned Authenticode status, got %v", err)
	}
}
