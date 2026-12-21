package config

import "testing"

func TestNormalizeServerURLFixesCyrillicTypo(t *testing.T) {
	got := normalizeServerURL("httpы://mdm.example.com")
	want := "https://mdm.example.com"
	if got != want {
		t.Fatalf("normalizeServerURL() = %q, want %q", got, want)
	}
}

func TestNormalizeServerURLUpgradesHTTP(t *testing.T) {
	got := normalizeServerURL("http://mdm.example.com")
	want := "https://mdm.example.com"
	if got != want {
		t.Fatalf("normalizeServerURL() = %q, want %q", got, want)
	}
}
