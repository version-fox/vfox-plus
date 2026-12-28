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

package e2erun

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/appsession"
)

// githubAsset and githubRelease are the part of the answer of the API of GitHub for the newest release that the application reads
// (mygo/core/update.Check).
type githubAsset struct {
	Name   string `json:"name"`
	URL    string `json:"browser_download_url"`
	Size   int64  `json:"size"`
	Digest string `json:"digest"`
}

type githubRelease struct {
	Tag    string        `json:"tag_name"`
	Name   string        `json:"name"`
	Page   string        `json:"html_url"`
	Body   string        `json:"body"`
	Assets []githubAsset `json:"assets"`
}

// releaseServer is the API of GitHub for the newest release, as the scenario wants it to answer: a release with the notes that it
// serves, or a failure. It listens on the loopback address of the computer, and the application asks it where it asks GitHub
// (VFOX_PLUS_E2E_UPDATE_API).
type releaseServer struct {
	*httptest.Server
	mu      sync.Mutex
	release *githubRelease
}

// newReleaseServer starts a server that fails until the scenario gives it a release to serve.
func newReleaseServer() *releaseServer {
	server := &releaseServer{}
	server.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		server.mu.Lock()
		release := server.release
		server.mu.Unlock()
		if release == nil {
			http.Error(w, "the releases are not there", http.StatusServiceUnavailable)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(release)
	}))
	return server
}

// Serve makes the server answer with the release.
func (r *releaseServer) Serve(release githubRelease) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.release = &release
}

// Fail makes the server answer with a failure.
func (r *releaseServer) Fail() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.release = nil
}

// fakeRelease is a release of the version, with the files of every package that the application knows (the one of the computer is
// the one that it offers to download) and the notes: a few lines, an HTML comment that GitHub keeps in the body and the
// application hides, and as many lines after them as it takes to be cut where the application cuts the notes.
func fakeRelease(version string) githubRelease {
	release := githubRelease{
		Tag: "v" + version, Name: "vfox+ " + version, Page: "https://github.com/version-fox/vfox-plus/releases/tag/v" + version,
	}
	digest := "sha256:" + strings.Repeat("0", 64)
	for _, name := range []string{
		"vfox-plus_" + version + "_amd64.deb", "vfox-plus_" + version + "_arm64.deb",
		"vfox-plus_" + version + "_amd64.snap", "vfox-plus_" + version + "_arm64.snap",
		"vfox-plus-" + version + "-linux-x64.tar.gz", "vfox-plus-" + version + "-linux-arm64.tar.gz",
		"vfox-plus_" + version + "_x64.msix", "vfox-plus_" + version + "_arm64.msix", "vfox-plus_" + version + ".msixbundle",
	} {
		release.Assets = append(release.Assets, githubAsset{
			Name: name, URL: "https://github.com/version-fox/vfox-plus/releases/download/v" + version + "/" + name, Size: 1 << 20, Digest: digest,
		})
	}
	var notes strings.Builder
	notes.WriteString("## vfox+ " + version + "\r\n\r\n")
	notes.WriteString("- Groups of projects, kept on the same versions.<!-- for the maintainers only -->\r\n")
	notes.WriteString("- A plan to preview before anything installs.\r\n")
	notes.WriteString("<!-- A comment on a line of its own. -->\r\n\r\n\r\n")
	notes.WriteString("Thanks to everyone who tried it.\r\n\r\n")
	for i := 1; i <= releaseNoteDetails; i++ {
		fmt.Fprintf(&notes, "- Detail %d: %s\r\n", i, strings.Repeat("word ", 30))
	}
	release.Body = notes.String()
	return release
}

// releaseNoteDetails is how many lines of 160 characters follow the notes that are short: enough to pass the 4000 characters that
// the application shows of the notes (update.MaxNotes), which they do at about the 24th.
const releaseNoteDetails = 40

// releaseNotesScenario is the settings page of a computer whose first look for a release failed (the application looks at the start,
// and says nothing of it), and then finds a newer one: what the row says, the notes in the dialog, which the application writes as
// they are on its page and cuts where they are too long, and the buttons of the row.
func releaseNotesScenario(s *appsession.Session, releases *releaseServer) {
	s.Navigate(appsession.Settings)
	s.WaitForKey("update-status")
	s.WaitForKey("update-check")
	tree := s.Tree()
	s.Check(!appsession.HasKey(tree, "update-notes"), "no notes are offered while no release was read")
	s.Check(tree.ShowsContaining("Current version "), "the row says which version runs")
	s.Check(tree.ShowsContaining("503"), "the row says why the first look failed")
	s.Check(!tree.ShowsContaining("Update 99"), "the row names no update while none was read")

	s.Step("a release that is not newer")
	releases.Serve(fakeRelease("0.0.1"))
	s.PressKey("update-check")
	s.WaitForSnack("Up to date")
	s.WaitForKey("update-check")
	s.Check(!appsession.HasKey(s.Tree(), "update-notes"), "the notes of a release that is not newer are not offered")

	s.Step("a newer release")
	releases.Serve(fakeRelease("99.0.0"))
	s.PressKey("update-check")
	s.WaitForSnack("Update 99.0.0 available")
	s.WaitForKey("update-notes")
	tree = s.Tree()
	s.Check(tree.ShowsContaining("Update 99.0.0 available"), "the row says which update is available")
	s.Check(appsession.HasKey(tree, "update-releases"), "the row offers the page of the releases")
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		s.Check(appsession.HasKey(tree, "update-download"), "the row offers the file of this system")
	}

	s.ClickButton("What's new")
	s.WaitForText("What's new in 99.0.0")
	s.WaitForKey("line0")
	tree = s.Tree()
	for _, line := range []string{
		"## vfox+ 99.0.0",
		"- Groups of projects, kept on the same versions.",
		"- A plan to preview before anything installs.",
		"Thanks to everyone who tried it.",
	} {
		s.Check(tree.Shows(line), fmt.Sprintf("the notes show the line %q on its own", line))
	}
	s.Check(!tree.ShowsContaining("maintainers") && !tree.ShowsContaining("A comment on a line of its own"),
		"the comments of HTML that GitHub keeps in the body are not shown")
	s.Check(tree.ShowsContaining("- Detail 1: "), "the first of the details is shown")
	s.Check(!tree.ShowsContaining(fmt.Sprintf("- Detail %d: ", releaseNoteDetails)), "the notes are cut before the last of the details")
	s.Check(tree.Shows("The page of the release has the rest."), "the notes that are cut say that the page has the rest")
	s.Check(appsession.HasKey(tree, "notes-page"), "the dialog offers the page of the release")
	if runtime.GOOS == "linux" || runtime.GOOS == "windows" {
		s.Check(appsession.HasKey(tree, "notes-download"), "the dialog offers the file of this system")
	}
	s.PressDialogKey("close")
	s.WaitForKeyGone("notes-page")
}
