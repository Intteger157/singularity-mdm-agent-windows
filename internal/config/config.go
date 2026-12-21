// Package config stores agent settings and enrollment credentials.
package config

import (
	"errors"
	"fmt"
	"log"

	"github.com/Intteger157/singularity-mdm-agent-windows/internal/brand"
	"golang.org/x/sys/windows/registry"
)

const (
	registryEnrollmentToken = "EnrollmentToken"
	registryAuthToken       = "AuthToken"
	registryServerURL       = "ServerURL"
	defaultServerURL        = "http://localhost:8080"
)

// Config holds runtime configuration loaded from disk or the registry.
type Config struct {
	ServerURL       string
	EnrollmentToken string
	AuthToken       string
	HardwareID      string
}

// DebugOverrides supplies CLI values used when registry keys are missing (debug mode).
type DebugOverrides struct {
	ServerURL       string
	EnrollmentToken string
}

// LoadConfig reads agent settings from the registry with optional CLI fallbacks for debugging.
func LoadConfig(overrides DebugOverrides) Config {
	cfg := Config{
		ServerURL: defaultServerURL,
	}

	if serverURL := readRegistryString(registryServerURL); serverURL != "" {
		cfg.ServerURL = normalizeServerURL(serverURL)
	} else if overrides.ServerURL != "" {
		cfg.ServerURL = normalizeServerURL(overrides.ServerURL)
	}

	cfg.EnrollmentToken = readRegistryString(registryEnrollmentToken)
	if cfg.EnrollmentToken == "" {
		cfg.EnrollmentToken = overrides.EnrollmentToken
	}

	token, err := readAuthToken()
	if errors.Is(err, registry.ErrNotExist) {
		token = readRegistryString(registryAuthToken)
		if token != "" {
			if err := SaveAuthToken(token); err != nil {
				log.Printf("could not migrate agent credential: %v", err)
			} else if err := RemoveLegacyCredential(registryAuthToken); err != nil {
				log.Printf("could not remove old agent credential: %v", err)
			}
		}
	} else if err != nil {
		log.Printf("could not read agent credential: %v", err)
	}
	cfg.AuthToken = token

	return cfg
}

// ClearAuthToken removes the stored device credential so the agent can enroll again.
func ClearAuthToken() error {
	if err := RemoveLegacyCredential(registryAuthToken); err != nil {
		return err
	}
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, credentialKeyPath, registry.SET_VALUE|registry.WOW64_64KEY)
	if errors.Is(err, registry.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer key.Close()
	if err := key.DeleteValue(registryAuthToken); err != nil && !errors.Is(err, registry.ErrNotExist) {
		return fmt.Errorf("delete protected auth token: %w", err)
	}
	return nil
}

func readRegistryString(name string) string {
	for _, keyPath := range brand.RegistryKeyPaths() {
		if value := readRegistryStringAt(keyPath, name); value != "" {
			return value
		}
	}
	return ""
}

func readRegistryStringAt(keyPath, name string) string {
	key, err := registry.OpenKey(registry.LOCAL_MACHINE, keyPath, registry.QUERY_VALUE)
	if err != nil {
		return ""
	}
	defer key.Close()

	value, _, err := key.GetStringValue(name)
	if err != nil {
		return ""
	}

	return value
}
