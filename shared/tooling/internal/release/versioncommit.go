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
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// The commit that sets the version is made by the build job of the release, which then runs code that is not ours for about an
// hour (go install of the mygo CLI, Gradle, snapcraft as root), and is handed to the publish job in an artifact. The publish job
// pushes it to main, with the token that can write there, so it pushes nothing that it cannot derive itself: CheckVersionCommit
// derives from the commit that the run is for what the version commit may hold, and refuses any other.

// versionCommitMessage is the message of the commit that a release makes to set its version (release.yml, Set the version).
func versionCommitMessage(version string) string {
	return "Release v" + version
}

// anyDate is a date for set-version where the release list has an entry for the version already, as it adds none then and
// the date goes nowhere.
const anyDate = "1970-01-01"

// entryDate is the date that set-version is run with to derive the version commit: that of the entry that the commit adds to
// the release list, and anyDate where the released commit has an entry for the version, which set-version keeps as it is.
func entryDate(g Git, version, released, commit string) (string, error) {
	before, err := g.ReadFileAt(released, MetainfoFile)
	if err != nil {
		return "", err
	}
	if _, listed, err := releaseEntry(before, version); err != nil {
		return "", err
	} else if listed {
		return anyDate, nil
	}
	after, err := g.ReadFileAt(commit, MetainfoFile)
	if err != nil {
		return "", err
	}
	date, listed, err := releaseEntry(after, version)
	if err != nil {
		return "", err
	}
	if !listed || date == "" {
		return "", fmt.Errorf("%s has no release %s with a date", MetainfoFile, version)
	}
	return date, nil
}

// versionFilesAfterSetVersion returns the files that carry the version, by their paths from the root, as SetVersion writes
// them when it is run on the files that the released commit has.
func versionFilesAfterSetVersion(g Git, released, version, date string) (map[string]string, error) {
	root, err := os.MkdirTemp("", "set-version-")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(root) }()
	for _, file := range versionFiles {
		text, err := g.ReadFileAt(released, file)
		if err != nil {
			return nil, err
		}
		path := filepath.Join(root, filepath.FromSlash(file))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			return nil, err
		}
	}
	if err := SetVersion(root, version, date); err != nil {
		return nil, fmt.Errorf("set-version on %s: %w", short(released), err)
	}
	files := map[string]string{}
	for _, file := range versionFiles {
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(file)))
		if err != nil {
			return nil, err
		}
		files[file] = string(data)
	}
	return files, nil
}

// CheckVersionCommit reports an error unless commit is the commit that the release of version makes on top of released, the
// commit of the run (release.yml, Set the version): what vfxtool set-version writes into the files that carry the version
// and git commit commits with the message "Release v<version>", and nothing else. It derives that from the files of released,
// and the commit has to be the one that it derives:
//
//   - its only parent is released;
//   - its message is "Release v<version>" and nothing more;
//   - its tree is the tree of released with the four files that carry the version as set-version writes them, down to the mode
//     of the files: no other file, and not a character of another content.
//
// The date of the entry that set-version adds to the release list of the metainfo is the only thing that it takes from the
// commit: a run that waits for its approval for days has set the date of the day it started on. That date has to be a date.
// A release list that has an entry for the version already gets none, and nothing is taken from the commit then. Who the
// commit names as its author and committer, and when, are not looked at.
func CheckVersionCommit(g Git, version, released, commit string) error {
	if _, err := parseRelease(version); err != nil {
		return err
	}
	released, err := g.Commit(released)
	if err != nil {
		return fmt.Errorf("the released commit: %w", err)
	}
	commit, err = g.Commit(commit)
	if err != nil {
		return fmt.Errorf("the version commit: %w", err)
	}
	parents, err := g.Parents(commit)
	if err != nil {
		return err
	}
	if !slices.Equal(parents, []string{released}) {
		return fmt.Errorf("the version commit %s has the parents [%s], not only the released commit %s",
			short(commit), shorts(parents), short(released))
	}
	message, err := g.Message(commit)
	if err != nil {
		return err
	}
	if want := versionCommitMessage(version); message != want {
		return fmt.Errorf("the message of the version commit %s is %q, not %q", short(commit), message, want)
	}

	date, err := entryDate(g, version, released, commit)
	if err != nil {
		return err
	}
	files, err := versionFilesAfterSetVersion(g, released, version, date)
	if err != nil {
		return err
	}
	want, err := g.TreeWith(released, files)
	if err != nil {
		return err
	}
	base, err := g.Tree(released)
	if err != nil {
		return err
	}
	if want == base {
		return fmt.Errorf("the files of %s say %s already: the release makes no version commit", short(released), version)
	}
	got, err := g.Tree(commit)
	if err != nil {
		return err
	}
	if got != want {
		differing, err := g.DifferingFiles(want, got)
		if err != nil {
			return err
		}
		return fmt.Errorf("the tree of the version commit %s is not what set-version writes on top of %s (%s, not %s); "+
			"it differs in %s", short(commit), short(released), got, want, strings.Join(differing, ", "))
	}
	return nil
}

// CheckSaysVersion reports an error unless the files of the released commit say the version already, which is the case of a
// run that sets no version: it makes no version commit, and has nothing to push to main.
func CheckSaysVersion(g Git, version, released string) error {
	if _, err := parseRelease(version); err != nil {
		return err
	}
	released, err := g.Commit(released)
	if err != nil {
		return fmt.Errorf("the released commit: %w", err)
	}
	if err := checkFiles(version, func(path string) (string, error) { return g.ReadFileAt(released, path) }); err != nil {
		return fmt.Errorf("the files of %s do not say %s, and there is no version commit: %w", short(released), version, err)
	}
	return nil
}

// shorts is short for each of the object names, separated by spaces.
func shorts(commits []string) string {
	names := make([]string, len(commits))
	for i, commit := range commits {
		names[i] = short(commit)
	}
	return strings.Join(names, " ")
}
