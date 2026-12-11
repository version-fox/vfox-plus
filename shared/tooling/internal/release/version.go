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
	"strings"
)

// Request is what the workflow knows about the run that asks for a release.
type Request struct {
	Event   string // GITHUB_EVENT_NAME
	Ref     string // GITHUB_REF
	RefName string // GITHUB_REF_NAME
	Input   string // the version typed for a manual run
}

// Repository is the part of the checkout that CheckVersion reads.
type Repository interface {
	// TagExists reports whether the tag exists.
	TagExists(tag string) (bool, error)
	// Tags lists the tags that start with v.
	Tags() ([]string, error)
	// ReadFile reads a file, by its path from the root of the checkout.
	ReadFile(path string) (string, error)
}

// CheckVersion returns the version that the run publishes, or the reason why the
// run cannot release it.
//
// A run that someone starts by hand publishes the version in its input, from
// main: the version must be new, so no tag has it, and it is newer than the newest
// tag. A run that a tag starts publishes the version of the tag, and the commit of
// the tag must say that version in the files that carry it. A rehearsal publishes
// nothing, and builds the version that RehearsalVersion gives.
func CheckVersion(req Request, repo Repository) (string, error) {
	if req.Event == EventRehearsal {
		return RehearsalVersion(repo)
	}
	manual := req.Event == EventManual
	version := req.Input
	if manual {
		if req.Ref != mainRef {
			return "", fmt.Errorf("Run the release from main, not from %s", req.RefName)
		}
	} else {
		version = strings.TrimPrefix(req.RefName, "v")
	}
	// Every space goes, as tr -d '[:space:]' removed it in the shell.
	version = strings.Join(strings.Fields(version), "")
	mine, err := parseRelease(version)
	if err != nil {
		return "", err
	}
	if !manual {
		if err := checkFiles(version, repo.ReadFile); err != nil {
			return "", fmt.Errorf("The commit of v%s must say %s in %s, %s, %s and the metainfo: %w",
				version, version, VersionFile, AppFile, PhoneConfigFile, err)
		}
		return version, nil
	}
	exists, err := repo.TagExists("v" + version)
	if err != nil {
		return "", err
	}
	if exists {
		return "", fmt.Errorf("Tag v%s exists already", version)
	}
	tags, err := repo.Tags()
	if err != nil {
		return "", err
	}
	if newest := newestTag(tags); newest != "" {
		theirs, _ := parse(newest[1:]) // newestTag returns only versions
		if compareVersions(mine, theirs) <= 0 {
			return "", fmt.Errorf("v%s is not newer than %s", version, newest)
		}
	}
	return version, nil
}

// RehearsalVersion is the version that a rehearsal of the release builds: the one after the newer of the version that the
// files say and the newest tag, the next patch, or the next minor or major where the number would reach 100. It is new, so
// the rehearsal sets it and makes the version commit as a release does, and it passes the checks of a release that someone
// starts by hand from main, which the rehearsal plays.
func RehearsalVersion(repo Repository) (string, error) {
	text, err := repo.ReadFile(VersionFile)
	if err != nil {
		return "", err
	}
	said := strings.Join(strings.Fields(text), "")
	newest, err := parse(said)
	if err != nil || !versionPattern.MatchString(said) {
		return "", fmt.Errorf("%s does not say a version (major.minor.patch): %q", VersionFile, said)
	}
	tags, err := repo.Tags()
	if err != nil {
		return "", err
	}
	if tag := newestTag(tags); tag != "" {
		if theirs, _ := parse(tag[1:]); compareVersions(theirs, newest) > 0 { // newestTag returns only versions
			newest = theirs
		}
	}
	next := [3]int{newest[0], newest[1], newest[2] + 1}
	if next[2] >= codeBase || next[1] >= codeBase {
		next = [3]int{newest[0], newest[1] + 1, 0}
	}
	if next[1] >= codeBase {
		next = [3]int{newest[0] + 1, 0, 0}
	}
	version := fmt.Sprintf("%d.%d.%d", next[0], next[1], next[2])
	return CheckVersion(Request{Event: EventManual, Ref: mainRef, RefName: "main", Input: version}, repo)
}

// checkFiles reports an error unless the files that carry the version all say it.
func checkFiles(version string, read func(path string) (string, error)) error {
	versionText, err := read(VersionFile)
	if err != nil {
		return err
	}
	app, err := read(AppFile)
	if err != nil {
		return err
	}
	phone, err := read(PhoneConfigFile)
	if err != nil {
		return err
	}
	metainfo, err := read(MetainfoFile)
	if err != nil {
		return err
	}
	if strings.Join(strings.Fields(versionText), "") != version {
		return fmt.Errorf("%s does not say %s", VersionFile, version)
	}
	if !strings.Contains(app, `const Version = "`+version+`"`) {
		return fmt.Errorf("%s does not say %s", AppFile, version)
	}
	if said, err := phoneConfigVersion(phone); err != nil || said != version {
		return fmt.Errorf("%s does not say %s", PhoneConfigFile, version)
	}
	if _, listed, err := releaseEntry(metainfo, version); err != nil {
		return err
	} else if !listed {
		return fmt.Errorf("%s has no release %s", MetainfoFile, version)
	}
	return nil
}
