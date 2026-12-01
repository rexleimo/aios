package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	d "github.com/rexleimo/aios/packages/aios-native/cmd/aios-surfaces/application/distribution"
)

// GitHub reads public release facts and downloads the selected exact-tag asset.
// APIBase/Client exist for isolated transport fixtures, never environment relays.
type GitHub struct {
	Client                  *http.Client
	APIBase, Repo, Platform string
}
type asset struct {
	Name   string
	URL    string `json:"browser_download_url"`
	Digest string
	Size   int64
}
type release struct {
	Tag               string `json:"tag_name"`
	Draft, Prerelease bool
	Assets            []asset
}

func (g GitHub) client() *http.Client {
	if g.Client != nil {
		return g.Client
	}
	return &http.Client{Timeout: 2 * time.Minute}
}
func (g GitHub) endpoint(repo, suffix string) string {
	base := g.APIBase
	if base == "" {
		base = "https://api.github.com"
	}
	return strings.TrimRight(base, "/") + "/repos/" + repo + "/releases" + suffix
}
func (g GitHub) get(ctx context.Context, address string) (*http.Response, error) {
	u, err := url.Parse(address)
	if err != nil {
		return nil, err
	}
	if u.Scheme != "https" && !(g.APIBase != "" && u.Scheme == "http" && (u.Hostname() == "127.0.0.1" || u.Hostname() == "localhost" || u.Hostname() == "::1")) {
		return nil, fmt.Errorf("release transport requires HTTPS")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "aios-native")
	response, err := g.client().Do(req)
	if err != nil {
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		response.Body.Close()
		return nil, fmt.Errorf("release lookup HTTP %d", response.StatusCode)
	}
	return response, nil
}
func (g GitHub) List(ctx context.Context, repo string) ([]d.Release, error) {
	rows := []d.Release{}
	// Pagination avoids relying on GitHub's creation-time ordering for semver max.
	for page := 1; page <= 100; page++ {
		response, err := g.get(ctx, g.endpoint(repo, fmt.Sprintf("?per_page=100&page=%d", page)))
		if err != nil {
			return nil, err
		}
		var releases []release
		err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&releases)
		response.Body.Close()
		if err != nil {
			return nil, err
		}
		for _, r := range releases {
			rows = append(rows, d.Release{Tag: r.Tag, Version: strings.TrimPrefix(r.Tag, "v"), Draft: r.Draft, Prerelease: r.Prerelease})
		}
		if len(releases) < 100 {
			return rows, nil
		}
	}
	return nil, fmt.Errorf("release pagination limit exceeded")
}
func (g GitHub) Stage(ctx context.Context, selected d.Release, stage string) error {
	repo := g.Repo
	if repo == "" {
		repo = "rexleimo/aios"
	}
	response, err := g.get(ctx, g.endpoint(repo, "/tags/"+url.PathEscape(selected.Tag)))
	if err != nil {
		return err
	}
	var r release
	err = json.NewDecoder(io.LimitReader(response.Body, 8<<20)).Decode(&r)
	response.Body.Close()
	if err != nil {
		return err
	}
	if r.Tag != selected.Tag || r.Prerelease || r.Draft {
		return fmt.Errorf("release identity changed before staging")
	}
	platform := g.Platform
	if platform == "" {
		platform = runtime.GOOS
	}
	name := "aios.tar.gz"
	if platform == "windows" || platform == "win32" {
		name = "aios.zip"
	}
	var chosen *asset
	for i := range r.Assets {
		if r.Assets[i].Name == name {
			if chosen != nil {
				return fmt.Errorf("duplicate release asset %s", name)
			}
			chosen = &r.Assets[i]
		}
	}
	if chosen == nil {
		return fmt.Errorf("release asset unavailable: %s", name)
	}
	digest := strings.TrimPrefix(chosen.Digest, "sha256:")
	if len(digest) != 64 {
		return fmt.Errorf("release asset requires authenticated SHA256 digest")
	}
	if _, err = hex.DecodeString(digest); err != nil {
		return fmt.Errorf("invalid release asset digest: %w", err)
	}
	if chosen.Size <= 0 || chosen.Size > 2<<30 {
		return fmt.Errorf("invalid release asset size")
	}
	response, err = g.get(ctx, chosen.URL)
	if err != nil {
		return err
	}
	defer response.Body.Close()
	archive, err := os.CreateTemp(filepath.Dir(stage), "aios-native-archive-")
	if err != nil {
		return err
	}
	defer os.Remove(archive.Name())
	hash := sha256.New()
	written, copyErr := io.Copy(io.MultiWriter(archive, hash), io.LimitReader(response.Body, chosen.Size+1))
	closeErr := archive.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if written != chosen.Size || hex.EncodeToString(hash.Sum(nil)) != digest {
		return fmt.Errorf("release asset SHA256/size mismatch")
	}
	if err = extract(ctx, archive.Name(), stage, name); err != nil {
		return err
	}
	version, err := os.ReadFile(filepath.Join(stage, "VERSION"))
	if err != nil {
		return err
	}
	if strings.TrimSpace(string(version)) != selected.Version {
		return fmt.Errorf("release VERSION does not match selected tag")
	}
	return nil
}
