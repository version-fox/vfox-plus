// Copyright 2026 Han Li and contributors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//   http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

// Package update checks for new releases of vfox-plus itself and downloads
// them, from GitHub or through a mirror prefix such as https://gh-proxy.org/.
//
// The source of truth is the GitHub releases of version-fox/vfox-plus:
// fetching https://api.github.com/repos/version-fox/vfox-plus/releases/latest
// gives the newest tag and its assets. Asset downloads go to
// https://github.com/version-fox/vfox-plus/releases/download/<tag>/<asset>,
// optionally prefixed with the mirror (for example
// https://gh-proxy.org/https://github.com/...), which is how the application
// updates where github.com is slow. Nothing here installs: the .deb is left
// for dpkg and the .msixbundle for the installer, so the GUI only downloads
// and verifies.
//
// The asset names below are the convention the packaging uses (see
// shared/tooling/internal/builddeb and buildmsix):
// vfox-plus_<version>_amd64.deb, vfox-plus_<version>_arm64.deb,
// vfox-plus_<version>_amd64.snap, vfox-plus-<version>-linux-x64.tar.gz,
// vfox-plus-<version>-linux-arm64.tar.gz, vfox-plus_<version>_x64.msix,
// vfox-plus_<version>_arm64.msix and vfox-plus_<version>.msixbundle. On Linux
// the file is the one of how the application was installed (see Installation):
// the .deb for a copy that dpkg owns, the .snap for one that snapd owns and the
// .tar.gz for the others; on Windows the per-architecture .msix is preferred and
// the .msixbundle is the fallback.
package update

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
)

// Repository is the GitHub repository releases are read from.
const Repository = "version-fox/vfox-plus"

// LatestAPI is the endpoint of the newest release.
const LatestAPI = "https://api.github.com/repos/" + Repository + "/releases/latest"

// Asset is one downloadable file of a release.
type Asset struct {
	// File name, for example vfox-plus_0.2.0_amd64.deb.
	Name string
	// Download URL on github.com.
	URL string
	// Size in bytes, when the API reports one.
	Size int64
	// Digest is the sha256 that GitHub publishes for the file: "sha256:" and 64
	// hex digits. A file is downloaded only when it has one, and kept only when
	// its bytes match it.
	Digest string
}

// Release is the newest release the API reports.
type Release struct {
	// Tag such as v0.2.0.
	Tag string
	// Title of the release.
	Name string
	// Page of the release on github.com.
	Page string
	// Body is the text of the release notes, as GitHub holds it: markdown.
	Body string
	// Assets of the release.
	Assets []Asset
}

// Version strips the leading v of the tag: v0.2.0 becomes 0.2.0.
func (r Release) Version() string { return strings.TrimPrefix(r.Tag, "v") }

// MaxNotes is the most characters of the notes of a release that the application shows; what is more is left to the page.
const MaxNotes = 4000

// Notes are the lines of the notes of the release, ready to show: the line ends of every system are the same, the comments of
// HTML that GitHub keeps in a body are gone, so are the blank lines at the ends and every blank line after another, and what is
// beyond MaxNotes characters is cut at a line, with a last line that says so (truncated). A first line that is longer than
// that is itself cut, at a character: the notes of a release that is written as one line are its first characters, and not
// none. An empty body has none.
func (r Release) Notes() (lines []string, truncated bool) {
	text := strings.ReplaceAll(strings.ReplaceAll(r.Body, "\r\n", "\n"), "\r", "\n")
	for {
		start := strings.Index(text, "<!--")
		if start < 0 {
			break
		}
		end := strings.Index(text[start:], "-->")
		if end < 0 {
			text = text[:start]
			break
		}
		text = text[:start] + text[start+end+3:]
	}
	size, blank := 0, true
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimRight(line, " \t")
		if line == "" {
			if blank {
				continue
			}
			blank = true
		} else {
			blank = false
		}
		size += utf8.RuneCountInString(line)
		if size > MaxNotes {
			truncated = true
			// Nothing comes before the first line, so that a cut at a line would leave no notes of a release that has them.
			if len(lines) == 0 {
				lines = append(lines, cutCharacters(line, MaxNotes))
			}
			break
		}
		lines = append(lines, line)
	}
	for len(lines) > 0 && lines[len(lines)-1] == "" {
		lines = lines[:len(lines)-1]
	}
	return lines, truncated
}

// cutCharacters is the first count characters of text, cut where a character ends and never inside one, without the spaces that
// the cut leaves at its end.
func cutCharacters(text string, count int) string {
	for i := range text {
		if count == 0 {
			return strings.TrimRight(text[:i], " \t")
		}
		count--
	}
	return text
}

// NewerThan reports whether the release is newer than current: by the numbers
// of their versions (core.CompareVersions), and a release is newer than a
// pre-release of it, as 0.2.0 is newer than 0.2.0-rc.1 (core.ComparePrereleases).
// A tag that is not a version never counts as newer.
func (r Release) NewerThan(current string) bool {
	version := r.Version()
	return cmp.Or(core.CompareVersions(version, current), core.ComparePrereleases(version, current)) > 0
}

// MirrorURL prefixes rawURL with the mirror prefix, for example
// https://gh-proxy.org/ + https://github.com/... An empty prefix returns
// the URL unchanged.
func MirrorURL(prefix, rawURL string) string {
	prefix = strings.TrimSpace(prefix)
	rawURL = strings.TrimSpace(rawURL)
	if prefix == "" || rawURL == "" {
		return rawURL
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix + rawURL
}

// HTTPSMirror is the mirror prefix as what no digest checks may go through it: the
// install script of vfox, which is piped into bash as it is, and the online directory of
// the profiles, whose files are checked against an index that comes the same way. That
// is an https address without a space or a control character, its scheme written as
// https whatever case it was given in (a scheme has none, RFC 3986), and "" for anything
// else: an http address, whose answers anyone on the path can change, an address of
// another scheme or of none, or no mirror. MirrorURL leaves an address as it is for "",
// so what is not checked then comes from its origin, over https. What GitHub publishes a
// digest for goes through any mirror instead (Download), since the digest that the API of
// GitHub gives over https decides whether it is kept.
func HTTPSMirror(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	scheme, rest, found := strings.Cut(prefix, "://")
	if !found || !strings.EqualFold(scheme, "https") || rest == "" ||
		strings.ContainsFunc(prefix, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return ""
	}
	return "https://" + rest
}

// ValidMirror reports whether prefix is one that can be saved as the mirror of the
// downloads from GitHub: no mirror, or an http or https address with a host and without a
// space or a control character, which MirrorURL can put in front of an address of GitHub.
// Which of these also serve what no digest checks is for HTTPSMirror to say.
func ValidMirror(prefix string) bool {
	prefix = strings.TrimSpace(prefix)
	if prefix == "" {
		return true
	}
	if strings.ContainsFunc(prefix, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) {
		return false
	}
	address, err := url.Parse(prefix)
	return err == nil && (address.Scheme == "http" || address.Scheme == "https") && address.Hostname() != ""
}

// Check asks the GitHub API for the newest release. apiURL defaults to
// LatestAPI when empty; client defaults to http.DefaultClient.
func Check(ctx context.Context, client *http.Client, apiURL string) (Release, error) {
	if client == nil {
		client = http.DefaultClient
	}
	if strings.TrimSpace(apiURL) == "" {
		apiURL = LatestAPI
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return Release{}, err
	}
	request.Header.Set("Accept", "application/vnd.github+json")
	response, err := client.Do(request)
	if err != nil {
		return Release{}, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return Release{}, fmt.Errorf("github api: %s", response.Status)
	}
	body, err := io.ReadAll(io.LimitReader(response.Body, 1<<20))
	if err != nil {
		return Release{}, err
	}
	var raw struct {
		TagName string `json:"tag_name"`
		Name    string `json:"name"`
		HTMLURL string `json:"html_url"`
		Body    string `json:"body"`
		Assets  []struct {
			Name               string `json:"name"`
			BrowserDownloadURL string `json:"browser_download_url"`
			Size               int64  `json:"size"`
			Digest             string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return Release{}, err
	}
	if strings.TrimSpace(raw.TagName) == "" {
		return Release{}, fmt.Errorf("github api: no tag_name")
	}
	release := Release{Tag: raw.TagName, Name: raw.Name, Page: raw.HTMLURL, Body: raw.Body}
	for _, asset := range raw.Assets {
		if asset.Name == "" || asset.BrowserDownloadURL == "" {
			continue
		}
		release.Assets = append(release.Assets, Asset{Name: asset.Name, URL: asset.BrowserDownloadURL, Size: asset.Size, Digest: asset.Digest})
	}
	return release, nil
}

// Installation is how a copy of the application came onto the computer, which
// decides the file that updates it: a package manager replaces the copy that it
// owns with its own kind of package, and a package of another kind would leave a
// second copy beside the first.
type Installation int

const (
	// Standalone is a copy that no package manager owns: the .tar.gz extracted
	// anywhere, or a build from source.
	Standalone Installation = iota
	// FromDeb is a copy that dpkg owns, installed from the .deb.
	FromDeb
	// FromSnap is a copy that snapd owns, installed from the .snap.
	FromSnap
)

// debDirectory is where the .deb puts the application (see
// shared/tooling/internal/builddeb).
const debDirectory = "/usr/lib/vfox-plus"

// DetectInstallation tells how the program at executable, the file of the running
// application, was installed on a machine of goos whose environment is
// environment. A program under the folder of its snap, which SNAP names, is of the
// snap; one in the folder of the .deb, of the .deb; any other is standalone. Only
// Linux has packages that the application finds out about: elsewhere every copy is
// standalone, and PlatformAsset does not ask.
func DetectInstallation(goos, executable string, environment map[string]string) Installation {
	if goos != "linux" || executable == "" {
		return Standalone
	}
	// The kernel appends this to the program of a process whose file was replaced,
	// as an update of the package does while the application runs.
	executable = path.Clean(strings.TrimSuffix(filepath.ToSlash(executable), " (deleted)"))
	if snap := path.Clean(environment["SNAP"]); environment["SNAP"] != "" && snap != "/" && isUnder(executable, snap) {
		return FromSnap
	}
	if isUnder(executable, debDirectory) {
		return FromDeb
	}
	return Standalone
}

// CurrentInstallation is how the running application was installed. It is told
// once, as it cannot change while the application runs.
func CurrentInstallation() Installation { return currentInstallation() }

var currentInstallation = sync.OnceValue(func() Installation {
	executable, err := os.Executable()
	if err != nil {
		return Standalone
	}
	return DetectInstallation(runtime.GOOS, executable, map[string]string{"SNAP": os.Getenv("SNAP")})
})

// isUnder reports whether file, a clean slash path, is inside folder.
func isUnder(file, folder string) bool {
	return strings.HasPrefix(file, strings.TrimSuffix(folder, "/")+"/")
}

// PlatformAsset picks the asset that updates a copy of the application that was
// installed as installation on the platform. On Linux that is the .deb of a copy
// that dpkg owns, the .snap of one of snapd and the .tar.gz of the others, each
// for the architecture, and no other file: the one of another kind would install
// a second copy. On Windows it is the .msix of the architecture, and the bundle
// when no package of the architecture matches.
func PlatformAsset(release Release, goos, goarch string, installation Installation) (Asset, bool) {
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	debArch := ""
	switch goarch {
	case "amd64":
		debArch = "amd64"
	case "arm64":
		debArch = "arm64"
	}
	msixArch := ""
	switch goarch {
	case "amd64":
		msixArch = "x64"
	case "arm64":
		msixArch = "arm64"
	}
	switch goos {
	case "linux":
		tarArch := ""
		switch goarch {
		case "amd64":
			tarArch = "x64"
		case "arm64":
			tarArch = "arm64"
		}
		for _, asset := range release.Assets {
			name := strings.ToLower(asset.Name)
			switch installation {
			case FromDeb:
				if debArch != "" && strings.HasSuffix(name, "_"+debArch+".deb") {
					return asset, true
				}
			case FromSnap:
				if debArch != "" && strings.HasSuffix(name, "_"+debArch+".snap") {
					return asset, true
				}
			default:
				if tarArch != "" && strings.HasSuffix(name, "linux-"+tarArch+".tar.gz") {
					return asset, true
				}
			}
		}
	case "windows":
		for _, asset := range release.Assets {
			name := strings.ToLower(asset.Name)
			if strings.HasSuffix(name, ".msix") && !strings.HasSuffix(name, ".msixbundle") && msixArch != "" && strings.Contains(name, "_"+msixArch+".msix") {
				return asset, true
			}
		}
		for _, asset := range release.Assets {
			if strings.HasSuffix(strings.ToLower(asset.Name), ".msixbundle") {
				return asset, true
			}
		}
	}
	return Asset{}, false
}

// errNoDigest refuses a file that GitHub publishes no usable sha256 for.
var errNoDigest = errors.New("the release publishes no sha256 digest for this file, so the file is not downloaded")

// maxDownload is the most bytes that a download takes, whatever the release says
// of the size of its file: the packages of a release are some tens of megabytes
// (the bundle of Windows, which holds two programs, the largest of them), so a
// gigabyte is far above any file and still a size that a disk has to spare. It is a
// variable so that a test can lower it.
var maxDownload int64 = 1 << 30

// Download fetches the asset into a new folder of directory (the temporary
// directory when it is empty), under the name that the asset has, and returns the
// path of the file. The name matters: apt takes no file that does not end in
// .deb, and Windows installs no package without its extension. The folder is the
// download's own and only the user may enter it, so that no other program replaces
// the file between the check and the installation. The bytes are written to a
// partial file first, which becomes the file of the asset only when it matches the
// digest GitHub publishes for it: a mirror is trusted with the transfer, never
// with the bytes. A transfer is cut as soon as it is more than the file can be:
// the size that the release gives the asset, else maxDownload, and a server that
// announces more is not read at all, so that a mirror that does not stop does not
// fill the disk before the digest is compared. A mirror that fails, sends more or
// serves bytes that do not match is followed by the direct download, and a download
// that does not match is removed with its folder. An asset without a digest is not
// downloaded at all. Progress reports the fraction downloaded when the size is
// known, -1 otherwise; it may be nil.
func Download(ctx context.Context, client *http.Client, asset Asset, mirrorPrefix, directory string, progress func(float64)) (string, error) {
	if client == nil {
		client = http.DefaultClient
	}
	want, err := parseDigest(asset.Digest)
	if err != nil {
		return "", err
	}
	name := fileName(asset)
	// The size is the release's word, which the digest backs; where it gives none
	// (or one that is not a size), the file is held to what a download may be.
	limit := maxDownload
	if asset.Size > 0 && asset.Size < limit {
		limit = asset.Size
	}
	// The mirror is tried first when one is configured, and direct otherwise.
	// MirrorURL returns the address unchanged without a prefix, so the prefix is
	// checked here: a direct download is never requested twice.
	if strings.TrimSpace(mirrorPrefix) != "" {
		if file, err := downloadOne(ctx, client, MirrorURL(mirrorPrefix, asset.URL), name, directory, want, limit, progress); err == nil {
			return file, nil
		}
	}
	return downloadOne(ctx, client, asset.URL, name, directory, want, limit, progress)
}

// fileName is the name that a downloaded asset keeps: the one that the release
// gives it, else the last part of its address, else a name of the application.
// Only a plain name is taken, never one with a folder in it, since it joins a path.
func fileName(asset Asset) string {
	candidates := []string{asset.Name}
	if parsed, err := url.Parse(asset.URL); err == nil {
		candidates = append(candidates, path.Base(parsed.Path))
	}
	for _, name := range candidates {
		if name != "" && name != "." && name != ".." && name == filepath.Base(name) && !strings.ContainsAny(name, "/\\\x00") {
			return name
		}
	}
	return "vfox-plus-update"
}

// parseDigest returns the hex part of a "sha256:" digest in lowercase. Anything
// else means the file cannot be verified, so it is refused.
func parseDigest(digest string) (string, error) {
	hexPart, ok := strings.CutPrefix(strings.TrimSpace(digest), "sha256:")
	if !ok || len(hexPart) != sha256.Size*2 {
		return "", errNoDigest
	}
	if _, err := hex.DecodeString(hexPart); err != nil {
		return "", errNoDigest
	}
	return strings.ToLower(hexPart), nil
}

// errTooLong refuses a download that is larger than its file can be.
var errTooLong = errors.New("the download is larger than the file can be")

// downloadOne downloads url into a new folder of directory, hashing the bytes as
// they are written, and keeps the file, as name, only when its sha256 is want. The
// file has no more than limit bytes: a server that announces more is not read, and
// one that sends more is cut off at the first byte past the limit, with nothing of
// the download left behind.
func downloadOne(ctx context.Context, client *http.Client, address, name, directory, want string, limit int64, progress func(float64)) (string, error) {
	if strings.TrimSpace(address) == "" {
		return "", fmt.Errorf("empty download url")
	}
	if directory == "" {
		directory = os.TempDir()
	}
	if err := os.MkdirAll(directory, 0o750); err != nil {
		return "", err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return "", err
	}
	response, err := client.Do(request)
	if err != nil {
		return "", err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return "", fmt.Errorf("download: %s", response.Status)
	}
	if response.ContentLength > limit {
		return "", fmt.Errorf("%w: the server announces %d bytes and the file has %d at most", errTooLong, response.ContentLength, limit)
	}
	folder, err := os.MkdirTemp(directory, "vfox-plus-update-")
	if err != nil {
		return "", err
	}
	kept := false
	defer func() {
		if !kept {
			_ = os.RemoveAll(folder)
		}
	}()
	// What is on its way is a partial file, which has the name of the asset only once it
	// matches.
	final := filepath.Join(folder, name)
	file, err := atomicfile.Create(final, atomicfile.Options{})
	if err != nil {
		return "", err
	}
	defer file.Discard()
	digest := sha256.New()
	writer := io.MultiWriter(file, digest)
	total := response.ContentLength
	var done int64
	buffer := make([]byte, 128*1024)
	// One byte more than the file can have, to tell a file that is too long from one that
	// is exactly as long as it can be.
	body := io.LimitReader(response.Body, limit+1)
	_, err = func() (int64, error) {
		for {
			n, readErr := body.Read(buffer)
			if n > 0 {
				if done+int64(n) > limit {
					return done, fmt.Errorf("%w: more than %d bytes arrived", errTooLong, limit)
				}
				if _, writeErr := writer.Write(buffer[:n]); writeErr != nil {
					return done, writeErr
				}
				done += int64(n)
				if progress != nil {
					if total > 0 {
						progress(float64(done) / float64(total))
					} else {
						progress(-1)
					}
				}
			}
			if readErr != nil {
				if readErr == io.EOF {
					return done, nil
				}
				return done, readErr
			}
		}
	}()
	if err != nil {
		return "", err
	}
	if got := hex.EncodeToString(digest.Sum(nil)); got != want {
		return "", fmt.Errorf("the download does not match the sha256 GitHub publishes: got %s, want %s", got, want)
	}
	// Only what matches has the name of the asset.
	if err := file.Commit(); err != nil {
		return "", err
	}
	kept = true
	return final, nil
}
