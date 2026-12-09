package pipeline

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/0x1306e6d/release-cli/internal/commits"
	gh "github.com/google/go-github/v93/github"
)

func TestNewGitHubClient(t *testing.T) {
	t.Setenv("GITHUB_API_URL", "invalid")
	if _, err := newGitHubClient("test"); err == nil {
		t.Error("expected invalid GITHUB_API_URL to fail")
	}

	const baseURL = "https://ghe.example/api/v3"
	client := newTestGitHubClient(t, baseURL)
	if got := client.BaseURL(); got != baseURL+"/" {
		t.Errorf("base URL = %q, want %q", got, baseURL+"/")
	}

	if err := os.Unsetenv("GITHUB_API_URL"); err != nil {
		t.Fatal(err)
	}
	client, err := newGitHubClient("test")
	if err != nil {
		t.Fatal(err)
	}
	if got := client.BaseURL(); got != "https://api.github.com/" {
		t.Errorf("default base URL = %q, want https://api.github.com/", got)
	}
}

func newTestGitHubClient(t *testing.T, baseURL string) *gh.Client {
	t.Helper()
	t.Setenv("GITHUB_API_URL", baseURL)
	client, err := newGitHubClient("test")
	if err != nil {
		t.Fatal(err)
	}
	return client
}

func TestResolveCommitPRs(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /repos/owner/repo/commits/{sha}/pulls", func(w http.ResponseWriter, r *http.Request) {
		switch r.PathValue("sha") {
		case "linked":
			_, _ = io.WriteString(w, `[{"number":42,"body":"Closes #15\nFixes #7"}]`)
		case "plain":
			_, _ = io.WriteString(w, `[{"number":10}]`)
		case "none":
			_, _ = io.WriteString(w, `[]`)
		case "failure":
			w.WriteHeader(http.StatusInternalServerError)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	client := newTestGitHubClient(t, server.URL)

	got := resolveCommitPRs(client, "owner", "repo", []commits.ParsedCommit{
		{Hash: "linked"},
		{Hash: "plain"},
		{Hash: "none"},
		{Hash: "failure"},
		{Hash: "missing"},
	})
	want := map[string][]string{
		"linked": {"#15", "#42", "#7"},
		"plain":  {"#10"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("references = %v, want %v", got, want)
	}
}

func TestUploadReleaseAssetRejectsInvalidURL(t *testing.T) {
	client := newTestGitHubClient(t, "https://ghe.example/api/v3")
	file := filepath.Join(t.TempDir(), "release.zip")
	for _, uploadURL := range []string{"", "{?name,label}", "/assets{?name,label}", "https://example.com/assets{?other}"} {
		err := uploadReleaseAsset(context.Background(), client, &gh.RepositoryRelease{UploadURL: uploadURL}, file)
		if err == nil || !strings.Contains(err.Error(), "upload_url") {
			t.Errorf("upload_url %q: got %v, want invalid upload_url", uploadURL, err)
		}
	}
}
