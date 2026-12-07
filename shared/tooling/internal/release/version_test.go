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

package release

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fakeRepo is a checkout with the given tags and files. A file that is not in
// files cannot be read.
type fakeRepo struct {
	tags  []string
	files map[string]string
}

func (r fakeRepo) TagExists(tag string) (bool, error) {
	for _, t := range r.tags {
		if t == tag {
			return true, nil
		}
	}
	return false, nil
}

func (r fakeRepo) Tags() ([]string, error) { return r.tags, nil }

func (r fakeRepo) ReadFile(path string) (string, error) {
	if text, ok := r.files[path]; ok {
		return text, nil
	}
	return "", errors.New("no such file: " + path)
}

// sayingVersion is the content of the three files of a commit that says version.
func sayingVersion(version string) map[string]string {
	return map[string]string{
		VersionFile:     version + "\n",
		AppFile:         "package ui\n\nconst Version = \"" + version + "\"\n",
		PhoneConfigFile: phoneConfigText(version),
		MetainfoFile:    "<releases>\n    <release version=\"" + version + "\" date=\"2026-10-17\"/>\n</releases>\n",
	}
}

// checkResult fails the test unless the result is want, or, when wantErr is set,
// an error that contains wantErr.
func checkResult(t *testing.T, got string, err error, want, wantErr string) {
	t.Helper()
	if wantErr != "" {
		if err == nil || !strings.Contains(err.Error(), wantErr) {
			t.Fatalf("got %q, %v; want an error containing %q", got, err, wantErr)
		}
		return
	}
	if err != nil || got != want {
		t.Fatalf("got %q, %v; want %q", got, err, want)
	}
}

func TestCheckVersionOfAManualRun(t *testing.T) {
	cases := []struct {
		name    string
		input   string
		ref     string
		tags    []string
		want    string
		wantErr string
	}{
		{name: "a new version from main", input: "1.0.0", ref: "refs/heads/main", tags: []string{"v0.1.0"}, want: "1.0.0"},
		{name: "spaces are removed", input: " 1.0 .0\n", ref: "refs/heads/main", want: "1.0.0"},
		{name: "not from main", input: "1.0.0", ref: "refs/heads/feature",
			wantErr: "Run the release from main, not from feature"},
		{name: "not a version", input: "1.0", ref: "refs/heads/main",
			wantErr: "Not a version (major.minor.patch, without v): 1.0"},
		{name: "the tag exists", input: "0.1.0", ref: "refs/heads/main", tags: []string{"v0.1.0"},
			wantErr: "Tag v0.1.0 exists already"},
		{name: "not newer than the newest tag", input: "0.1.5", ref: "refs/heads/main", tags: []string{"v0.2.0"},
			wantErr: "v0.1.5 is not newer than v0.2.0"},
		{name: "tags that are not versions do not count", input: "0.3.0", ref: "refs/heads/main",
			tags: []string{"v0.2.0", "vendor", "v0.10.0-rc1"}, want: "0.3.0"},
		{name: "versions compare by number, not by text", input: "0.10.0", ref: "refs/heads/main",
			tags: []string{"v0.9.0"}, want: "0.10.0"},
		// The versionCode of the phone app is major × 10000 + minor × 100 + patch: 0.100.0 has the code of 1.0.0.
		{name: "99 is the last minor and patch number", input: "1.99.99", ref: "refs/heads/main", want: "1.99.99"},
		{name: "a minor of 100", input: "0.100.0", ref: "refs/heads/main",
			wantErr: "The minor and the patch number of 0.100.0 must be below 100"},
		{name: "a patch of 100", input: "0.1.100", ref: "refs/heads/main",
			wantErr: "The minor and the patch number of 0.1.100 must be below 100"},
		{name: "a major of 100 is not a problem", input: "100.0.0", ref: "refs/heads/main", want: "100.0.0"},
		{name: "a number that no integer holds", input: "99999999999999999999.0.0", ref: "refs/heads/main",
			wantErr: "Not a version (major.minor.patch, without v): 99999999999999999999.0.0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := Request{Event: EventManual, Ref: c.ref, RefName: strings.TrimPrefix(c.ref, "refs/heads/"), Input: c.input}
			got, err := CheckVersion(req, fakeRepo{tags: c.tags})
			checkResult(t, got, err, c.want, c.wantErr)
		})
	}
}

func TestCheckVersionOfATagRun(t *testing.T) {
	tagRun := func(files map[string]string) (string, error) {
		return CheckVersion(Request{Event: "push", Ref: "refs/tags/v1.0.0", RefName: "v1.0.0"}, fakeRepo{files: files})
	}
	t.Run("the commit says the version", func(t *testing.T) {
		got, err := tagRun(sayingVersion("1.0.0"))
		checkResult(t, got, err, "1.0.0", "")
	})
	t.Run("the commit says another version", func(t *testing.T) {
		_, err := tagRun(sayingVersion("0.9.0"))
		checkResult(t, "", err, "", "The commit of v1.0.0 must say 1.0.0")
	})
	t.Run("a file of the version is missing", func(t *testing.T) {
		files := sayingVersion("1.0.0")
		delete(files, AppFile)
		_, err := tagRun(files)
		checkResult(t, "", err, "", "must say 1.0.0 in mygo/VERSION, mygo/ui/app.go, mygo/phone/mygo.json and the metainfo")
	})
	t.Run("the phone configuration says another version", func(t *testing.T) {
		files := sayingVersion("1.0.0")
		files[PhoneConfigFile] = phoneConfigText("0.9.0")
		_, err := tagRun(files)
		checkResult(t, "", err, "", "mygo/phone/mygo.json does not say 1.0.0")
	})
	t.Run("a tag with a minor of 100", func(t *testing.T) {
		// A tag that someone pushed by hand: its version has the versionCode of another one.
		got, err := CheckVersion(Request{Event: "push", Ref: "refs/tags/v0.100.0", RefName: "v0.100.0"},
			fakeRepo{files: sayingVersion("0.100.0")})
		checkResult(t, got, err, "", "The minor and the patch number of 0.100.0 must be below 100")
	})
}

// A rehearsal, a pull request, builds the version after the newer of the files and the newest tag, which is new, so that it
// makes the version commit as a release does; it is a version that a release started by hand from main would take, whatever
// the ref of the pull request is.
func TestCheckVersionOfARehearsal(t *testing.T) {
	cases := []struct {
		name    string
		said    string
		tags    []string
		want    string
		wantErr string
	}{
		{name: "the next patch of the files", said: "0.1.0", want: "0.1.1"},
		{name: "the next patch of a newer tag", said: "0.1.0", tags: []string{"v0.2.3", "vendor", "v0.10.0-rc1"}, want: "0.2.4"},
		{name: "the files are newer than the tags", said: "0.3.0", tags: []string{"v0.2.3"}, want: "0.3.1"},
		{name: "spaces are removed", said: " 0.3.0 \n", want: "0.3.1"},
		{name: "the patch would reach 100", said: "0.1.99", want: "0.2.0"},
		{name: "the minor would reach 100", said: "1.99.99", want: "2.0.0"},
		{name: "a tag with a minor of 100", said: "0.1.0", tags: []string{"v0.100.0"}, want: "1.0.0"},
		{name: "the files say no version", said: "next", wantErr: "mygo/VERSION does not say a version (major.minor.patch)"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			req := Request{Event: EventRehearsal, Ref: "refs/pull/223/merge", RefName: "223/merge"}
			got, err := CheckVersion(req, fakeRepo{tags: c.tags, files: map[string]string{VersionFile: c.said}})
			checkResult(t, got, err, c.want, c.wantErr)
		})
	}
}

// The files of the repository take the version that a release sets: set-version writes the version of a rehearsal into a copy
// of them, and they say it afterwards. A change of their form that set-version does not follow, such as a second Version
// constant in mygo/ui/app.go, fails here, in the tests that every pull request runs, and not in the build of a release.
func TestSetVersionWritesTheFilesOfTheRepository(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{}
	for _, file := range versionFiles {
		data, err := os.ReadFile(repositoryFile(filepath.FromSlash(file)))
		if err != nil {
			t.Fatal(err)
		}
		files[file] = string(data)
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	version, err := RehearsalVersion(fakeRepo{files: files})
	if err != nil {
		t.Fatal(err)
	}
	if err := SetVersion(root, version, "2026-12-07"); err != nil {
		t.Fatalf("set-version %s on the files of the repository: %v", version, err)
	}
	if err := checkFiles(version, func(path string) (string, error) {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(path)))
		return string(data), err
	}); err != nil {
		t.Errorf("the files of the repository after set-version %s: %v", version, err)
	}
}

func TestNewestTagComparesNumbers(t *testing.T) {
	if got := newestTag([]string{"v0.9.0", "v0.10.0", "vendor", "v0.10.0-rc1"}); got != "v0.10.0" {
		t.Errorf("newestTag = %q, want v0.10.0", got)
	}
	if got := newestTag([]string{"vendor"}); got != "" {
		t.Errorf("newestTag of no version = %q, want an empty string", got)
	}
}
