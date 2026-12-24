//go:build windows

package policies

import (
	"testing"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/apps"
)

func TestRequiredAppIDTracker(t *testing.T) {
	updateAssignedApps(EffectiveConfig{RequiredApps: []apps.RequiredApp{
		{ID: 10, Name: "A"},
		{ID: 20, Name: "B"},
	}})

	if !IsRequiredAppID(10) || !IsRequiredAppID(20) {
		t.Fatal("expected tracked app IDs to be required")
	}
	if IsRequiredAppID(99) {
		t.Fatal("expected unknown app ID to be not required")
	}

	updateRequiredAppIDs(nil)
	if IsRequiredAppID(10) {
		t.Fatal("expected removed app ID to be not required")
	}

	requiredAppsMu.Lock()
	requiredAppsInitialized = false
	requiredAppsMu.Unlock()
	if !IsRequiredAppID(10) {
		t.Fatal("expected unknown tracker state to allow deployment")
	}
}

func TestAssignmentSurvivesQueueDrainAndCacheReload(t *testing.T) {
	t.Setenv("PROGRAMDATA", t.TempDir())
	t.Cleanup(func() {
		requiredAppsMu.Lock()
		requiredAppsInitialized = false
		requiredAppsMu.Unlock()
	})
	config := EffectiveConfig{AssignedAppIDs: []uint{7, 8}, RequiredApps: []apps.RequiredApp{{ID: 7}}}
	if err := SaveDesiredConfig(config); err != nil {
		t.Fatal(err)
	}
	if !IsRequiredAppID(8) {
		t.Fatal("completed assignment was canceled")
	}
	config.RequiredApps = nil
	if !config.HasAssignedPolicy() {
		t.Fatal("completed direct assignment was lost")
	}
	if err := SaveDesiredConfig(config); err != nil {
		t.Fatal(err)
	}
	updateRequiredAppIDs(nil)
	InitRequiredAppIDsFromCache()
	if !IsRequiredAppID(7) || !IsRequiredAppID(8) {
		t.Fatal("empty queue canceled assigned apps after restart")
	}
	config.AssignedAppIDs = []uint{8}
	updateAssignedApps(config)
	if IsRequiredAppID(7) || !IsRequiredAppID(8) {
		t.Fatal("real removal must affect only the removed assignment")
	}
	updateAssignedApps(EffectiveConfig{AssignedAppIDs: []uint{}, RequiredApps: []apps.RequiredApp{{ID: 8}}})
	if IsRequiredAppID(8) {
		t.Fatal("explicit empty assignments must override the queue")
	}
}
