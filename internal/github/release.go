// Package github resolves GitHub release URLs and picks the release asset that
// matches the current platform.
package github

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
)

// Release identifies a GitHub release.
type Release struct {
	Owner string
	Repo  string
	Tag   string
}

// String renders the release as owner/repo@tag.
func (r Release) String() string {
	return fmt.Sprintf("%s/%s@%s", r.Owner, r.Repo, r.Tag)
}

// URL is the page a human would open for this release.
func (r Release) URL() string {
	return fmt.Sprintf("https://github.com/%s/%s/releases/tag/%s", r.Owner, r.Repo, r.Tag)
}

// RepoURL is the repository the release belongs to. A receipt records this
// rather than Release.URL, because an install from a release tracks the
// repository's latest release rather than the tag it happened to be built from.
func (r Release) RepoURL() string {
	return Repo{Owner: r.Owner, Name: r.Repo}.URL()
}

// LatestRelease finds the newest non-draft, non-prerelease release of repo.
//
// Args:
//
//	ctx: request context.
//	client: HTTP client to use; http.DefaultClient works.
//	repo: the repository to look up.
//
// Returns:
//
//	The latest release, or an error when the repository has published none.
func LatestRelease(ctx context.Context, client *http.Client, repo Repo) (Release, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/latest", repo.Owner, repo.Name)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return Release{}, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return Release{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusNotFound {
		return Release{}, fmt.Errorf("%s has no published release", repo)
	}
	if resp.StatusCode != http.StatusOK {
		return Release{}, fmt.Errorf("GitHub API returned %s for %s", resp.Status, repo)
	}

	var payload struct {
		TagName string `json:"tag_name"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return Release{}, err
	}
	if payload.TagName == "" {
		return Release{}, fmt.Errorf("%s has no published release", repo)
	}
	return Release{Owner: repo.Owner, Repo: repo.Name, Tag: payload.TagName}, nil
}

// Asset is a downloadable file attached to a release.
type Asset struct {
	Name string
	URL  string
	// Digest is the "sha256:<hex>" string GitHub computes for an uploaded
	// asset. It is empty for assets GitHub has not digested, in which case a
	// checksum file published alongside is the fallback (§6.1).
	Digest string
}

// ParseReleaseURL extracts the release identity from a URL like
// https://github.com/neovim/neovim/releases/tag/v0.12.2
func ParseReleaseURL(rawURL string) (Release, error) {
	repo, tag, err := ParseReleaseSource(rawURL)
	if err != nil {
		return Release{}, err
	}
	if tag == "" {
		return Release{}, fmt.Errorf("expected https://github.com/{owner}/{repo}/releases/tag/{tag}")
	}
	return Release{Owner: repo.Owner, Repo: repo.Name, Tag: tag}, nil
}

// ParseReleaseSource reads the repository and tag out of a release URL, in
// either of the two forms an installer records:
//
//	https://github.com/{owner}/{repo}/releases/tag/{tag}
//	https://github.com/{owner}/{repo}/releases/latest
//
// The tag is empty for the second form, which names whichever release is latest
// rather than a fixed one; the caller resolves it when it needs a tag.
//
// Args:
//
//	rawURL: the release URL, with or without a scheme.
//
// Returns:
//
//	The repository, the tag (empty for "latest"), or an error describing the
//	expected shapes.
func ParseReleaseSource(rawURL string) (Repo, string, error) {
	const shape = "expected https://github.com/{owner}/{repo}/releases/tag/{tag} or .../releases/latest"

	s, ok := trimGitHubPrefix(rawURL)
	if !ok {
		return Repo{}, "", fmt.Errorf("%s", shape)
	}

	parts := strings.Split(strings.TrimSuffix(s, "/"), "/")
	if len(parts) < 4 || parts[2] != "releases" {
		return Repo{}, "", fmt.Errorf("%s", shape)
	}
	if parts[0] == "" || parts[1] == "" {
		return Repo{}, "", fmt.Errorf("%s", shape)
	}
	repo := Repo{Owner: parts[0], Name: parts[1]}

	switch {
	case len(parts) == 4 && parts[3] == "latest":
		return repo, "", nil
	case len(parts) == 5 && parts[3] == "tag" && parts[4] != "":
		return repo, parts[4], nil
	default:
		return Repo{}, "", fmt.Errorf("%s", shape)
	}
}

// apiRelease is the subset of the GitHub release payload we use.
type apiRelease struct {
	Assets []struct {
		Name   string `json:"name"`
		URL    string `json:"browser_download_url"`
		Digest string `json:"digest"`
	} `json:"assets"`
}

// FetchAssets lists the assets attached to rel.
//
// Args:
//
//	ctx: request context.
//	client: HTTP client to use; http.DefaultClient works.
//	rel: the release to look up.
//
// Returns:
//
//	The release assets, or an error if the release cannot be read.
func FetchAssets(ctx context.Context, client *http.Client, rel Release) ([]Asset, error) {
	url := fmt.Sprintf("https://api.github.com/repos/%s/%s/releases/tags/%s", rel.Owner, rel.Repo, rel.Tag)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GitHub API returned %s for %s", resp.Status, rel)
	}

	var payload apiRelease
	if err := json.NewDecoder(resp.Body).Decode(&payload); err != nil {
		return nil, err
	}

	assets := make([]Asset, 0, len(payload.Assets))
	for _, a := range payload.Assets {
		assets = append(assets, Asset{Name: a.Name, URL: a.URL, Digest: a.Digest})
	}
	return assets, nil
}

// SelectAsset picks the asset for a platform from a release's assets, by
// reading the platform out of each file name.
//
// A name is read as whole tokens, not as a substring: a file must mention the
// host platform between separators. That is what stops "win" matching "darwin",
// and it means a name that mentions some other platform is rejected rather than
// installed.
//
// An axis (operating system, architecture) that a name says nothing about
// passes, since a name that mentions nothing cannot contradict anything. The
// token "any" is the explicit way to say so, as in tool-linux-any.tar.gz, and
// reads the same way; it exists so a name can state that it is portable.
//
// On macOS the architecture tokens universal and universal2 match both amd64 and
// arm64, because a universal binary runs on either.
//
// Args:
//
//	assets: assets from a release.
//	goos: target operating system, e.g. runtime.GOOS.
//	goarch: target architecture, e.g. runtime.GOARCH.
//
// Returns:
//
//	The best asset, or an error listing what the release does publish.
func SelectAsset(assets []Asset, goos, goarch string) (Asset, error) {
	hostOS := osAliases(goos)
	hostArch := archAliases(goos, goarch)

	best := Asset{}
	bestScore := -1

	for _, a := range assets {
		lower := strings.ToLower(a.Name)
		if hasAnySuffix(lower, skipSuffixes) || containsAny(lower, skipFragments) {
			continue
		}
		if !hasAnySuffix(lower, archiveExts) {
			continue
		}

		osOK, osNamed := axisMatch(lower, hostOS, osVocabulary)
		archOK, archNamed := axisMatch(lower, hostArch, archVocabulary)
		if !osOK || !archOK {
			continue
		}

		// A name that states the platform beats one that is silent or says
		// "any", which beats being silent about both.
		score := 0
		if osNamed {
			score += 2
		}
		if archNamed {
			score++
		}

		// Ties go to .tar.gz, which is the format the spec prefers.
		tar := strings.HasSuffix(lower, ".tar.gz")
		bestTar := strings.HasSuffix(strings.ToLower(best.Name), ".tar.gz")
		if score > bestScore || (score == bestScore && tar && !bestTar) {
			best = a
			bestScore = score
		}
	}

	if bestScore < 0 {
		return Asset{}, noAssetError(assets, goos, goarch)
	}
	return best, nil
}

// noAssetError names what the release publishes, so the reader can pick one by
// hand or fix the release's naming.
func noAssetError(assets []Asset, goos, goarch string) error {
	names := make([]string, 0, len(assets))
	for _, a := range assets {
		names = append(names, a.Name)
	}
	if len(names) == 0 {
		return fmt.Errorf("the release has no assets")
	}
	return fmt.Errorf("no asset matches %s/%s. This release publishes %s; install one directly with zap install <url>",
		goos, goarch, strings.Join(names, ", "))
}

// axisMatch reports whether a name is compatible with the host on one axis, and
// whether the name actually stated that axis.
//
// A name stating the host's value matches. A name stating a different value on
// the same axis does not: that is the case that used to install a darwin binary
// on a Windows host. A name stating nothing matches, but is reported as
// unnamed, so a name that does say where it belongs wins.
func axisMatch(name string, host, vocabulary []string) (ok, named bool) {
	if anyToken(name, host) {
		return true, true
	}
	for _, token := range vocabulary {
		if contains(host, token) {
			continue
		}
		if hasToken(name, token) {
			// Some other platform is named here, so this is not our asset.
			return false, false
		}
	}
	return true, false
}

// hasToken reports whether token appears in name as a whole word: the character
// before and after it must be missing or not a letter or digit. Substring
// matching is what let "win" match "darwin" and "x86" match "x86_64".
func hasToken(name, token string) bool {
	for from := 0; from+len(token) <= len(name); {
		i := strings.Index(name[from:], token)
		if i < 0 {
			return false
		}
		i += from
		before := i == 0 || !isWordByte(name[i-1])
		end := i + len(token)
		after := end == len(name) || !isWordByte(name[end])
		if before && after {
			return true
		}
		from = i + 1
	}
	return false
}

// isWordByte reports whether b continues a word, in which case a token cannot
// start or end inside it.
func isWordByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func anyToken(name string, tokens []string) bool {
	for _, t := range tokens {
		if hasToken(name, t) {
			return true
		}
	}
	return false
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

// files we can download and the installer can unpack (§6).
var archiveExts = []string{".tar.gz", ".tgz", ".zip"}

// Suffixes that indicate checksums, signatures or side files.
var skipSuffixes = []string{".sha256", ".sha256sum", ".sha512", ".md5", ".asc", ".sig", ".sbom", ".txt", ".json"}

// Name fragments that indicate source archives.
var skipFragments = []string{"source", "src"}

// osVocabulary is every operating-system token this tool knows, used to notice a
// name that belongs to a different platform. The host's own tokens come from
// osAliases.
var osVocabulary = []string{
	"linux", "darwin", "macos", "macosx", "osx", "windows", "win", "win32", "win64",
	"freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "illumos", "android", "ios",
}

// archVocabulary is every architecture token this tool knows.
var archVocabulary = []string{
	"amd64", "x86_64", "x64", "arm64", "aarch64", "i386", "386", "i686",
	"arm", "armv6", "armv7", "armv7l", "ppc64", "ppc64le", "s390x", "riscv64",
	"universal", "universal2",
}

// osAliases are the names a release may use for goos.
func osAliases(goos string) []string {
	switch goos {
	case "darwin":
		return []string{"darwin", "macos", "macosx", "osx"}
	case "windows":
		return []string{"windows", "win", "win32", "win64"}
	case "linux":
		return []string{"linux"}
	default:
		return []string{goos}
	}
}

// archAliases are the names a release may use for goarch. On macOS a universal
// binary is a binary for both amd64 and arm64, so those tokens are accepted on
// either.
func archAliases(goos, goarch string) []string {
	var arch []string
	switch goarch {
	case "amd64":
		arch = []string{"amd64", "x86_64", "x64"}
	case "arm64":
		arch = []string{"arm64", "aarch64"}
	case "386":
		arch = []string{"i386", "386", "i686"}
	case "arm":
		arch = []string{"arm", "armv6", "armv7", "armv7l"}
	default:
		arch = []string{goarch}
	}
	if goos == "darwin" && (goarch == "amd64" || goarch == "arm64") {
		arch = append(arch, "universal", "universal2")
	}
	return arch
}

func hasAnySuffix(s string, suffixes []string) bool {
	for _, suffix := range suffixes {
		if strings.HasSuffix(s, suffix) {
			return true
		}
	}
	return false
}

func containsAny(s string, fragments []string) bool {
	for _, fragment := range fragments {
		if strings.Contains(s, fragment) {
			return true
		}
	}
	return false
}
