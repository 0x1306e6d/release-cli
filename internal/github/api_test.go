package github

import (
	"os"
	"testing"
)

func TestAPIURL(t *testing.T) {
	t.Setenv("GITHUB_API_URL", "invalid")
	if _, err := APIURL("", "repos"); err == nil {
		t.Error("expected invalid GITHUB_API_URL to fail")
	}
	if got, err := APIURL("https://ghe.example/api/v3", "repos"); err != nil || got != "https://ghe.example/api/v3/repos" {
		t.Errorf("explicit base URL: got %q, err = %v", got, err)
	}
	if err := os.Unsetenv("GITHUB_API_URL"); err != nil {
		t.Fatal(err)
	}
	if got, err := APIURL("", "repos"); err != nil || got != "https://api.github.com/repos" {
		t.Errorf("default base URL: got %q, err = %v", got, err)
	}
}
