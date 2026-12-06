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
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestCompareVersions(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want int
	}{
		{"0.2.0", "0.1.0", 1},
		{"v0.2.0", "0.2.0", 0},
		{"0.10.0", "0.2.0", 1},
		{"0.2.0-rc.1", "0.2.0", -1},
		{"0.1.0", "0.1.0", 0},
	} {
		if got := CompareVersions(c.a, c.b); (got > 0) != (c.want > 0) || (got < 0) != (c.want < 0) {
			t.Errorf("CompareVersions(%q, %q) = %d, want %d", c.a, c.b, got, c.want)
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
