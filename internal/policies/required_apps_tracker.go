//go:build windows

package policies

import (
	"sync"
)

var (
	requiredAppsMu          sync.RWMutex
	requiredAppIDs          = map[uint]struct{}{}
	requiredAppsInitialized bool
)

// Older servers and cached configurations only have the deployment queue.
// An explicit empty assignment list means that every app was unassigned.
func updateAssignedApps(config EffectiveConfig) {
	ids := config.AssignedAppIDs
	if ids == nil {
		for _, app := range config.RequiredApps {
			ids = append(ids, app.ID)
		}
	}
	updateRequiredAppIDs(ids)
}

func updateRequiredAppIDs(ids []uint) {
	requiredAppsMu.Lock()
	defer requiredAppsMu.Unlock()
	requiredAppsInitialized = true
	requiredAppIDs = make(map[uint]struct{}, len(ids))
	for _, id := range ids {
		if id != 0 {
			requiredAppIDs[id] = struct{}{}
		}
	}
}

// IsRequiredAppID reports whether the app is still required by the latest cached configuration.
func IsRequiredAppID(appID uint) bool {
	if appID == 0 {
		return false
	}

	requiredAppsMu.RLock()
	defer requiredAppsMu.RUnlock()
	if !requiredAppsInitialized {
		return true
	}
	_, ok := requiredAppIDs[appID]
	return ok
}

// InitRequiredAppIDsFromCache loads the tracker from locally cached desired configuration.
func InitRequiredAppIDsFromCache() {
	config, err := LoadDesiredConfig()
	if err != nil || config.UpdatedAt == "" {
		return
	}
	updateAssignedApps(config)
}
