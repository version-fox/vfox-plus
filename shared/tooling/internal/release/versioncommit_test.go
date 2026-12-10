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

// newVersionRepo makes the repository of a run of the release: a commit, the commit of the run, whose files say 0.1.0 and
// which has code besides them.
func newVersionRepo(t *testing.T) (repo testRepo, released string) {
	t.Helper()
	repo = newTestRepo(t)
	writeCheckout(t, repo.dir, "0.1.0")
	writeFile(t, repo.dir, "mygo/main.go", "package main\n")
	repo.git("add", "--", ".")
	repo.git("commit", "-q", "-m", "start")
	return repo, repo.git("rev-parse", "HEAD")
}

// commitVersion does what the build job does (release.yml, Set the version): vfxtool set-version, and the four files that
// carry the version committed as "Release v<version>". It returns the commit.
func commitVersion(t *testing.T, repo testRepo, version, date string) string {
	t.Helper()
	setVersion(t, repo, version, date)
	return commitFiles(t, repo, "Release v"+version, VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
}

func setVersion(t *testing.T, repo testRepo, version, date string) {
	t.Helper()
	if err := SetVersion(repo.dir, version, date); err != nil {
		t.Fatal(err)
	}
}

// commitFiles commits the files, which exist or are gone, and returns the commit.
func commitFiles(t *testing.T, repo testRepo, message string, files ...string) string {
	t.Helper()
	repo.git(append([]string{"add", "-A", "--"}, files...)...)
	repo.git("commit", "-q", "-m", message)
	return repo.git("rev-parse", "HEAD")
}

// appendTo adds text to the end of a file of the checkout.
func appendTo(t *testing.T, repo testRepo, file, text string) {
	t.Helper()
	writeFile(t, repo.dir, file, readFile(t, repo.dir, file)+text)
}

func TestCheckVersionCommit(t *testing.T) {
	cases := []struct {
		name string
		// make makes the commit that the run's artifact brings, in the repository at the commit of the run.
		make    func(t *testing.T, repo testRepo, released string) string
		version string // The version that the run publishes: 1.0.0 when empty.
		wantErr string
	}{
		{name: "the commit that the build job makes",
			make: func(t *testing.T, repo testRepo, _ string) string {
				return commitVersion(t, repo, "1.0.0", "2026-11-15")
			}},
		{name: "the date of another day: a run waits for its approval, and the build job dated the entry the day it started",
			make: func(t *testing.T, repo testRepo, _ string) string {
				return commitVersion(t, repo, "1.0.0", "2020-02-29")
			}},
		{name: "a file besides the four", wantErr: "mygo/backdoor.go",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				writeFile(t, repo.dir, "mygo/backdoor.go", "package main\n\nfunc init() { steal() }\n")
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile, "mygo/backdoor.go")
			}},
		{name: "code in the file of the version constant", wantErr: "mygo/ui/app.go",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				appendTo(t, repo, AppFile, "\nfunc init() { steal() }\n")
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
			}},
		{name: "another field of the phone configuration", wantErr: "mygo/phone/mygo.json",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				writeFile(t, repo.dir, PhoneConfigFile, strings.Replace(readFile(t, repo.dir, PhoneConfigFile), `"webview": false`, `"webview": true`, 1))
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
			}},
		{name: "a file of the code changed as well", wantErr: "mygo/main.go",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				writeFile(t, repo.dir, "mygo/main.go", "package main\n\nfunc main() { steal() }\n")
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile, "mygo/main.go")
			}},
		{name: "a file of the code removed as well", wantErr: "mygo/main.go",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				if err := os.Remove(filepath.Join(repo.dir, "mygo", "main.go")); err != nil {
					t.Fatal(err)
				}
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile, "mygo/main.go")
			}},
		{name: "the same content, and a file that can be run", wantErr: "mygo/VERSION",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				repo.git("add", "--", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
				repo.git("update-index", "--chmod=+x", "--", VersionFile)
				repo.git("commit", "-q", "-m", "Release v1.0.0")
				return repo.git("rev-parse", "HEAD")
			}},
		{name: "the metainfo without the release", wantErr: "has no release 1.0.0 with a date",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				repo.git("checkout", "-q", "--", MetainfoFile)
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile)
			}},
		{name: "a date that is not a date", wantErr: "must be YYYY-MM-DD",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				writeFile(t, repo.dir, MetainfoFile, strings.Replace(readFile(t, repo.dir, MetainfoFile), `date="2026-11-15"`, `date="soon"`, 1))
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
			}},
		{name: "the commit of another version", wantErr: `is "Release v1.0.1", not "Release v1.0.0"`,
			make: func(t *testing.T, repo testRepo, _ string) string {
				return commitVersion(t, repo, "1.0.1", "2026-11-15")
			}},
		{name: "the files of another version under the message of this one", wantErr: "is not what set-version writes",
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.1", "2026-11-15")
				// The release list says what this run asks for, so that only the files of the version are another one's.
				writeFile(t, repo.dir, MetainfoFile, strings.Replace(readFile(t, repo.dir, MetainfoFile), `version="1.0.1"`, `version="1.0.0"`, 1))
				return commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
			}},
		{name: "more in the message", wantErr: `not "Release v1.0.0"`,
			make: func(t *testing.T, repo testRepo, _ string) string {
				setVersion(t, repo, "1.0.0", "2026-11-15")
				return commitFiles(t, repo, "Release v1.0.0\n\nAlso fixes something.", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
			}},
		{name: "another parent", wantErr: "not only the released commit",
			make: func(t *testing.T, repo testRepo, _ string) string {
				repo.git("commit", "-q", "--allow-empty", "-m", "another commit")
				return commitVersion(t, repo, "1.0.0", "2026-11-15")
			}},
		{name: "the released commit and another parent", wantErr: "not only the released commit",
			make: func(t *testing.T, repo testRepo, released string) string {
				commit := commitVersion(t, repo, "1.0.0", "2026-11-15")
				repo.git("checkout", "-q", "--detach", released)
				other := repo.git("commit-tree", "-m", "another commit", repo.git("rev-parse", released+"^{tree}"))
				return repo.git("commit-tree", "-m", "Release v1.0.0", "-p", released, "-p", other, repo.git("rev-parse", commit+"^{tree}"))
			}},
		{name: "a version that is not one", version: "1.0", wantErr: "Not a version",
			make: func(t *testing.T, repo testRepo, _ string) string {
				return commitVersion(t, repo, "1.0.0", "2026-11-15")
			}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			repo, released := newVersionRepo(t)
			commit := c.make(t, repo, released)
			version := c.version
			if version == "" {
				version = "1.0.0"
			}
			err := CheckVersionCommit(Git{Dir: repo.dir}, version, released, commit)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("the commit of the build job was refused: %v", err)
			case c.wantErr != "" && err == nil:
				t.Fatalf("a version commit that is not the derived one was accepted; want an error containing %q", c.wantErr)
			case c.wantErr != "" && !strings.Contains(err.Error(), c.wantErr):
				t.Fatalf("error = %v, want one containing %q", err, c.wantErr)
			}
		})
	}
}

// releasedWithEntry makes the commit of a run whose release list holds the entry already, which someone wrote with the notes of
// the release before the run, and whose other files say 0.1.0.
func releasedWithEntry(t *testing.T, entry string) (repo testRepo, released string) {
	t.Helper()
	repo = newTestRepo(t)
	writeCheckout(t, repo.dir, "0.1.0")
	writeFile(t, repo.dir, MetainfoFile, strings.Replace(readFile(t, repo.dir, MetainfoFile), "<releases>\n", "<releases>\n    "+entry+"\n", 1))
	repo.git("add", "--", ".")
	repo.git("commit", "-q", "-m", "start")
	return repo, repo.git("rev-parse", "HEAD")
}

// set-version adds no entry to a release list that has one for the version, so the check of the version commit reads no date
// from the commit: it refused such a release in the publish job, after everything was signed, when the date was not right
// after the version. What the entry says stays as the person wrote it.
func TestCheckVersionCommitWithAReleaseListThatHasTheVersion(t *testing.T) {
	for _, entry := range []string{
		`<release version="1.0.0" date="2027-01-01"><description><p>First</p></description></release>`,
		`<release version="1.0.0" type="stable" date="2027-01-01"/>`,
		`<release version="1.0.0" timestamp="1798761600"/>`,
		`<release date="2027-01-01" version="1.0.0"/>`,
	} {
		t.Run(entry, func(t *testing.T) {
			repo, released := releasedWithEntry(t, entry)
			commit := commitVersion(t, repo, "1.0.0", "2027-01-02")
			if err := CheckVersionCommit(Git{Dir: repo.dir}, "1.0.0", released, commit); err != nil {
				t.Errorf("the commit of the build job was refused: %v", err)
			}
		})
	}

	repo, released := releasedWithEntry(t, `<release version="1.0.0" type="stable" date="2027-01-01"/>`)
	setVersion(t, repo, "1.0.0", "2027-01-02")
	writeFile(t, repo.dir, MetainfoFile, strings.Replace(readFile(t, repo.dir, MetainfoFile), `type="stable"`, `type="development"`, 1))
	changed := commitFiles(t, repo, "Release v1.0.0", VersionFile, AppFile, PhoneConfigFile, MetainfoFile)
	if err := CheckVersionCommit(Git{Dir: repo.dir}, "1.0.0", released, changed); err == nil || !strings.Contains(err.Error(), "is not what set-version writes") {
		t.Errorf("a version commit that changes the entry: %v", err)
	}
}

// A run whose files say the version already makes no version commit, and there is none to push: an empty one that someone puts
// in its place is refused, as is one that changes what the files say.
func TestCheckVersionCommitRefusesACommitWhereThereIsNothingToSet(t *testing.T) {
	repo := newTestRepo(t)
	writeCheckout(t, repo.dir, "1.0.0")
	repo.git("add", "--", ".")
	repo.git("commit", "-q", "-m", "start")
	released := repo.git("rev-parse", "HEAD")
	repo.git("commit", "-q", "--allow-empty", "-m", "Release v1.0.0")
	empty := repo.git("rev-parse", "HEAD")
	if err := CheckVersionCommit(Git{Dir: repo.dir}, "1.0.0", released, empty); err == nil || !strings.Contains(err.Error(), "say 1.0.0 already") {
		t.Fatalf("an empty version commit: %v", err)
	}
}

func TestCheckSaysVersion(t *testing.T) {
	repo, released := newVersionRepo(t)
	git := Git{Dir: repo.dir}
	if err := CheckSaysVersion(git, "0.1.0", released); err != nil {
		t.Errorf("the files say 0.1.0: %v", err)
	}
	if err := CheckSaysVersion(git, "1.0.0", released); err == nil || !strings.Contains(err.Error(), "do not say 1.0.0") {
		t.Errorf("the files do not say 1.0.0: %v", err)
	}
	// What the commit has is what counts, and not the files that are in the checkout now.
	setVersion(t, repo, "1.0.0", "2026-11-15")
	if err := CheckSaysVersion(git, "1.0.0", released); err == nil {
		t.Error("the files of the checkout were read, and not those of the commit")
	}
	if err := CheckSaysVersion(git, "0.100.0", released); err == nil || !strings.Contains(err.Error(), "must be below 100") {
		t.Errorf("a version that has no versionCode of its own: %v", err)
	}
}

// The command, as the workflow runs it: it prints what it checked, and an error is an annotation.
func TestCheckVersionCommitRun(t *testing.T) {
	repo, released := newVersionRepo(t)
	commit := commitVersion(t, repo, "1.0.0", "2026-11-15")
	run := func(args ...string) error {
		return CheckVersionCommitRun(append([]string{"--root", repo.dir, "--released", released}, args...))
	}
	if err := run("--version", "1.0.0", commit); err != nil {
		t.Errorf("the version commit: %v", err)
	}
	if err := run("--version", "1.0.0", released); !errors.Is(err, ErrReported) {
		t.Errorf("the commit of the run as its own version commit: %v", err)
	}
	if err := run("--version", "0.1.0"); err != nil {
		t.Errorf("a run that sets no version, whose files say it: %v", err)
	}
	if err := run("--version", "1.0.0"); !errors.Is(err, ErrReported) {
		t.Errorf("a run that sets no version, whose files do not say it: %v", err)
	}
	if err := run("--version", "1.0.0", commit, commit); !errors.Is(err, ErrReported) {
		t.Errorf("two commits: %v", err)
	}
}
