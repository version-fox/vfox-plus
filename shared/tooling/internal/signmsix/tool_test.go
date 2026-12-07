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

package signmsix

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"hash/crc32"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// zipOf makes a zip archive of the files (name to content).
func zipOf(t *testing.T, files map[string]string) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, content := range files {
		file, err := archive.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	return buffer.Bytes()
}

// writeZip writes a zip archive to a file of its own, which is what unzip reads.
func writeZip(t *testing.T, data []byte) string {
	t.Helper()
	file := filepath.Join(t.TempDir(), "archive.zip")
	if err := os.WriteFile(file, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

// zipOfZeros makes a zip archive of files of zeros, each as long as its size,
// which pack to almost nothing.
func zipOfZeros(t *testing.T, sizes map[string]int) []byte {
	t.Helper()
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	for name, size := range sizes {
		file, err := archive.CreateHeader(&zip.FileHeader{Name: name, Method: zip.Deflate})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := file.Write(make([]byte, size)); err != nil {
			t.Fatal(err)
		}
	}
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}
	if buffer.Len() > 1<<20 {
		t.Fatalf("the archive is %d bytes", buffer.Len())
	}
	return buffer.Bytes()
}

func checksum(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

// serveTool serves data as the release, counts the requests, and points the
// download at it. The first drops connections of dropFirst requests.
func serveTool(t *testing.T, data []byte, dropFirst int32) *atomic.Int32 {
	t.Helper()
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		count := requests.Add(1)
		if count <= dropFirst {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err == nil {
				_ = conn.Close() // The way this network drops a handshake.
			}
			return
		}
		if r.URL.Path != "/release.zip" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	previousSource, previousDelay := source, retryDelay
	source.url, source.sha256, source.fallback, retryDelay = server.URL+"/release.zip", checksum(data), "", 0
	t.Cleanup(func() { source, retryDelay = previousSource, previousDelay })
	return &requests
}

// release has the layout of the zip of osslsigncode: bin/ with the executable
// and a library next to it.
func release(t *testing.T) []byte {
	return zipOf(t, map[string]string{
		"bin/osslsigncode.exe":                  "MZ the tool",
		"bin/libcrypto-3-x64.dll":               "MZ a library",
		"share/doc/osslsigncode/README.md":      "docs",
		"share/doc/osslsigncode/not-a-file.txt": "docs",
	})
}

func TestEnsureToolDownloadsOnceAndForce(t *testing.T) {
	requests := serveTool(t, release(t), 0)
	directory := t.TempDir()

	tool, err := ensureTool(directory, "", false)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(directory, "tools", "osslsigncode", "bin", "osslsigncode.exe")
	if tool != want {
		t.Errorf("got %s, want %s", tool, want)
	}
	// The libraries are next to the executable, which the tool needs.
	if data, err := os.ReadFile(filepath.Join(filepath.Dir(tool), "libcrypto-3-x64.dll")); err != nil || string(data) != "MZ a library" {
		t.Errorf("the library: %q, %v", data, err)
	}
	if runtime.GOOS != "windows" {
		// The zip has no modes (a Windows tool made it): the tool and its libraries
		// are executable all the same, and nobody else may write them.
		for _, file := range []string{tool, filepath.Join(filepath.Dir(tool), "libcrypto-3-x64.dll")} {
			info, err := os.Stat(file)
			if err != nil {
				t.Errorf("%s: %v", file, err)
			} else if info.Mode().Perm() != 0o755 {
				t.Errorf("%s: mode %v, want -rwxr-xr-x", file, info.Mode())
			}
		}
	}

	if again, err := ensureTool(directory, "", false); err != nil || again != tool || requests.Load() != 1 {
		t.Errorf("a second call: %s, %v, %d requests", again, err, requests.Load())
	}

	// -force downloads again and starts from nothing.
	stray := filepath.Join(directory, "tools", "osslsigncode", "stray.txt")
	if err := os.WriteFile(stray, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := ensureTool(directory, "", true); err != nil || requests.Load() != 2 {
		t.Errorf("force: %v, %d requests", err, requests.Load())
	}
	if _, err := os.Stat(stray); !os.IsNotExist(err) {
		t.Errorf("an old file is left: %v", err)
	}
}

func TestEnsureToolUsesTheOneThatWasNamed(t *testing.T) {
	requests := serveTool(t, release(t), 0)
	named := filepath.Join(t.TempDir(), "osslsigncode")
	if err := os.WriteFile(named, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	if got, err := ensureTool(t.TempDir(), named, false); err != nil || got != named || requests.Load() != 0 {
		t.Errorf("got %s, %v, %d requests", got, err, requests.Load())
	}
	if _, err := ensureTool(t.TempDir(), filepath.Join(t.TempDir(), "missing"), false); err == nil {
		t.Error("a tool that is not there was accepted")
	}
}

func TestEnsureToolRefusesAWrongChecksum(t *testing.T) {
	data := release(t)
	requests := serveTool(t, data, 0)
	source.sha256 = strings.Repeat("0", 64)
	directory := t.TempDir()
	_, err := ensureTool(directory, "", false)
	// The message says what came.
	if err == nil || !strings.Contains(err.Error(), "checksum mismatch: got "+checksum(data)) {
		t.Fatalf("got %v", err)
	}
	// Bytes that came are not asked for again: they are not the tool.
	if requests.Load() != 1 {
		t.Errorf("%d requests", requests.Load())
	}
	if _, err := os.Stat(filepath.Join(directory, "tools")); !os.IsNotExist(err) {
		t.Errorf("something was unpacked: %v", err)
	}
}

func TestEnsureToolRetriesADroppedConnection(t *testing.T) {
	requests := serveTool(t, release(t), 2)
	if _, err := ensureTool(t.TempDir(), "", false); err != nil || requests.Load() != 3 {
		t.Fatalf("%v after %d requests", err, requests.Load())
	}
	// Not forever, and the error says where it was.
	requests = serveTool(t, release(t), 100)
	_, err := ensureTool(t.TempDir(), "", false)
	if err == nil || requests.Load() != 3 || strings.Count(err.Error(), source.url) != 1 {
		t.Fatalf("%v after %d requests", err, requests.Load())
	}
}

// A server that answers with an error and then with the zip is asked again
// (the release answered 504 for a while).
func TestEnsureToolRetriesAnErrorAnswer(t *testing.T) {
	data := release(t)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			http.Error(w, "service unavailable", http.StatusServiceUnavailable)
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	previousSource, previousDelay := source, retryDelay
	source.url, source.sha256, source.fallback, retryDelay = server.URL+"/release.zip", checksum(data), "", 0
	t.Cleanup(func() { source, retryDelay = previousSource, previousDelay })

	if _, err := ensureTool(t.TempDir(), "", false); err != nil || requests.Load() != 2 {
		t.Fatalf("%v after %d requests", err, requests.Load())
	}
}

// What an attempt that was cut off left in the file does not stay in it: the
// first answer is the zip and more, cut off, and the second is the zip.
func TestEnsureToolStartsEveryAttemptClean(t *testing.T) {
	data := release(t)
	junk := bytes.Repeat([]byte("junk"), 100)
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		if requests.Add(1) == 1 {
			// It says more than it sends, so that the connection ends in the middle.
			w.Header().Set("Content-Length", fmt.Sprint(len(data)+2*len(junk)))
			_, _ = w.Write(append(append([]byte(nil), data...), junk...))
			return
		}
		_, _ = w.Write(data)
	}))
	t.Cleanup(server.Close)
	previousSource, previousDelay := source, retryDelay
	source.url, source.sha256, source.fallback, retryDelay = server.URL+"/release.zip", checksum(data), "", 0
	t.Cleanup(func() { source, retryDelay = previousSource, previousDelay })

	if _, err := ensureTool(t.TempDir(), "", false); err != nil || requests.Load() != 2 {
		t.Fatalf("%v after %d requests", err, requests.Load())
	}
}

// A server that does not answer does not hold the download for ever: every
// attempt ends when its time is up.
func TestEnsureToolGivesUpOnAServerThatDoesNotAnswer(t *testing.T) {
	var requests atomic.Int32
	done := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		requests.Add(1)
		select {
		case <-r.Context().Done():
		case <-done:
		}
	}))
	t.Cleanup(server.Close)
	t.Cleanup(func() { close(done) })
	previousSource, previousDelay, previousTimeout := source, retryDelay, downloadTimeout
	source.url, source.sha256, source.fallback, retryDelay, downloadTimeout = server.URL+"/release.zip", checksum([]byte("the archive")), "", 0, 50*time.Millisecond
	t.Cleanup(func() { source, retryDelay, downloadTimeout = previousSource, previousDelay, previousTimeout })

	_, err := ensureTool(t.TempDir(), "", false)
	if err == nil || !strings.Contains(err.Error(), "deadline exceeded") || requests.Load() != 3 {
		t.Fatalf("%v after %d requests", err, requests.Load())
	}
}

func TestEnsureToolFailures(t *testing.T) {
	data := release(t)
	requests := serveTool(t, data, 0)
	source.url += "/missing"
	if _, err := ensureTool(t.TempDir(), "", false); err == nil || !strings.Contains(err.Error(), "404") || strings.Count(err.Error(), source.url) != 1 {
		t.Errorf("a missing release: %v", err)
	}
	if requests.Load() != 3 {
		t.Errorf("%d requests", requests.Load())
	}

	// The release has no executable.
	empty := zipOf(t, map[string]string{"README.md": "x"})
	serveTool(t, empty, 0)
	if _, err := ensureTool(t.TempDir(), "", false); err == nil || !strings.Contains(err.Error(), "not found after extracting") {
		t.Errorf("no executable: %v", err)
	}

	// Not a zip at all, with the right checksum.
	serveTool(t, []byte("not a zip"), 0)
	if _, err := ensureTool(t.TempDir(), "", false); err == nil {
		t.Error("a file that is not a zip was accepted")
	}
}

// The tool that is there is not removed before its replacement has come whole
// and is the pinned one: a download that fails leaves what was there.
func TestEnsureToolKeepsTheOldToolWhenTheDownloadFails(t *testing.T) {
	serveTool(t, release(t), 0)
	directory := t.TempDir()
	tool, err := ensureTool(directory, "", false)
	if err != nil {
		t.Fatal(err)
	}
	good := source
	for _, test := range []struct {
		name  string
		spoil func()
	}{
		{"a missing release", func() { source.url += "/missing" }},
		{"a wrong checksum", func() { source.sha256 = strings.Repeat("0", 64) }},
	} {
		source = good
		test.spoil()
		if _, err := ensureTool(directory, "", true); err == nil {
			t.Errorf("%s: no error", test.name)
		}
		if _, err := os.Stat(tool); err != nil {
			t.Errorf("%s: the tool that was there is gone: %v", test.name, err)
		}
	}
}

// The archive is downloaded to a file of its own, which is not left behind,
// whether the download works or not.
func TestEnsureToolLeavesNoArchiveBehind(t *testing.T) {
	serveTool(t, release(t), 0)
	directory, scratch := t.TempDir(), t.TempDir()
	for _, name := range []string{"TMPDIR", "TMP", "TEMP"} { // Where Unix and Windows look.
		t.Setenv(name, scratch)
	}
	for _, sum := range []string{source.sha256, strings.Repeat("0", 64)} {
		source.sha256 = sum
		_, _ = ensureTool(directory, "", true)
		if entries, err := os.ReadDir(scratch); err != nil || len(entries) != 0 {
			t.Errorf("%d files are left in the temporary directory after %s (%v)", len(entries), sum, err)
		}
	}
}

func TestUnzipStaysInsideItsDirectory(t *testing.T) {
	// A name with .. in it is refused, written with either kind of separator.
	for _, name := range []string{"../evil.txt", "bin/../../evil.txt", `..\evil.txt`, `bin\..\..\evil.txt`} {
		directory := t.TempDir()
		target := filepath.Join(directory, "tools")
		if err := unzip(writeZip(t, zipOf(t, map[string]string{name: "x"})), target); err == nil {
			t.Errorf("%q was unpacked", name)
		}
		if _, err := os.Stat(filepath.Join(directory, "evil.txt")); !os.IsNotExist(err) {
			t.Errorf("%q: a file was written outside", name)
		}
	}

	// A name that starts at the root is refused or unpacked below the
	// directory, and never at the root.
	directory := t.TempDir()
	target := filepath.Join(directory, "tools")
	if err := unzip(writeZip(t, zipOf(t, map[string]string{"/evil.txt": "x"})), target); err == nil {
		if _, err := os.Stat(filepath.Join(target, "evil.txt")); err != nil {
			t.Errorf("unpacked, but not below the directory: %v", err)
		}
	}
	if _, err := os.Stat(filepath.Join(directory, "evil.txt")); !os.IsNotExist(err) {
		t.Errorf("a file was written outside: %v", err)
	}
}

// No link is made, so that no entry after it can be written through it.
func TestUnzipMakesNoLinks(t *testing.T) {
	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	header := &zip.FileHeader{Name: "bin"}
	header.SetMode(os.ModeSymlink | 0o777)
	link, err := archive.CreateHeader(header)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = link.Write([]byte("..")) // To the directory above.
	file, err := archive.Create("bin/evil.txt")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write([]byte("x"))
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()
	target := filepath.Join(directory, "tools")
	_ = unzip(writeZip(t, buffer.Bytes()), target)
	if info, err := os.Lstat(filepath.Join(target, "bin")); err == nil && info.Mode()&os.ModeSymlink != 0 {
		t.Error("a link was made")
	}
	if _, err := os.Stat(filepath.Join(directory, "evil.txt")); !os.IsNotExist(err) {
		t.Errorf("a file was written through the link: %v", err)
	}
}

func TestUnzipRefusesBombs(t *testing.T) {
	// Zeros pack to almost nothing and unpack to more than the limit.
	directory := t.TempDir()
	if err := unzip(writeZip(t, zipOfZeros(t, map[string]int{"bomb.bin": maxUnpacked + 1})), directory); err == nil {
		t.Error("a bomb was unpacked")
	}
	if _, err := os.Stat(filepath.Join(directory, "bomb.bin")); !os.IsNotExist(err) {
		t.Errorf("the bomb was unpacked: %v", err)
	}

	// The limit is for the files of the archive together, not for each.
	half := map[string]int{"first.bin": maxUnpacked/2 + 1, "second.bin": maxUnpacked/2 + 1}
	if err := unzip(writeZip(t, zipOfZeros(t, half)), t.TempDir()); err == nil {
		t.Error("two files that unpack to more than the limit together were unpacked")
	}

	// So many entries are refused before the first one is unpacked, and as many
	// as the limit are not.
	entries := map[string]int{}
	for i := range maxFiles {
		entries[fmt.Sprintf("file-%04d.txt", i)] = 0
	}
	if err := unzip(writeZip(t, zipOfZeros(t, entries)), t.TempDir()); err != nil {
		t.Errorf("%d entries: %v", maxFiles, err)
	}
	entries["one-more.txt"] = 0
	directory = t.TempDir()
	if err := unzip(writeZip(t, zipOfZeros(t, entries)), directory); err == nil {
		t.Errorf("%d entries were unpacked", len(entries))
	}
	if left, err := os.ReadDir(directory); err != nil || len(left) != 0 {
		t.Errorf("%d entries were unpacked before the refusal (%v)", len(left), err)
	}
}

// The limit counts what the archive says its files are. A file that says it is
// small and is a bomb is not read past what it says, so it does not get round
// the limit.
func TestUnzipReadsNoMoreThanTheArchiveSays(t *testing.T) {
	const says = 16
	var packed bytes.Buffer
	compressor, err := flate.NewWriter(&packed, flate.BestCompression)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = compressor.Write(make([]byte, 1<<20)) // What the file really is.
	if err := compressor.Close(); err != nil {
		t.Fatal(err)
	}

	var buffer bytes.Buffer
	archive := zip.NewWriter(&buffer)
	file, err := archive.CreateRaw(&zip.FileHeader{
		Name:               "bomb.bin",
		Method:             zip.Deflate,
		CompressedSize64:   uint64(packed.Len()), //nolint:gosec // The length of a buffer of a kilobyte.
		UncompressedSize64: says,
		CRC32:              crc32.ChecksumIEEE(make([]byte, says)),
	})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = file.Write(packed.Bytes())
	if err := archive.Close(); err != nil {
		t.Fatal(err)
	}

	directory := t.TempDir()
	if err := unzip(writeZip(t, buffer.Bytes()), directory); err == nil {
		t.Error("a file that is longer than it says was unpacked")
	}
	if info, err := os.Stat(filepath.Join(directory, "bomb.bin")); err == nil && info.Size() > says {
		t.Errorf("%d bytes were written for a file that says %d", info.Size(), says)
	}
}

// A download that is longer than the limit is cut off at it, so it cannot be
// the pinned archive.
func TestFetchStopsAtTheLimit(t *testing.T) {
	// One byte over, with the checksum that these very bytes have: only the
	// limit makes it fail.
	serveTool(t, make([]byte, maxDownload+1), 0)
	file := filepath.Join(t.TempDir(), "archive.zip")
	if err := fetch(file, source.url, source.sha256, nil); err == nil {
		t.Fatal("a download over the limit was accepted")
	}
	if info, err := os.Stat(file); err == nil && info.Size() > maxDownload {
		t.Errorf("%d bytes of it were kept", info.Size())
	}
}

// asked is what one of the servers of a test was asked: how often, and with
// which headers the last time.
type asked struct {
	count  atomic.Int32
	mu     sync.Mutex
	header http.Header
}

func (a *asked) note(r *http.Request) {
	a.count.Add(1)
	a.mu.Lock()
	a.header = r.Header.Clone()
	a.mu.Unlock()
}

func (a *asked) last() http.Header {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.header
}

// serveFallback points the download at two servers: the release, which answers
// every request with status (and with releaseBody when that is 200), and the
// GitHub API, which answers with apiBody to a request for the bytes of the
// asset, and with the metadata of the asset to any other.
func serveFallback(t *testing.T, status int, releaseBody, apiBody []byte, sum string) (releaseAsked, apiAsked *asked) {
	t.Helper()
	releaseAsked, apiAsked = &asked{}, &asked{}
	releaseServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		releaseAsked.note(r)
		if status != http.StatusOK {
			http.Error(w, http.StatusText(status), status)
			return
		}
		_, _ = w.Write(releaseBody)
	}))
	t.Cleanup(releaseServer.Close)
	apiServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		apiAsked.note(r)
		if r.Header.Get("Accept") != "application/octet-stream" {
			_, _ = w.Write([]byte(`{"name":"osslsigncode-2.16-windows-amd64.zip"}`))
			return
		}
		_, _ = w.Write(apiBody)
	}))
	t.Cleanup(apiServer.Close)
	previousSource, previousDelay := source, retryDelay
	source.url, source.sha256, source.fallback, retryDelay = releaseServer.URL, sum, apiServer.URL, 0
	t.Cleanup(func() { source, retryDelay = previousSource, previousDelay })
	return releaseAsked, apiAsked
}

// The release URL answering with an error for every attempt falls back to the
// GitHub API asset endpoint, which is asked once, for the bytes of the asset,
// and whose bytes pass the same checksum.
func TestDownloadFallsBackToTheAPI(t *testing.T) {
	for _, status := range []int{http.StatusGatewayTimeout, http.StatusNotFound} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			data := release(t)
			releaseAsked, apiAsked := serveFallback(t, status, nil, data, checksum(data))
			tool, err := ensureTool(t.TempDir(), "", false)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := os.Stat(tool); err != nil {
				t.Errorf("the tool: %v", err)
			}
			if releaseAsked.count.Load() != 3 || apiAsked.count.Load() != 1 {
				t.Errorf("%d requests of the release and %d of the API", releaseAsked.count.Load(), apiAsked.count.Load())
			}
		})
	}
}

// A token of the environment goes to the API and to nothing else.
func TestDownloadSendsTheTokenToTheAPIOnly(t *testing.T) {
	for _, test := range []struct{ github, gh, want string }{
		{"", "", ""},
		{"from-github", "from-gh", "Bearer from-github"},
		{"", "from-gh", "Bearer from-gh"},
	} {
		t.Setenv("GITHUB_TOKEN", test.github)
		t.Setenv("GH_TOKEN", test.gh)
		data := release(t)
		releaseAsked, apiAsked := serveFallback(t, http.StatusBadGateway, nil, data, checksum(data))
		if _, err := ensureTool(t.TempDir(), "", false); err != nil {
			t.Fatal(err)
		}
		if got := apiAsked.last().Get("Authorization"); got != test.want {
			t.Errorf("GITHUB_TOKEN %q, GH_TOKEN %q: the API got %q, want %q", test.github, test.gh, got, test.want)
		}
		if got := releaseAsked.last().Get("Authorization"); got != "" {
			t.Errorf("the release got %q", got)
		}
	}
}

// Bytes that are not the pinned archive are an error from whichever address
// they come from: from the release, the API is not asked for the right ones.
func TestDownloadRefusesWrongBytesFromAnyAddress(t *testing.T) {
	data := release(t)
	wrong := []byte("<html>the page that a proxy put in place of the archive</html>")
	for name, test := range map[string]struct {
		status                 int
		releaseBody, apiBody   []byte
		releaseAsked, apiAsked int32
	}{
		"the release": {http.StatusOK, wrong, data, 1, 0},
		"the API":     {http.StatusNotFound, nil, wrong, 3, 1},
	} {
		t.Run(name, func(t *testing.T) {
			releaseAsked, apiAsked := serveFallback(t, test.status, test.releaseBody, test.apiBody, checksum(data))
			directory := t.TempDir()
			_, err := ensureTool(directory, "", false)
			if err == nil || !strings.Contains(err.Error(), "checksum mismatch: got "+checksum(wrong)) {
				t.Fatalf("got %v", err)
			}
			if releaseAsked.count.Load() != test.releaseAsked || apiAsked.count.Load() != test.apiAsked {
				t.Errorf("%d requests of the release and %d of the API", releaseAsked.count.Load(), apiAsked.count.Load())
			}
			if _, err := os.Stat(filepath.Join(directory, "tools")); !os.IsNotExist(err) {
				t.Errorf("something was unpacked: %v", err)
			}
		})
	}
}
