//go:build windows

package apps

import (
	"fmt"
	"strings"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/system"
)

// EvaluateRequiredApp returns one evaluation report line for a required application.
func EvaluateRequiredApp(app RequiredApp, state AppsState, installed []system.InstalledSoftwareInfo) string {
	name := displayAppName(app)
	if state.ShouldSkipDeploy(app) && !appMissingLocally(app, installed) {
		return fmt.Sprintf("- App [%s]: Already deployed", name)
	}
	if normalizeAppType(app.AppType) == AppTypeWinget {
		wingetID := strings.TrimSpace(app.WingetID)
		if wingetID != "" {
			present, err := isWingetInstalled(wingetID)
			if err == nil && present {
				return fmt.Sprintf("- App [%s]: Already installed / up to date", name)
			}
		}
		return fmt.Sprintf("- App [%s]: Queued for installation", name)
	}
	presence := EvaluateInstallPresence(app.Name, app.ExpectedVersion(), installed)
	switch presence {
	case InstallUpToDate:
		if catalogRevisionChanged(app, &state) {
			return fmt.Sprintf("- App [%s]: Queued for update (new installer revision)", name)
		}
		return fmt.Sprintf("- App [%s]: Already installed / up to date", name)
	case InstallOutdated:
		return fmt.Sprintf("- App [%s]: Queued for update", name)
	default:
		return fmt.Sprintf("- App [%s]: Queued for installation", name)
	}
}

func displayAppName(app RequiredApp) string {
	name := strings.TrimSpace(app.Name)
	if name == "" {
		return fmt.Sprintf("App #%d", app.ID)
	}
	return name
}
