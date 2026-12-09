package pipeline

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/0x1306e6d/release-cli/internal/changelog"
	"github.com/0x1306e6d/release-cli/internal/commits"
	"github.com/0x1306e6d/release-cli/internal/config"
	"github.com/0x1306e6d/release-cli/internal/git"
	gh "github.com/google/go-github/v93/github"
)

// newGitHubClient authenticates with token and honors GITHUB_API_URL when set.
func newGitHubClient(token string) (*gh.Client, error) {
	opts := []gh.ClientOptionsFunc{gh.WithAuthToken(token), gh.WithHTTPClient(http.DefaultClient)}
	if base, set := os.LookupEnv("GITHUB_API_URL"); set {
		if _, err := parseGitHubURL(base); err != nil {
			return nil, fmt.Errorf("invalid GITHUB_API_URL: %w", err)
		}
		opts = append(opts, gh.WithURLs(&base, &base))
	}
	return gh.NewClient(opts...)
}

// parseGitHubURL validates an absolute HTTP(S) URL for authenticated requests.
func parseGitHubURL(base string) (*url.URL, error) {
	u, err := url.Parse(base)
	if err != nil {
		return nil, errors.New("malformed GitHub URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return nil, errors.New("GitHub URL requires an HTTP or HTTPS scheme")
	}
	if u.Hostname() == "" {
		return nil, errors.New("GitHub URL requires a hostname")
	}
	if u.User != nil || u.Fragment != "" {
		return nil, errors.New("unexpected user information or fragment in GitHub URL")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return nil, errors.New("unexpected query in GitHub URL")
	}
	return u, nil
}

// runGitHubPublish creates the release and uploads files matching the configured globs.
func runGitHubPublish(dir string, cfg *config.Config, tag, ver, changelogBody string) error {
	publish := cfg.Publish.GitHub
	if publish.Enabled != nil && !*publish.Enabled {
		return nil
	}

	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		report("⚠ GITHUB_TOKEN not set, skipping GitHub Release")
		return nil
	}

	owner, repo, err := git.RemoteOwnerRepo(dir)
	if err != nil {
		report("⚠ Cannot determine repository owner/name, skipping GitHub Release: %v", err)
		return nil
	}

	client, err := newGitHubClient(token)
	if err != nil {
		return fmt.Errorf("publishing GitHub release: %w", err)
	}

	ctx := context.Background()
	release, resp, err := client.Repositories.CreateRelease(ctx, owner, repo, gh.CreateReleaseRequest{
		TagName: tag,
		Name:    &ver,
		Body:    &changelogBody,
		Draft:   &publish.Draft,
	})
	if err != nil {
		return fmt.Errorf("creating GitHub release: %w", err)
	}
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("unexpected GitHub release creation status: %s", resp.Status)
	}
	if release == nil {
		return errors.New("empty GitHub release response")
	}

	for _, pattern := range publish.Artifacts {
		matches, err := filepath.Glob(filepath.Join(dir, pattern))
		if err != nil {
			return fmt.Errorf("globbing artifact pattern %q: %w", pattern, err)
		}
		for _, match := range matches {
			if err := uploadReleaseAsset(ctx, client, release, match); err != nil {
				return fmt.Errorf("uploading %s: %w", filepath.Base(match), err)
			}
		}
	}

	report("✓ Published GitHub Release")
	return nil
}

// uploadReleaseAsset sends a local file to the upload URL returned with the release.
func uploadReleaseAsset(ctx context.Context, client *gh.Client, release *gh.RepositoryRelease, filePath string) error {
	base, ok := strings.CutSuffix(release.GetUploadURL(), "{?name,label}")
	if !ok || strings.ContainsAny(base, "{}") {
		return errors.New("invalid release upload_url")
	}
	endpoint, err := parseGitHubURL(base)
	if err != nil {
		return fmt.Errorf("invalid release upload_url: %w", err)
	}
	origin := (&url.URL{Scheme: endpoint.Scheme, Host: endpoint.Host}).String()
	// The release API can return a different upload origin for this asset.
	uploadClient, err := client.Clone(gh.WithURLs(nil, &origin))
	if err != nil {
		return fmt.Errorf("invalid release upload_url: %w", err)
	}

	file, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()

	stat, err := file.Stat()
	if err != nil {
		return err
	}

	name := filepath.Base(filePath)
	_, resp, err := uploadClient.Repositories.UploadReleaseAssetFromRelease(ctx, release, &gh.UploadOptions{
		Name:      name,
		MediaType: detectContentType(name),
	}, file, stat.Size())
	if err != nil {
		return err
	}
	if resp.StatusCode != http.StatusCreated {
		return fmt.Errorf("unexpected GitHub asset upload status: %s", resp.Status)
	}
	return nil
}

// detectContentType identifies common release archives and defaults to binary data.
func detectContentType(name string) string {
	switch {
	case strings.HasSuffix(name, ".tar.gz"), strings.HasSuffix(name, ".tgz"):
		return "application/gzip"
	case strings.HasSuffix(name, ".zip"):
		return "application/zip"
	default:
		return "application/octet-stream"
	}
}

// resolveReferences resolves PR and issue references from GitHub when configured.
// Without a configured client it extracts references from commit messages.
func resolveReferences(dir string, parsed []commits.ParsedCommit) map[string][]string {
	token := os.Getenv("GITHUB_TOKEN")
	if token != "" {
		owner, repo, err := git.RemoteOwnerRepo(dir)
		if err != nil {
			report("⚠ Cannot determine repository owner/name, falling back to regex references: %v", err)
		} else if client, err := newGitHubClient(token); err != nil {
			report("⚠ Cannot configure GitHub client, falling back to regex references: %v", err)
		} else {
			return resolveCommitPRs(client, owner, repo, parsed)
		}
	}

	refs := make(map[string][]string)
	for _, p := range parsed {
		extracted := changelog.ExtractReferences(p.Subject, p.Body)
		if len(extracted) > 0 {
			refs[p.Hash] = extracted
		}
	}
	return refs
}

// resolveCommitPRs looks up commit references concurrently and skips failed lookups.
func resolveCommitPRs(client *gh.Client, owner, repo string, parsed []commits.ParsedCommit) map[string][]string {
	const maxConcurrency = 5
	result := make(map[string][]string)
	var mu sync.Mutex
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup
	ctx := context.Background()

	for _, commit := range parsed {
		sha := commit.Hash
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			pulls, resp, err := client.PullRequests.ListPullRequestsWithCommit(ctx, owner, repo, sha, nil)
			if err != nil || resp.StatusCode != http.StatusOK {
				return
			}
			refs := extractPRReferences(pulls)
			if len(refs) == 0 {
				return
			}

			mu.Lock()
			result[sha] = refs
			mu.Unlock()
		}()
	}

	wg.Wait()
	return result
}

var issueRefRe = regexp.MustCompile(`(?i)(?:close[sd]?|fix(?:e[sd])?|resolve[sd]?)\s+#(\d+)`)

// extractPRReferences returns sorted, unique references to PRs and the issues marked for closure in their bodies.
func extractPRReferences(pulls []*gh.PullRequest) []string {
	seen := make(map[string]bool)
	var refs []string

	for _, pr := range pulls {
		ref := fmt.Sprintf("#%d", pr.GetNumber())
		if !seen[ref] {
			seen[ref] = true
			refs = append(refs, ref)
		}
		for _, m := range issueRefRe.FindAllStringSubmatch(pr.GetBody(), -1) {
			issueRef := "#" + m[1]
			if !seen[issueRef] {
				seen[issueRef] = true
				refs = append(refs, issueRef)
			}
		}
	}

	sort.Strings(refs)
	return refs
}
