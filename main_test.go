package main

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/api"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/brand"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/config"
	"github.com/Intteger157/singularity-mdm-agent-windows/internal/system"
)

func TestAppStatusDeniedDoesNotBlockFirstSync(t *testing.T) {
	var requests []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests = append(requests, r.Method+" "+r.URL.Path)
		if r.Header.Get("Authorization") != "Bearer device-token" || r.Header.Get("X-Device-Id") != "test-pc" {
			t.Error("device credential missing")
		}
		if r.Method == http.MethodGet {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()
	cfg := config.Config{ServerURL: srv.URL, HardwareID: "test-pc", AuthToken: "device-token"}
	client := api.NewAPIClient(cfg)
	reconcileStaleAppInstallStatuses(&cfg, client)
	if cfg.AuthToken != "device-token" {
		t.Fatal("optional app status read cleared the credential")
	}
	if _, err := client.SendCheckin(cfg.AuthToken, cfg.HardwareID, "", brand.AgentVersion); err != nil {
		t.Fatal(err)
	}
	if _, err := client.SendInventory(cfg.AuthToken, cfg.HardwareID, &system.DeviceInfo{Hostname: "test-pc"}); err != nil {
		t.Fatal(err)
	}
	if len(requests) != 3 || requests[0] != "GET /rest/windows/devices/test-pc/apps/status" ||
		requests[1] != "POST /rest/windows/checkin" || requests[2] != "POST /rest/windows/inventory" {
		t.Fatalf("unexpected requests: %v", requests)
	}
}
