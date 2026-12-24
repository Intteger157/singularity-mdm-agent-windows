//go:build windows

package files

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCachedArchiveRunsNewPostActionOnce(t *testing.T) {
	t.Setenv("PROGRAMDATA", t.TempDir())
	var payload bytes.Buffer
	writer := zip.NewWriter(&payload)
	entry, err := writer.Create("client.txt")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := entry.Write([]byte("ready")); err != nil {
		t.Fatal(err)
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	rule := RequiredFileDeployment{
		ID: 6, FileID: 2, OriginalName: "client.zip", DownloadURL: "http://127.0.0.1:1/client.zip",
		SizeBytes: int64(payload.Len()), SHA256: fmt.Sprintf("%x", sha256.Sum256(payload.Bytes())),
		Unzip: true, DestinationPath: filepath.Join(t.TempDir(), "Client Package"),
		PostActionScript: `if (!(Test-Path -LiteralPath .\client.txt)) { exit 1 }; Write-Output 'client ready'`,
	}
	cache, err := cacheFilePath(rule)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(cache, payload.Bytes(), 0o600); err != nil {
		t.Fatal(err)
	}
	state := newEmptyFilesState()
	state.AppliedFiles["2"] = rule.SHA256
	if err := SaveFilesState(state); err != nil {
		t.Fatal(err)
	}
	var status, output string
	opts := DeployOptions{Logger: func(_, _ uint, _ string, s, msg string) error {
		if strings.Contains(msg, rule.PostActionScript) {
			t.Error("deployment log contains the script body")
		}
		status, output = s, msg
		return nil
	}}
	DeployRequired([]RequiredFileDeployment{rule}, opts)
	if status != "Success" || !strings.Contains(output, "client ready") {
		t.Fatalf("new post-action: %s %s", status, output)
	}
	rule.ID++
	status = ""
	DeployRequired([]RequiredFileDeployment{rule}, opts)
	if status != "" {
		t.Fatalf("unchanged action was repeated: %s", status)
	}
	rule.PostActionScript = "exit 7"
	DeployRequired([]RequiredFileDeployment{rule}, opts)
	if status != "Failed" {
		t.Fatalf("expected a failed action, got %q", status)
	}
	state, err = LoadFilesState()
	if err != nil || state.ShouldSkipDeploy(rule) {
		t.Fatalf("failed action must remain eligible for retry, err=%v", err)
	}
}
