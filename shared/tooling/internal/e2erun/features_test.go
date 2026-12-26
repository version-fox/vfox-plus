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
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/fakevfox"
)

func get(t *testing.T, address string) (int, string) {
	t.Helper()
	response, err := http.Get(address) //nolint:gosec,noctx // The server of the test.
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	return response.StatusCode, string(body)
}

// The server stands for the API of GitHub for the newest release: it fails until the scenario gives it a release, which it answers
// in the form that the application reads, and it fails again when the scenario says so.
func TestTheReleaseServerAnswersAsTheAPIOfGitHubDoes(t *testing.T) {
	server := newReleaseServer()
	defer server.Close()
	if status, _ := get(t, server.URL); status != http.StatusServiceUnavailable {
		t.Fatalf("a server with no release answers %d, want a failure", status)
	}

	server.Serve(fakeRelease("99.0.0"))
	status, body := get(t, server.URL)
	if status != http.StatusOK {
		t.Fatalf("a server with a release answers %d", status)
	}
	var answer struct {
		Tag    string `json:"tag_name"`
		Name   string `json:"name"`
		Page   string `json:"html_url"`
		Body   string `json:"body"`
		Assets []struct {
			Name   string `json:"name"`
			URL    string `json:"browser_download_url"`
			Size   int64  `json:"size"`
			Digest string `json:"digest"`
		} `json:"assets"`
	}
	if err := json.Unmarshal([]byte(body), &answer); err != nil {
		t.Fatalf("the answer is no JSON: %v\n%s", err, body)
	}
	if answer.Tag != "v99.0.0" || answer.Name == "" || !strings.HasPrefix(answer.Page, "https://") {
		t.Errorf("the release is %q %q %q", answer.Tag, answer.Name, answer.Page)
	}

	// Each package of the computers that the application runs on, under the names that its packaging gives them.
	names := map[string]bool{}
	for _, asset := range answer.Assets {
		names[asset.Name] = true
		if !regexp.MustCompile(`^sha256:[0-9a-f]{64}$`).MatchString(asset.Digest) || asset.URL == "" || asset.Size <= 0 {
			t.Errorf("the asset %+v lacks what the application needs to offer it", asset)
		}
	}
	for _, want := range []string{
		"vfox-plus_99.0.0_amd64.deb", "vfox-plus_99.0.0_arm64.deb", "vfox-plus_99.0.0_amd64.snap", "vfox-plus_99.0.0_arm64.snap",
		"vfox-plus-99.0.0-linux-x64.tar.gz", "vfox-plus-99.0.0-linux-arm64.tar.gz",
		"vfox-plus_99.0.0_x64.msix", "vfox-plus_99.0.0_arm64.msix", "vfox-plus_99.0.0.msixbundle",
	} {
		if !names[want] {
			t.Errorf("the release has no file %s: %v", want, names)
		}
	}

	// The notes are as GitHub keeps them: lines that end as on Windows, comments of HTML, and more than the application shows.
	if !strings.Contains(answer.Body, "\r\n") || !strings.Contains(answer.Body, "<!--") {
		t.Errorf("the notes have no line ends of Windows or no comment: %q", answer.Body[:min(len(answer.Body), 200)])
	}
	if size := utf8.RuneCountInString(answer.Body); size <= 4000 {
		t.Errorf("the notes are %d characters, want more than the 4000 that the application shows", size)
	}
	if !strings.Contains(answer.Body, "- Detail 1: ") || !strings.Contains(answer.Body, "- Detail 40: ") {
		t.Error("the notes lack the lines that come after the short ones")
	}

	server.Serve(fakeRelease("0.0.1"))
	if _, body := get(t, server.URL); !strings.Contains(body, `"tag_name":"v0.0.1"`) {
		t.Errorf("the server did not change what it serves: %s", body[:min(len(body), 100)])
	}
	server.Fail()
	if status, _ := get(t, server.URL); status != http.StatusServiceUnavailable {
		t.Errorf("a server that was told to fail answers %d", status)
	}
}

func TestTheGroupsOfTheSettingsAreRead(t *testing.T) {
	var settings map[string]any
	text := `{"theme":"dark","groups":[
		{"name":"backend","projects":["/work/alpha","/work/beta"],"versions":{"nodejs":"22.21.0"}},
		{"name":"empty"}]}`
	if err := json.Unmarshal([]byte(text), &settings); err != nil {
		t.Fatal(err)
	}
	groups := groupsOf(settings)
	if len(groups) != 2 || groups[0].Name != "backend" || !slices.Equal(groups[0].Projects, []string{"/work/alpha", "/work/beta"}) ||
		groups[0].Versions["nodejs"] != "22.21.0" || groups[1].Name != "empty" || len(groups[1].Projects) != 0 || len(groups[1].Versions) != 0 {
		t.Errorf("the groups are %+v", groups)
	}
	if one, found := groupNamed(settings, "empty"); !found || one.Name != "empty" {
		t.Errorf("groupNamed(empty) = %+v, %t", one, found)
	}
	if _, found := groupNamed(settings, "frontend"); found {
		t.Error("a group that is not there was found")
	}
	if got := groupsOf(map[string]any{"theme": "dark"}); len(got) != 0 {
		t.Errorf("settings without groups have %+v", got)
	}
}

func TestPathsAreTheSameWhereTheSystemSaysSo(t *testing.T) {
	directory := t.TempDir()
	other := t.TempDir()
	if !samePath(directory, directory+string(os.PathSeparator)) || !samePath(directory, filepath.Join(directory, "sub", "..")) {
		t.Error("a path with a separator at its end or a step back is another path")
	}
	if samePath(directory, other) {
		t.Error("two folders are the same")
	}
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(directory, link); err == nil && !samePath(link, directory) {
		t.Error("a link to a folder is not the folder")
	}
	upper := strings.ToUpper(directory)
	switch same := samePath(directory, upper); {
	case (runtime.GOOS == "windows" || runtime.GOOS == "darwin") && !same:
		t.Errorf("%s and %s are two paths on a system that has no case", directory, upper)
	case runtime.GOOS == "linux" && same && upper != directory:
		t.Errorf("%s and %s are one path on a system that has one", directory, upper)
	}
}

func TestALineOfAnImportIsTheSameWhereItsFoldersAre(t *testing.T) {
	directory := t.TempDir()
	alpha, beta := filepath.Join(directory, "alpha"), filepath.Join(directory, "beta")
	for _, folder := range []string{alpha, beta} {
		if err := os.Mkdir(folder, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	want := "Groups backend: — → nodejs@22.21.0, " + alpha + ", " + beta
	if !samePathLine(want, want) {
		t.Error("a line is not the line")
	}
	if !samePathLine("Groups backend: — → nodejs@22.21.0, "+alpha+string(os.PathSeparator)+", "+beta, want) {
		t.Error("a folder with a separator at its end is another folder")
	}
	for _, line := range []string{
		"Groups backend: — → nodejs@22.21.0, " + beta + ", " + alpha,
		"Groups backend: — → nodejs@22.21.0, " + alpha,
		"Groups backend: — → nodejs@24.11.1, " + alpha + ", " + beta,
		"Groups frontend: — → nodejs@22.21.0, " + alpha + ", " + beta,
		"",
	} {
		if samePathLine(line, want) {
			t.Errorf("%q is the line %q", line, want)
		}
	}
}

// What a feature changes of vfox is told from what the application reads of it all the time.
func TestOnlyTheCommandsThatChangeVfoxAreChanges(t *testing.T) {
	calls := []fakevfox.Call{
		{Args: []string{"list"}}, {Args: []string{"current", "--json"}}, {Args: []string{"use", "--project", "nodejs@22.21.0"}},
		{Args: []string{"doctor", "--json"}}, {Args: []string{"unuse", "--global", "golang"}}, {Args: []string{"install", "--yes", "golang@1.25.0"}},
		{Args: []string{"config", "storage.sdkPath"}}, {Args: []string{"add", "golang"}}, {Args: []string{"remove", "--yes", "golang"}},
		{Args: []string{"uninstall", "golang@1.25.0"}}, {Args: nil},
	}
	got := commandsOf(changesOf(calls))
	want := []string{"use --project nodejs@22.21.0", "unuse --global golang", "install --yes golang@1.25.0", "add golang", "remove --yes golang", "uninstall golang@1.25.0"}
	if !slices.Equal(got, want) {
		t.Errorf("the changes are %q, want %q", got, want)
	}
}
