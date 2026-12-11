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
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	getter "github.com/hashicorp/go-getter/v2"
)

// osslsigncode signs APPX and MSIX on any operating system. It is pinned, so
// that every run uses the same tool, and checked by its SHA-256 (the one of
// the zip that the release publishes). No Windows SDK (SignTool) is needed.
const (
	toolVersion = "2.16"
	toolSHA256  = "125903750deb7b633c57a81fe3c6ae945a271c30e382b9413a2af4e4d6248ee3"
	toolURL     = "https://github.com/mtrojnar/osslsigncode/releases/download/" + toolVersion + "/osslsigncode-" + toolVersion + "-windows-amd64.zip"
	// toolFallbackURL is the same asset through the GitHub API, which answered
	// when the release download returned 504.
	toolFallbackURL = "https://api.github.com/repos/mtrojnar/osslsigncode/releases/assets/744514037"

	toolExecutable = "osslsigncode.exe"
	// maxDownload bounds what a download may be, maxUnpacked what all the files
	// of the archive may unpack to together, and maxFiles how many entries it
	// may have. The zip of 2.16 is 2.6 MiB, unpacks to 6.8 MiB and has 4 entries.
	maxDownload = 64 << 20
	maxUnpacked = 64 << 20
	maxFiles    = 1000
	// downloadAttempts is how often the release URL is tried.
	downloadAttempts = 3
)

// errChecksum is what bytes that are not the pinned archive fail with. They
// are not tried again, and no other address is tried for them: they came, and
// they are not the tool.
var errChecksum = errors.New("osslsigncode checksum mismatch")

// source is where the tool is downloaded from, the checksum that the download
// must have, and the API endpoint to try when the release URL fails. The tests
// point it at a server of their own.
var source = struct{ url, sha256, fallback string }{toolURL, toolSHA256, toolFallbackURL}

// retryDelay is the time between the attempts of a download, and
// downloadTimeout the time that one attempt may take.
var (
	retryDelay      = 2 * time.Second
	downloadTimeout = 5 * time.Minute
)

// keptArchive is the file below tools that holds the archive that the tool was
// unpacked from, beside the folder it unpacked to.
const keptArchive = "osslsigncode.zip"

// ensureTool returns the osslsigncode to sign with: the one that the caller
// named, or the one below directory/tools.
//
// The elevated copy of sign-msix runs what this returns as an administrator,
// and any program of the user can write below tools, so nothing that is there
// is run as it is, whatever its name: the tool is unpacked again at every run,
// from the archive that was kept the first time, after the checksum of that
// archive is checked again. An archive that is not the pinned one, or none,
// downloads the pinned one again (force does the same). This stops a file that
// was planted before the run; a program that changes the files while the run is
// under way is not stopped by it.
func ensureTool(directory, named string, force bool) (string, error) {
	if named != "" {
		if _, err := os.Stat(named); err != nil {
			return "", fmt.Errorf("osslsigncode: %w", err)
		}
		return named, nil
	}
	tools := filepath.Join(directory, "tools")
	scratch, err := os.MkdirTemp("", "osslsigncode-")
	if err != nil {
		return "", err
	}
	defer func() { _ = os.RemoveAll(scratch) }()
	archive := filepath.Join(scratch, "osslsigncode.zip")
	kept := filepath.Join(tools, keptArchive)
	checked := false
	if !force {
		switch err := copyChecked(kept, archive, source.sha256); {
		case err == nil:
			checked = true
		case errors.Is(err, fs.ErrNotExist):
			// No archive kept: the first run, or a tool that an older vfxtool unpacked.
		default:
			fmt.Printf("The archive kept in %s is not the pinned one (%v).\n", kept, err)
		}
	}
	if !checked {
		fmt.Printf("Downloading osslsigncode %s...\n", toolVersion)
		// What is there stays until the archive that replaces it has come whole
		// and is the pinned one.
		if err := download(archive, source.url, source.sha256, source.fallback); err != nil {
			return "", err
		}
	}
	target := filepath.Join(tools, "osslsigncode")
	if err := os.RemoveAll(target); err != nil {
		return "", err
	}
	if err := unzip(archive, target); err != nil {
		return "", err
	}
	// Only what was just unpacked is looked at: not tools, where a program of
	// the user may have put another executable of the same name.
	found := findTool(target)
	if found == "" {
		return "", errors.New(toolExecutable + " not found after extracting")
	}
	if !checked {
		if err := keep(archive, kept); err != nil {
			return "", err
		}
	}
	fmt.Println("Using", found)
	return found, nil
}

// copyChecked copies the archive src to dst when its SHA-256 is wantSum. What it
// writes is the bytes that it checked, and not the file again, so that the file
// cannot change between the check and the unpacking.
func copyChecked(src, dst, wantSum string) error {
	file, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxDownload+1))
	if err != nil {
		return err
	}
	if len(data) > maxDownload {
		return fmt.Errorf("%w: it is longer than %d bytes", errChecksum, maxDownload)
	}
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != wantSum {
		return fmt.Errorf("%w: got %x", errChecksum, sum)
	}
	return os.WriteFile(dst, data, 0o600)
}

// keep stores the archive, which has passed its checksum, as the archive below
// tools that the next run unpacks the tool from. Whatever is there is replaced,
// a folder as well.
func keep(archive, kept string) error {
	data, err := os.ReadFile(archive)
	if err != nil {
		return err
	}
	if err := os.RemoveAll(kept); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(kept), 0o755); err != nil {
		return err
	}
	return os.WriteFile(kept, data, 0o644)
}

// findTool looks for the executable below dir.
func findTool(dir string) string {
	found := ""
	_ = filepath.WalkDir(dir, func(path string, entry fs.DirEntry, err error) error {
		if err == nil && !entry.IsDir() && entry.Name() == toolExecutable {
			found = path
			return fs.SkipAll
		}
		return nil
	})
	return found
}

// download fetches the archive into file, tries again after a failed
// connection (the network may drop a TLS handshake), falls back to the GitHub
// API asset when the release URL keeps failing, and checks the SHA-256 of what
// came, from whichever address.
func download(file, address, wantSum, fallback string) error {
	var err error
	for attempt := 1; attempt <= downloadAttempts; attempt++ {
		if err = fetch(file, address, wantSum, nil); err == nil || errors.Is(err, errChecksum) {
			return err
		}
		if attempt < downloadAttempts {
			fmt.Printf("Download failed (%v); trying again...\n", err)
			time.Sleep(retryDelay)
		}
	}
	if fallback == "" {
		return err
	}
	fmt.Println("The release download failed; asking the GitHub API for the asset.")
	return fetch(file, fallback, wantSum, assetHeader())
}

// assetHeader asks the GitHub API for the bytes of an asset instead of its
// metadata.
func assetHeader() http.Header {
	header := http.Header{"Accept": {"application/octet-stream"}}
	// A token in the environment raises the API rate limit; a public asset
	// needs none.
	token := os.Getenv("GITHUB_TOKEN")
	if token == "" {
		token = os.Getenv("GH_TOKEN")
	}
	if token != "" {
		header.Set("Authorization", "Bearer "+token)
	}
	return header
}

// fetch downloads address into file, with header in the request. go-getter
// checks the SHA-256 before it returns, so that file is the archive that wantSum
// names, or an error says why not.
func fetch(file, address, wantSum string, header http.Header) error {
	// go-getter does not truncate a file that is there, and an attempt that was
	// cut off has left bytes in it: every attempt starts clean.
	_ = os.Remove(file)
	transfer := &getter.Client{
		// HTTP only, and no unpacking: the archive is checked as it is, and
		// unzip unpacks what has passed.
		Getters: []getter.Getter{&getter.HttpGetter{
			Header: header,
			// What is longer is cut off, so that it cannot have the checksum.
			MaxBytes: maxDownload,
			// Nothing is continued, so nothing asks with a HEAD whether the
			// server could.
			DoNotCheckHeadFirst:   true,
			XTerraformGetDisabled: true,
		}},
		Decompressors: map[string]getter.Decompressor{},
	}
	ctx, cancel := context.WithTimeout(context.Background(), downloadTimeout)
	defer cancel()
	_, err := transfer.Get(ctx, &getter.Request{
		Src:     address + "?checksum=sha256:" + wantSum,
		Dst:     file,
		GetMode: getter.ModeFile,
	})
	var mismatch *getter.ChecksumError
	var unreached *url.Error
	switch {
	case errors.As(err, &mismatch):
		return fmt.Errorf("%w: got %x", errChecksum, mismatch.Actual)
	case errors.As(err, &unreached):
		return err // It says the address already.
	case err != nil:
		return fmt.Errorf("GET %s: %w", address, err)
	}
	return nil
}

// unzip extracts the archive below dest. go-getter's decompressor refuses an
// entry that has a .. in its name, so that nothing lands outside, and an archive
// that has more entries than maxFiles or unpacks to more than maxUnpacked. It
// makes no link: an entry that is one becomes a file that holds its target.
func unzip(archive, dest string) error {
	unpacker := &getter.ZipDecompressor{FileSizeLimit: maxUnpacked, FilesLimit: maxFiles}
	// The entries of this zip have no mode (a Windows tool made it), and go-getter
	// gives such a file 0666 less the mask that it is passed, whatever the umask of
	// the process is: with this mask, 0644, and not a file that others can write.
	if err := unpacker.Decompress(dest, archive, true, 0o022); err != nil {
		return err
	}
	// The tool and its libraries must be executable: 0755, whatever the umask of
	// the process is.
	return filepath.WalkDir(dest, func(path string, entry fs.DirEntry, err error) error {
		if err != nil || !entry.Type().IsRegular() {
			return err
		}
		return os.Chmod(path, 0o755) //nolint:gosec // The tool and its libraries must be executable.
	})
}
