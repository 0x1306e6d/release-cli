package publish

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestUploadAssetRejectsInvalidURL(t *testing.T) {
	pub := &GitHubPublisher{}
	file := filepath.Join(t.TempDir(), "release.zip")
	for _, uploadURL := range []string{"", "{?name,label}", "/assets{?name,label}", "https://example.com/assets{?other}"} {
		err := pub.uploadAsset(uploadURL, file)
		if err == nil || !strings.Contains(err.Error(), "upload_url") {
			t.Errorf("upload_url %q: got %v, want invalid upload_url", uploadURL, err)
		}
	}
}
