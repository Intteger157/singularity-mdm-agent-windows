package api

import "testing"

func TestIsLegacyAuthToken(t *testing.T) {
	if !IsLegacyAuthToken("fixture") || !IsLegacyAuthToken("") {
		t.Fatal("expected credentials without a device prefix to require migration")
	}
	if IsLegacyAuthToken(" win-agt-fixture ") {
		t.Fatal("per-device credentials must not be migrated")
	}
}
