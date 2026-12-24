//go:build windows

package files

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"strings"
)

// DeploymentFingerprint returns a stable revision token for idempotency checks.
func DeploymentFingerprint(deployment RequiredFileDeployment) string {
	sha256 := strings.ToLower(strings.TrimSpace(deployment.SHA256))
	updatedAt := strings.TrimSpace(deployment.UpdatedAt)
	switch {
	case sha256 != "" && updatedAt != "":
		return sha256 + "@" + updatedAt
	case sha256 != "":
		return "sha:" + sha256
	case updatedAt != "":
		return "rev:" + updatedAt
	default:
		return fmt.Sprintf(
			"rule:%d:file:%d:size:%d:dest:%s",
			deployment.ID,
			deployment.FileID,
			deployment.SizeBytes,
			strings.TrimSpace(deployment.DestinationPath),
		)
	}
}

func appliedFileKey(fileID uint) string {
	return fmt.Sprintf("%d", fileID)
}

// Saving a profile recreates its rule IDs. Track the work at each destination
// independently of the row ID and timestamp, without storing script text.
func deploymentAction(d RequiredFileDeployment) (key, fingerprint string) {
	destination := strings.TrimSpace(d.DestinationPath)
	digest := strings.ToLower(strings.TrimSpace(d.SHA256))
	if d.FileID == 0 || destination == "" || digest == "" {
		return "", ""
	}
	key = fmt.Sprintf("%d:%s", d.FileID, strings.ToLower(filepath.Clean(destination)))
	script := strings.TrimSpace(strings.ReplaceAll(d.PostActionScript, "\r\n", "\n"))
	return key, fmt.Sprintf("%s:%t:%x", digest, d.Unzip, sha256.Sum256([]byte(script)))
}
