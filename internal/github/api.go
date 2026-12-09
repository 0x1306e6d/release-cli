package github

import (
	"errors"
	"net/url"
	"os"
)

// APIURL joins a REST endpoint to the configured GitHub API base URL.
func APIURL(base string, path ...string) (string, error) {
	if base == "" {
		var set bool
		base, set = os.LookupEnv("GITHUB_API_URL")
		if !set {
			base = "https://api.github.com"
		}
	}
	u, err := url.Parse(base)
	if err != nil {
		return "", errors.New("malformed GitHub URL")
	}
	if u.Scheme != "http" && u.Scheme != "https" {
		return "", errors.New("GitHub URL requires an HTTP or HTTPS scheme")
	}
	if u.Hostname() == "" {
		return "", errors.New("GitHub URL requires a hostname")
	}
	if u.User != nil || u.Fragment != "" {
		return "", errors.New("unexpected user information or fragment in GitHub URL")
	}
	if u.RawQuery != "" || u.ForceQuery {
		return "", errors.New("unexpected query in GitHub URL")
	}
	if len(path) > 0 {
		u = u.JoinPath(path...)
	}
	return u.String(), nil
}
