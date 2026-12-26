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

package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"
)

// A release is newer by the numbers of its version, and newer than a pre-release of it; a tag that is no version never
// is (the order itself is core.CompareVersions' and core.ComparePrereleases').
func TestNewerThanFollowsTheNumbersAndThePrereleases(t *testing.T) {
	for _, c := range []struct {
		tag, current string
		want         bool
	}{
		{"v0.2.0", "0.1.0", true},
		{"v0.10.0", "0.2.0", true},
		{"v0.2.0", "0.2.0-rc.1", true},
		{"v0.2.0-rc.2", "0.2.0-rc.1", true},
		{"v0.2.0", "", true},
		{"v0.2.0", "0.2.0", false},
		{"0.2.0", "0.2.0", false},
		{"v0.1.0", "0.2.0", false},
		{"v0.2.0-rc.1", "0.2.0", false},
		{"nightly", "0.1.0", false},
		{"nightly", "", false},
	} {
		if got := (Release{Tag: c.tag}).NewerThan(c.current); got != c.want {
			t.Errorf("%s newer than %q = %v, want %v", c.tag, c.current, got, c.want)
		}
	}
}

func TestCheckReadsGitHubAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","name":"0.2.0","html_url":"https://github.com/version-fox/vfox-plus/releases/tag/v0.2.0",` +
			`"assets":[{"name":"vfox-plus_0.2.0_amd64.deb","browser_download_url":"https://github.com/version-fox/vfox-plus/releases/download/v0.2.0/vfox-plus_0.2.0_amd64.deb","size":10}]}`))
	}))
	defer server.Close()
	release, err := Check(context.Background(), server.Client(), server.URL)
	if err != nil || release.Tag != "v0.2.0" || len(release.Assets) != 1 {
		t.Fatalf("got %+v, %v", release, err)
	}
	if !release.NewerThan("0.1.0") || release.NewerThan("0.2.0") {
		t.Errorf("newer check wrong for %+v", release)
	}
	if asset, ok := PlatformAsset(release, "linux", "amd64", FromDeb); !ok || !strings.HasSuffix(asset.Name, ".deb") {
		t.Errorf("no linux asset: %+v", release.Assets)
	}
}

// The file that updates the application is the one of the package manager that owns it:
// the .deb for dpkg, the .snap for snapd, and the .tar.gz for a copy that nothing owns.
// The file of another kind would install a second copy beside the first.
func TestPlatformAssetFollowsHowTheApplicationWasInstalled(t *testing.T) {
	release := Release{Tag: "v0.2.0", Assets: []Asset{
		{Name: "vfox-plus-0.2.0-linux-x64.tar.gz", URL: "https://example.com/a.tar.gz"},
		{Name: "vfox-plus_0.2.0_amd64.snap", URL: "https://example.com/a.snap"},
		{Name: "vfox-plus_0.2.0_amd64.deb", URL: "https://example.com/a.deb"},
		{Name: "vfox-plus-0.2.0-linux-arm64.tar.gz", URL: "https://example.com/arm.tar.gz"},
		{Name: "vfox-plus_0.2.0_arm64.deb", URL: "https://example.com/arm.deb"},
		{Name: "vfox-plus_0.2.0.apk", URL: "https://example.com/a.apk"},
	}}
	for _, c := range []struct {
		goarch       string
		installation Installation
		want         string
	}{
		{"amd64", FromDeb, "vfox-plus_0.2.0_amd64.deb"},
		{"amd64", FromSnap, "vfox-plus_0.2.0_amd64.snap"},
		{"amd64", Standalone, "vfox-plus-0.2.0-linux-x64.tar.gz"},
		{"arm64", FromDeb, "vfox-plus_0.2.0_arm64.deb"},
		{"arm64", FromSnap, ""}, // There is no snap for arm64.
		{"arm64", Standalone, "vfox-plus-0.2.0-linux-arm64.tar.gz"},
		{"386", FromDeb, ""},
		{"386", FromSnap, ""},
		{"386", Standalone, ""},
	} {
		asset, ok := PlatformAsset(release, "linux", c.goarch, c.installation)
		if c.want == "" && ok || asset.Name != c.want {
			t.Errorf("%s, installation %d: %+v, want %q", c.goarch, c.installation, asset, c.want)
		}
	}
	// A kind that the release has no file for gets none, not the file of another kind.
	for _, c := range []struct {
		name         string
		installation Installation
		assets       []Asset
	}{
		{"tarball for a deb", FromDeb, []Asset{{Name: "vfox-plus-0.2.0-linux-x64.tar.gz"}, {Name: "vfox-plus_0.2.0_amd64.snap"}}},
		{"deb for a snap", FromSnap, []Asset{{Name: "vfox-plus_0.2.0_amd64.deb"}, {Name: "vfox-plus-0.2.0-linux-x64.tar.gz"}}},
		{"deb for a standalone copy", Standalone, []Asset{{Name: "vfox-plus_0.2.0_amd64.deb"}, {Name: "vfox-plus_0.2.0_amd64.snap"}}},
	} {
		if asset, ok := PlatformAsset(Release{Tag: "v0.2.0", Assets: c.assets}, "linux", "amd64", c.installation); ok {
			t.Errorf("%s: offered %+v", c.name, asset)
		}
	}
	// Windows has one kind of package, whatever Installation says.
	for _, installation := range []Installation{Standalone, FromDeb, FromSnap} {
		if asset, ok := PlatformAsset(Release{Tag: "v0.2.0", Assets: []Asset{
			{Name: "vfox-plus_0.2.0.msixbundle", URL: "https://example.com/a.msixbundle"},
			{Name: "vfox-plus_0.2.0_arm64.msix", URL: "https://example.com/arm.msix"},
			{Name: "vfox-plus_0.2.0_x64.msix", URL: "https://example.com/x64.msix"},
		}}, "windows", "amd64", installation); !ok || asset.Name != "vfox-plus_0.2.0_x64.msix" {
			t.Errorf("the msix of the architecture is preferred: %+v", asset)
		}
		if asset, ok := PlatformAsset(Release{Tag: "v0.2.0", Assets: []Asset{
			{Name: "vfox-plus_0.2.0.msixbundle", URL: "https://example.com/a.msixbundle"},
		}}, "windows", "amd64", installation); !ok || !strings.HasSuffix(asset.Name, ".msixbundle") {
			t.Errorf("bundle is the windows fallback: %+v", asset)
		}
	}
	if _, ok := PlatformAsset(release, "darwin", "arm64", Standalone); ok {
		t.Error("there is no package for macOS")
	}
}

// The program of a test is built where no package puts the application, and the
// answer does not change while it runs.
func TestTheRunningProgramIsNoInstalledCopy(t *testing.T) {
	for range 2 {
		if got := CurrentInstallation(); got != Standalone {
			t.Errorf("the installation of the test program is %d", got)
		}
	}
}

// How a copy was installed is told by where its program is.
func TestDetectInstallation(t *testing.T) {
	snap := map[string]string{"SNAP": "/snap/vfox-plus/12"}
	for _, c := range []struct {
		name        string
		goos        string
		executable  string
		environment map[string]string
		want        Installation
	}{
		{"the deb", "linux", "/usr/lib/vfox-plus/vfox-plus", nil, FromDeb},
		{"the deb, replaced while it runs", "linux", "/usr/lib/vfox-plus/vfox-plus (deleted)", nil, FromDeb},
		{"the deb, with a snap around the shell", "linux", "/usr/lib/vfox-plus/vfox-plus", map[string]string{"SNAP": "/snap/code/200"}, FromDeb},
		{"the snap", "linux", "/snap/vfox-plus/12/usr/lib/vfox-plus/vfox-plus", snap, FromSnap},
		{"the snap, replaced while it runs", "linux", "/snap/vfox-plus/12/usr/lib/vfox-plus/vfox-plus (deleted)", snap, FromSnap},
		{"the snap of another revision", "linux", "/snap/vfox-plus/123/usr/lib/vfox-plus/vfox-plus", snap, Standalone},
		{"a snap that is not told", "linux", "/snap/vfox-plus/12/usr/lib/vfox-plus/vfox-plus", nil, Standalone},
		{"a tarball started from a terminal of a snap", "linux", "/home/me/vfox-plus/vfox-plus", map[string]string{"SNAP": "/snap/code/200"}, Standalone},
		{"a folder that is called as the deb's", "linux", "/usr/lib/vfox-plusx/vfox-plus", nil, Standalone},
		{"the folder of the deb itself", "linux", "/usr/lib/vfox-plus", nil, Standalone},
		{"a path that leaves the folder of the deb", "linux", "/usr/lib/vfox-plus/../x/vfox-plus", nil, Standalone},
		{"a tarball", "linux", "/home/me/Downloads/vfox-plus/vfox-plus", nil, Standalone},
		{"a copy of /usr/local", "linux", "/usr/local/bin/vfox-plus", nil, Standalone},
		{"a snap that is the root", "linux", "/home/me/vfox-plus", map[string]string{"SNAP": "/"}, Standalone},
		{"no program", "linux", "", snap, Standalone},
		{"Windows", "windows", `C:\Program Files\WindowsApps\dev.vfox.VfoxPlus\vfox-plus.exe`, nil, Standalone},
		{"macOS", "darwin", "/usr/lib/vfox-plus/vfox-plus", nil, Standalone},
	} {
		if got := DetectInstallation(c.goos, c.executable, c.environment); got != c.want {
			t.Errorf("%s: %d, want %d", c.name, got, c.want)
		}
	}
}

func TestMirrorURL(t *testing.T) {
	raw := "https://github.com/version-fox/vfox-plus/releases/download/v0.2.0/vfox-plus_0.2.0_amd64.deb"
	if got := MirrorURL("https://gh-proxy.org/", raw); got != "https://gh-proxy.org/"+raw {
		t.Errorf("got %q", got)
	}
	if got := MirrorURL("", raw); got != raw {
		t.Errorf("got %q", got)
	}
}

// What no digest checks goes through the mirror only where it is an https address; for anything else the rule gives no
// mirror, and the address is that of the origin.
func TestHTTPSMirrorIsTheMirrorOfWhatNoDigestChecks(t *testing.T) {
	const raw = "https://raw.githubusercontent.com/version-fox/vfox/v1.1.0/install.sh"
	for _, c := range []struct{ mirror, want string }{
		{"https://gh-proxy.org/", "https://gh-proxy.org/"},
		{" https://gh-proxy.org ", "https://gh-proxy.org"},
		{"https://proxy.lan:8443/gh/", "https://proxy.lan:8443/gh/"},
		// A scheme has no case (RFC 3986), and is written as https.
		{"HTTPS://gh-proxy.org/", "https://gh-proxy.org/"},
		{"Https://gh-proxy.org/", "https://gh-proxy.org/"},
		// An http address, whose answers anyone on the path can change.
		{"http://gh-proxy.org/", ""}, {"HTTP://gh-proxy.org/", ""}, {" http://proxy.lan:8080/gh/ ", ""},
		// No scheme, or another one.
		{"gh-proxy.org", ""}, {"gh-proxy.org/https://x", ""}, {"ftp://gh-proxy.org/", ""}, {"file:///tmp/", ""},
		{"https:/gh-proxy.org/", ""}, {"https://", ""},
		// A space or a control character, which no address has.
		{"https://m.example/a b", ""}, {"https://m.example/a\tb", ""}, {"https://m.example/a\nb", ""},
		// No mirror.
		{"", ""}, {"   ", ""},
	} {
		got := HTTPSMirror(c.mirror)
		if got != c.want {
			t.Errorf("HTTPSMirror(%q) = %q, want %q", c.mirror, got, c.want)
		}
		if address := MirrorURL(got, raw); c.want == "" && address != raw || c.want != "" && !strings.HasPrefix(address, "https://") {
			t.Errorf("%q: the address is %q", c.mirror, address)
		}
	}
}

// A mirror that can be saved is none, or an http or https address that MirrorURL can put in front of one of GitHub: what
// is no address was saved too, and the downloads then went to GitHub without a word.
func TestValidMirrorIsNoneOrAWebAddress(t *testing.T) {
	for _, mirror := range []string{
		"", "   ", "https://gh-proxy.org/", " https://gh-proxy.org ", "HTTPS://gh-proxy.org/", "http://gh-proxy.org/",
		"https://proxy.lan:8443/gh/", "http://[::1]:8080/", "https://proxy.example/?url=",
	} {
		if !ValidMirror(mirror) {
			t.Errorf("ValidMirror(%q) = false", mirror)
		}
	}
	for _, mirror := range []string{
		"gh-proxy.org", "gh-proxy.org/https://x", "localhost:8080", "ftp://gh-proxy.org/", "file:///tmp/",
		"https://", "http://:80", "https:/gh-proxy.org/", "https:gh-proxy.org", "https://m.example/a b",
		"https://m.example/a\tb", "https://gh proxy.org/", "https://gh-proxy.org/\x00",
	} {
		if ValidMirror(mirror) {
			t.Errorf("ValidMirror(%q) = true", mirror)
		}
	}
}

// What GitHub publishes a digest for goes through any mirror, an http one too: the digest decides whether it is kept, and
// GitHub is not asked when the mirror serves the file.
func TestDownloadGoesThroughAnHTTPMirror(t *testing.T) {
	var direct, mirrored atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		direct.Add(1)
		_, _ = w.Write([]byte("payload"))
	}))
	defer origin.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mirrored.Add(1)
		_, _ = w.Write([]byte("payload"))
	}))
	defer mirror.Close()
	asset := Asset{Name: "file.deb", URL: origin.URL + "/file.deb", Digest: payloadDigest}
	path, err := Download(context.Background(), origin.Client(), asset, mirror.URL+"/", t.TempDir(), nil)
	if err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "payload" { //nolint:gosec // The downloaded file.
		t.Fatalf("got %q, %v", content, err)
	}
	if direct.Load() != 0 || mirrored.Load() != 1 {
		t.Errorf("GitHub was asked %d times and the http mirror %d, want 0 and 1", direct.Load(), mirrored.Load())
	}
}

// payloadDigest is the digest GitHub publishes for a file whose content is "payload".
var payloadDigest = func() string {
	sum := sha256.Sum256([]byte("payload"))
	return "sha256:" + hex.EncodeToString(sum[:])
}()

func TestDownloadFallsBackToDirect(t *testing.T) {
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer direct.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "gone", http.StatusBadGateway)
	}))
	defer mirror.Close()
	// The mirror prefix points at a failing server; download falls back to direct.
	directory := t.TempDir()
	asset := Asset{Name: "file.deb", URL: direct.URL + "/file.deb", Digest: payloadDigest}
	path, err := Download(context.Background(), direct.Client(), asset, mirror.URL+"/", directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path) //nolint:gosec // The path is the downloaded file.
	if err != nil || string(content) != "payload" {
		t.Fatalf("got %q, %v", content, err)
	}
	if filepath.Base(path) != "file.deb" {
		t.Errorf("keeps the file name: %q", path)
	}
}

// The file keeps the name of its asset, which apt and the installer of Windows go by,
// in a folder of its own that no one else enters.
func TestDownloadKeepsTheNameOfTheAssetInAFolderOfItsOwn(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()
	directory := t.TempDir()
	// The address does not say the name: a mirror may answer for it with another one.
	asset := Asset{Name: "vfox-plus_0.2.0_amd64.deb", URL: server.URL + "/download/12345", Digest: payloadDigest}
	var folders []string
	for range 2 {
		path, err := Download(context.Background(), server.Client(), asset, "", directory, nil)
		if err != nil {
			t.Fatal(err)
		}
		if filepath.Base(path) != "vfox-plus_0.2.0_amd64.deb" || filepath.Ext(path) != ".deb" {
			t.Errorf("the file is called %q", filepath.Base(path))
		}
		folder := filepath.Dir(path)
		if filepath.Dir(folder) != directory {
			t.Errorf("%q is not in a folder of %q", path, directory)
		}
		if entries, err := os.ReadDir(folder); err != nil || len(entries) != 1 {
			t.Errorf("the folder holds %v (%v), want the file alone", entries, err)
		}
		if runtime.GOOS != "windows" {
			if info, err := os.Stat(folder); err != nil || info.Mode().Perm() != 0o700 {
				t.Errorf("the folder may be entered by %v (%v), want its user alone", info.Mode().Perm(), err)
			}
		}
		if content, err := os.ReadFile(path); err != nil || string(content) != "payload" { //nolint:gosec // The downloaded file.
			t.Errorf("got %q, %v", content, err)
		}
		folders = append(folders, folder)
	}
	if folders[0] == folders[1] {
		t.Errorf("two downloads share the folder %q", folders[0])
	}
}

// What is on its way has no name of the asset: a file that is cut short, by a lost
// connection or a quit, is no .deb that looks whole.
func TestDownloadGivesTheNameOfTheAssetOnlyToAFileThatMatches(t *testing.T) {
	half, resume := make(chan struct{}), make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("pay"))
		w.(http.Flusher).Flush()
		close(half)
		<-resume
		_, _ = w.Write([]byte("load"))
	}))
	defer server.Close()
	directory := t.TempDir()
	done := make(chan error, 1)
	var path string
	go func() {
		var err error
		path, err = Download(context.Background(), server.Client(), Asset{Name: "file.deb", URL: server.URL + "/file.deb", Digest: payloadDigest}, "", directory, nil)
		done <- err
	}()
	<-half
	// The write of the first bytes is not synchronous with the read of the server.
	var names []string
	for range 200 {
		names = names[:0]
		_ = filepath.WalkDir(directory, func(file string, entry os.DirEntry, err error) error {
			if err == nil && !entry.IsDir() {
				names = append(names, entry.Name())
			}
			return nil
		})
		if len(names) > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if len(names) != 1 || names[0] == "file.deb" {
		t.Errorf("while it is on its way the files are %v, want a partial one", names)
	}
	close(resume)
	if err := <-done; err != nil || filepath.Base(path) != "file.deb" {
		t.Fatalf("%q, %v", path, err)
	}
	if entries, _ := os.ReadDir(filepath.Dir(path)); len(entries) != 1 {
		t.Errorf("the partial file is left: %v", entries)
	}
}

// The name joins a path, so a name that holds a folder, or is none, is not the file's.
func TestDownloadTakesNoFolderForAName(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()
	for _, c := range []struct{ name, address, want string }{
		{"../../evil.deb", "/file.deb", "file.deb"},
		{"a/b.deb", "/file.deb", "file.deb"},
		{`a\b.deb`, "/file.deb", "file.deb"},
		{"..", "/file.deb", "file.deb"},
		{".", "/file.deb", "file.deb"},
		{"", "/file.deb", "file.deb"},
		{"", "/", "vfox-plus-update"},
		{"..", "/..", "vfox-plus-update"},
		{"a\x00b.deb", "/", "vfox-plus-update"},
		{"vfox-plus_0.2.0_amd64.deb", "/other.deb", "vfox-plus_0.2.0_amd64.deb"},
	} {
		directory := t.TempDir()
		path, err := Download(context.Background(), server.Client(), Asset{Name: c.name, URL: server.URL + c.address, Digest: payloadDigest}, "", directory, nil)
		if err != nil {
			t.Errorf("%q: %v", c.name, err)
			continue
		}
		if relative, err := filepath.Rel(directory, path); err != nil || strings.HasPrefix(relative, "..") || filepath.Base(path) != c.want {
			t.Errorf("%q at %q: the file is %q, want %q in the directory", c.name, c.address, path, c.want)
		}
	}
}

func TestDownloadWithoutMirrorAsksOnce(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		http.Error(w, "gone", http.StatusInternalServerError)
	}))
	defer server.Close()
	asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Digest: payloadDigest}
	if _, err := Download(context.Background(), server.Client(), asset, "", t.TempDir(), nil); err == nil {
		t.Fatal("a failing server downloaded a file")
	}
	if n := requests.Load(); n != 1 {
		t.Fatalf("the server was asked %d times with no mirror, want once", n)
	}
}

func TestDownloadRefusesAnAssetWithoutAUsableDigest(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		_, _ = w.Write([]byte("payload"))
	}))
	defer server.Close()
	for _, digest := range []string{"", "md5:0123", "sha256:xyz", "sha256:" + strings.Repeat("0", 63)} {
		asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Digest: digest}
		if path, err := Download(context.Background(), server.Client(), asset, "", t.TempDir(), nil); err == nil {
			t.Errorf("digest %q: downloaded %s, want a refusal", digest, path)
		}
	}
	if n := requests.Load(); n != 0 {
		t.Fatalf("the server was asked %d times for assets without a digest, want none", n)
	}
}

func TestDownloadKeepsOnlyAFileThatMatchesTheDigest(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("tampered"))
	}))
	defer server.Close()
	directory := t.TempDir()
	asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Digest: payloadDigest}
	if path, err := Download(context.Background(), server.Client(), asset, "", directory, nil); err == nil {
		t.Fatalf("downloaded %s from a server that serves other bytes", path)
	}
	entries, err := os.ReadDir(directory)
	if err != nil || len(entries) != 0 {
		t.Fatalf("the file that did not match was kept: %v, %v", entries, err)
	}
}

func TestDownloadDoesNotKeepATamperedMirror(t *testing.T) {
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer direct.Close()
	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A mirror that answers 200 with other bytes must not be kept.
		_, _ = w.Write([]byte("tampered"))
	}))
	defer mirror.Close()
	directory := t.TempDir()
	asset := Asset{Name: "file.deb", URL: direct.URL + "/file.deb", Digest: payloadDigest}
	path, err := Download(context.Background(), direct.Client(), asset, mirror.URL+"/", directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(path) //nolint:gosec // The path is the downloaded file.
	if err != nil || string(content) != "payload" {
		t.Fatalf("got %q, %v; want the direct download", content, err)
	}
	if entries, _ := os.ReadDir(directory); len(entries) != 1 {
		t.Fatalf("%d files are left in the directory, want the one download", len(entries))
	}
}

// countingTransport counts the bytes that the program takes from the bodies of the
// responses: what a download writes to the disk, and the most that it can write.
type countingTransport struct {
	read *atomic.Int64
}

func (c countingTransport) RoundTrip(request *http.Request) (*http.Response, error) {
	response, err := http.DefaultTransport.RoundTrip(request)
	if err == nil {
		response.Body = &countingBody{ReadCloser: response.Body, read: c.read}
	}
	return response, err
}

type countingBody struct {
	io.ReadCloser
	read *atomic.Int64
}

func (b *countingBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	b.read.Add(int64(n))
	return n, err
}

// neverStops is a server that sends 32 KiB at a time until the client has gone, or
// until valve bytes are sent, which only keeps a download that nothing cuts off from
// filling the disk of whoever runs the test.
func neverStops(t *testing.T, valve int64) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := make([]byte, 32<<10)
		for sent := int64(0); sent < valve; sent += int64(len(chunk)) {
			if _, err := w.Write(chunk); err != nil || r.Context().Err() != nil {
				return
			}
			w.(http.Flusher).Flush()
		}
	}))
	t.Cleanup(server.Close)
	return server
}

// A server that does not stop does not fill the disk: the transfer is cut as soon as it is more than the file that
// the release announced, and nothing of it is left. Before, it ran until the context ended (30 minutes for the
// application): a mirror of the settings that never stops would have filled the disk of the person who set it, and the digest was
// compared after the last byte.
func TestDownloadIsCutAtTheSizeThatTheReleaseAnnounced(t *testing.T) {
	server := neverStops(t, 16<<20)
	var read atomic.Int64
	client := &http.Client{Transport: countingTransport{read: &read}}
	directory := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Size: 1024, Digest: payloadDigest}
	path, err := Download(ctx, client, asset, "", directory, nil)
	if !errors.Is(err, errTooLong) {
		t.Fatalf("an endless server gave %q, %v; want %v", path, err, errTooLong)
	}
	if got := read.Load(); got > asset.Size+1 {
		t.Errorf("%d bytes were taken from a file of %d", got, asset.Size)
	}
	if entries, err := os.ReadDir(directory); err != nil || len(entries) != 0 {
		t.Errorf("what was downloaded is left: %v, %v", entries, err)
	}
}

// A server that says how long its file is, and says more than the release, is not read at all.
func TestDownloadRefusesAServerThatAnnouncesMoreThanTheFile(t *testing.T) {
	released := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Length", "5000")
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		// The body follows only when the client is still there for it.
		select {
		case <-r.Context().Done():
		case <-released:
			_, _ = w.Write(make([]byte, 5000))
		}
	}))
	defer server.Close()
	defer close(released)
	var read atomic.Int64
	client := &http.Client{Transport: countingTransport{read: &read}}
	directory := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Size: 1024, Digest: payloadDigest}
	if path, err := Download(ctx, client, asset, "", directory, nil); !errors.Is(err, errTooLong) {
		t.Fatalf("a server that announces 5000 bytes of a file of 1024 gave %q, %v; want %v", path, err, errTooLong)
	}
	if got := read.Load(); got != 0 {
		t.Errorf("%d bytes were taken from a response that is refused by its header", got)
	}
	if entries, _ := os.ReadDir(directory); len(entries) != 0 {
		t.Errorf("a folder is left: %v", entries)
	}
}

// An asset whose size the release does not give is held to what a download may be.
func TestDownloadWithoutASizeIsCutAtTheMostThatADownloadMayBe(t *testing.T) {
	previous := maxDownload
	maxDownload = 4096
	t.Cleanup(func() { maxDownload = previous })
	server := neverStops(t, 16<<20)
	for name, size := range map[string]int64{"no size": 0, "a size that is none": -1, "a size above the most": 1 << 40} {
		t.Run(name, func(t *testing.T) {
			var read atomic.Int64
			client := &http.Client{Transport: countingTransport{read: &read}}
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			asset := Asset{Name: "file.deb", URL: server.URL + "/file.deb", Size: size, Digest: payloadDigest}
			if path, err := Download(ctx, client, asset, "", t.TempDir(), nil); !errors.Is(err, errTooLong) {
				t.Fatalf("an endless server gave %q, %v; want %v", path, err, errTooLong)
			}
			if got := read.Load(); got > maxDownload+1 {
				t.Errorf("%d bytes were taken, the most is %d", got, maxDownload)
			}
		})
	}
}

// The size is a limit and no more than that: the file that has exactly the announced size is downloaded, one byte
// more than it is not, and the digest alone decides what is kept of what is within it.
func TestDownloadOfExactlyTheAnnouncedSizeIsKept(t *testing.T) {
	// The length of the file is announced in the header, or it is not and the body ends the transfer.
	for _, chunked := range []bool{false, true} {
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, _ = w.Write([]byte("pay"))
			if chunked {
				w.(http.Flusher).Flush()
			}
			_, _ = w.Write([]byte("load"))
		}))
		defer server.Close()
		for _, c := range []struct {
			name    string
			size    int64
			kept    bool
			tooLong bool
		}{
			{"as announced", 7, true, false},
			{"one byte more than announced", 6, false, true},
			{"a size that is not the one of the file, whose digest matches", 8, true, false},
		} {
			name := fmt.Sprintf("%s, chunked %t", c.name, chunked)
			directory := t.TempDir()
			var fractions []float64
			path, err := Download(context.Background(), server.Client(), Asset{Name: "file.deb", URL: server.URL + "/file.deb", Size: c.size, Digest: payloadDigest},
				"", directory, func(fraction float64) { fractions = append(fractions, fraction) })
			if c.kept != (err == nil) || errors.Is(err, errTooLong) != c.tooLong {
				t.Errorf("%s: %q, %v", name, path, err)
			}
			if entries, _ := os.ReadDir(directory); c.kept != (len(entries) == 1) {
				t.Errorf("%s: the directory holds %v", name, entries)
			}
			if c.kept && !chunked && (len(fractions) == 0 || fractions[len(fractions)-1] != 1) {
				t.Errorf("%s: the progress is %v, want it to end at 1", name, fractions)
			}
		}
	}
}

// A mirror that sends too much is followed by the direct download, as one that fails is.
func TestDownloadFallsBackToDirectFromAMirrorThatDoesNotStop(t *testing.T) {
	direct := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("payload"))
	}))
	defer direct.Close()
	mirror := neverStops(t, 16<<20)
	directory := t.TempDir()
	asset := Asset{Name: "file.deb", URL: direct.URL + "/file.deb", Size: 7, Digest: payloadDigest}
	path, err := Download(context.Background(), direct.Client(), asset, mirror.URL+"/", directory, nil)
	if err != nil {
		t.Fatal(err)
	}
	if content, err := os.ReadFile(path); err != nil || string(content) != "payload" { //nolint:gosec // The downloaded file.
		t.Fatalf("got %q, %v; want the direct download", content, err)
	}
	if entries, _ := os.ReadDir(directory); len(entries) != 1 {
		t.Fatalf("%d folders are left in the directory, want the one download", len(entries))
	}
}

func TestCheckReadsTheDigestOfEachAsset(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","assets":[{"name":"vfox-plus_0.2.0_amd64.deb",` +
			`"browser_download_url":"https://github.com/version-fox/vfox-plus/releases/download/v0.2.0/vfox-plus_0.2.0_amd64.deb",` +
			`"size":12,"digest":"sha256:` + strings.Repeat("ab", 32) + `"}]}`))
	}))
	defer server.Close()
	release, err := Check(context.Background(), server.Client(), server.URL)
	if err != nil || len(release.Assets) != 1 {
		t.Fatalf("got %+v, %v", release, err)
	}
	if got, want := release.Assets[0].Digest, "sha256:"+strings.Repeat("ab", 32); got != want {
		t.Fatalf("digest = %q, want %q", got, want)
	}
}

func TestTheNotesOfAReleaseAreReadyToShow(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"tag_name":"v0.2.0","body":"\r\n## New\r\n\r\n\r\n- groups <!-- hidden\r\nmore -->of projects\r\n\r\n- plan  \r\n\r\n"}`))
	}))
	defer server.Close()
	release, err := Check(context.Background(), server.Client(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	lines, truncated := release.Notes()
	want := []string{"## New", "", "- groups of projects", "", "- plan"}
	if truncated || strings.Join(lines, "|") != strings.Join(want, "|") {
		t.Errorf("%q %v", lines, truncated)
	}
	long := Release{Body: strings.Repeat("a line of the notes\n", 400)}
	if lines, truncated := long.Notes(); !truncated || len(lines) >= 400 || len(lines) == 0 {
		t.Errorf("%d lines, truncated %v", len(lines), truncated)
	}
	if lines, truncated := (Release{}).Notes(); len(lines) != 0 || truncated {
		t.Errorf("no notes: %q", lines)
	}
}

// The notes of a release that its author wrote as one long line are the first characters of the line, and say that there is more:
// they were none, and said the same.
func TestTheNotesOfAReleaseThatIsOneLongLineAreCutAtACharacter(t *testing.T) {
	for _, c := range []struct {
		name, body, want string
		truncated        bool
	}{
		{"as long as the notes may be", strings.Repeat("a", MaxNotes), strings.Repeat("a", MaxNotes), false},
		{"one character more", strings.Repeat("a", MaxNotes+1), strings.Repeat("a", MaxNotes), true},
		{"far more", strings.Repeat("a", 10*MaxNotes), strings.Repeat("a", MaxNotes), true},
		// A cut is at a character: each of these has two bytes, and a cut at a byte would leave half of one.
		{"of characters of two bytes", strings.Repeat("é", MaxNotes+7), strings.Repeat("é", MaxNotes), true},
		{"of characters of four bytes", strings.Repeat("😀", MaxNotes+1), strings.Repeat("😀", MaxNotes), true},
		{"after the blank lines", "\r\n\r\n" + strings.Repeat("a", MaxNotes+1) + "\r\nmore", strings.Repeat("a", MaxNotes), true},
		{"with spaces where it is cut", strings.Repeat("a", MaxNotes-1) + "  b", strings.Repeat("a", MaxNotes-1), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			lines, truncated := Release{Body: c.body}.Notes()
			if truncated != c.truncated || len(lines) != 1 || lines[0] != c.want {
				t.Errorf("%d lines, truncated %v, first line of %d characters; want 1 line of %d, truncated %v", len(lines), truncated, len([]rune(strings.Join(lines, ""))), len([]rune(c.want)), c.truncated)
			}
			for _, line := range lines {
				if !utf8.ValidString(line) {
					t.Errorf("a line that is cut inside a character: %q", line)
				}
			}
		})
	}
	// A line that goes past the end comes after the first: it is left out, with the lines after it, as it was.
	lines, truncated := Release{Body: "short\n" + strings.Repeat("a", MaxNotes) + "\nafter"}.Notes()
	if !truncated || len(lines) != 1 || lines[0] != "short" {
		t.Errorf("%q, truncated %v", lines, truncated)
	}
}
