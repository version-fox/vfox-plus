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

// The settings that move between computers: the preferences, the projects, their groups and the findings that the person
// ignores, written to a file and read from one (see docs/en/dev/architecture.md#export-and-import-of-the-settings). What
// belongs to the computer it was written on (the vfox executable, the other devices and their certificate, the SSH hosts, the
// other environments) and what is secret (the paired devices, the variables that look like keys or whose value carries a user
// name in an address) is never in the file.

package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// The envelope of an export.
const (
	// ExportApp and ExportKind say what the file is.
	ExportApp  = "vfox-plus"
	ExportKind = "settings"
	// ExportVersion is the version of the format.
	ExportVersion = 1
	// MaxExportSize is the largest file that is read.
	MaxExportSize = 1 << 20
)

// The most that an import takes of a list of the file. A file that has more is not an export (ErrNotExport), so that the work of
// an import, and the lines that the preview of it lists, are bounded by what a person has and not by what a file of the largest
// size holds: some dozens of projects, a few groups, a few variables.
const (
	// MaxImportedProjects is the most folders that the projects of a file list.
	MaxImportedProjects = 5000
	// MaxImportedFindings is the most findings that the ignored findings of a file list.
	MaxImportedFindings = 5000
	// MaxImportedVariables is the most variables that the extra environment of a file names.
	MaxImportedVariables = 1000
	// MaxImportedGroups is the most groups that a file has.
	MaxImportedGroups = 200
	// MaxImportedMembers is the most projects that one group of a file lists.
	MaxImportedMembers = 5000
	// MaxImportedSearches is the most choices of searches that a file names.
	MaxImportedSearches = 1000
)

// ErrNotExport reports a file that is no export of the settings, or one of a newer format.
var ErrNotExport = errors.New("this is not an export of the settings of vfox-plus")

// portableKeys are the keys of the settings that an export holds.
var portableKeys = []string{
	"theme", "useSystemColor", "seedColor", "motion", "language", "railExpanded", "overviewList",
	"lightweight", "editor", "updateMirror", "searches", "extraEnvironment", "projects", "ignoredFindings", "groups",
}

// secretName matches the name of an environment variable that holds a secret, which an export leaves out. KEY, PAT (a personal
// access token), PASS, PASSPHRASE and PWD are words of the name, between the underscores that it has: the names KEYBOARD_LAYOUT,
// PATH, PATHEXT, BYPASS_LIST and OLDPWD are no secrets.
var secretName = regexp.MustCompile(`(?i)(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|PRIVATE|COOKIE|SESSION|API_?KEY|ACCESS_?KEY|AUTH|(^|_)(KEY|PAT|PASS|PASSPHRASE|PWD)($|_))`)

// absolutePath matches a path from the root: of Linux, or of a drive of Windows.
var absolutePath = regexp.MustCompile(`^(/|[A-Za-z]:[\\/])`)

// addressWithUser matches an address that names a user with a password: scheme://user:password@host, where the authority ends at a
// / ? or #, or, without a scheme, user:password@host, where the host is a host name (letters, digits, hyphens and dots, with a
// letter in it, so that a version such as 22.21.0 is none), an IPv4 address with a port, or a name with a port (as proxy.example:8080
// is). The user and the password of the second form have no backslash and the user is at least two characters, so that a Windows
// path such as C:\vfox\cache\nodejs@22.21.0 or C:/tools/a@b.c (a drive letter first) is no address. The password of the second form
// may hold / ? and #, but not start with // (that is a scheme, which the first form is about), and it has no white space before the
// @. What follows the host is not looked at, and an @ after one of them is no user. A name that is none of a host, such as a single
// word, is no address either.
var addressWithUser = regexp.MustCompile(`(?i)[a-z][a-z0-9+.\-]*://[^/?#\s@]*@|(^|[\s,;=])[^\s/?#@:\\]{2,}:(?:[^/\s@\\]|/[^/\s@\\])[^\s@\\]*@(?:[a-z0-9.\-]*[a-z][a-z0-9.\-]*(?::[0-9]+)?|[0-9]+(?:\.[0-9]+){3}(?::[0-9]+)?)`)

// IsSecretName reports whether the environment variable name looks like it holds a secret.
func IsSecretName(name string) bool {
	return secretName.MatchString(name)
}

// IsSecretVariable reports whether the environment variable is one that holds a secret: by its name (IsSecretName), or by its
// value, which names a user in an address such as http://alice:hunter2@proxy.corp:8080 or alice:hunter2@proxy.corp:8080. A variable
// that no name of a secret says
// is one all the same where an address carries the credentials of the person: a proxy, a registry.
func IsSecretVariable(name, value string) bool {
	// PWD that holds a path is the working directory that the shell keeps in that variable, and no password.
	if name == "PWD" && (value == "" || absolutePath.MatchString(value)) {
		return false
	}
	return IsSecretName(name) || addressWithUser.MatchString(value)
}

// Export writes the portable settings as the file of an export: JSON with the keys in order.
func Export(current AppSettings) ([]byte, error) {
	portable := DefaultSettings()
	portable.Theme, portable.UseSystemColor, portable.SeedColor = current.Theme, current.UseSystemColor, current.SeedColor
	portable.Motion, portable.Language = current.Motion, current.Language
	portable.RailExpanded, portable.OverviewList = current.RailExpanded, current.OverviewList
	portable.Lightweight, portable.Editor, portable.UpdateMirror = current.Lightweight, current.Editor, current.UpdateMirror
	portable.Searches = maps.Clone(current.Searches)
	if portable.Searches == nil {
		portable.Searches = map[string]string{}
	}
	for key, value := range current.ExtraEnvironment {
		if !IsSecretVariable(key, value) {
			portable.ExtraEnvironment[key] = value
		}
	}
	portable.Projects, portable.IgnoredFindings = slices.Clone(current.Projects), slices.Clone(current.IgnoredFindings)
	portable.Groups = CloneGroups(current.Groups)
	var inner map[string]json.RawMessage
	if err := json.Unmarshal([]byte(settingsJSON(portable)), &inner); err != nil {
		return nil, err
	}
	// Only the keys that are portable, whatever else the settings write.
	kept := map[string]json.RawMessage{}
	for _, key := range portableKeys {
		if value, ok := inner[key]; ok {
			kept[key] = value
		}
	}
	envelope := struct {
		App      string                     `json:"app"`
		Kind     string                     `json:"kind"`
		Version  int                        `json:"version"`
		Settings map[string]json.RawMessage `json:"settings"`
	}{ExportApp, ExportKind, ExportVersion, kept}
	var out bytes.Buffer
	encoder := json.NewEncoder(&out)
	encoder.SetIndent("", "  ")
	if err := encoder.Encode(envelope); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

// Import reads an export and returns the settings that applying it to current gives: what the file says replaces the
// preferences it names, adds the projects, the ignored findings, the variables and the choices of searches that current lacks,
// and adds its groups to those of the same names, or makes them. Nothing of current is taken away, but for a project that a
// group of the file holds, which leaves the group that it was in, since a project is in one group. A key whose value is not one
// that the setting can have is as if the file did not name it. The folders are cleaned, and a folder that is no absolute path
// is left out; a member of a group is a project of the settings that are made. The versions of a group are those of a plugin and a
// version that vfox takes, MaxGroupVersions at most (those of the file join the versions of a group of the same name as far as
// that leaves room), and a choice of a search is kept for a plugin and a value that the command takes (see readSearches). A file
// with more entries in a list than the Max... constants allow is no export (ErrNotExport). current is not changed.
//
// The person who applies it sits at the computer, and so may change everything that the file holds. What the file of another
// device may change is ImportFromDevice's.
func Import(data []byte, current AppSettings) (AppSettings, error) {
	return importSettings(data, current, false)
}

// ImportFromDevice is Import for a file that another device sends, which changes what a device may change and leaves what only
// the person at the computer changes as it is: the editor, which the computer runs on "Open in editor", the variables of vfox,
// which every task of it runs with, and the projects, which a device adds only where the computer suggests them (the vfox
// executable is never in a file). The groups that the file names take as members the projects that current has, and no others,
// and the mirror is taken when it is one that the web interface of a device may set (update.ValidMirror). The preview of an
// import by a device lists the differences of this result, and so never one that its application would not make.
func ImportFromDevice(data []byte, current AppSettings) (AppSettings, error) {
	return importSettings(data, current, true)
}

// Difference is one thing that applying an import changes.
type Difference struct {
	// Field is what changes, such as `theme`, `projects`, `groups` or `extraEnvironment`; Subject says which one of a list or a
	// map, such as the folder of a project, and is empty for a field of one value.
	Field   string `json:"field"`
	Subject string `json:"subject,omitempty"`
	// Was and Now are the values, empty for what was not there or is not any more.
	Was string `json:"was,omitempty"`
	Now string `json:"now,omitempty"`
}

// Differences lists what changes from before to after among the portable settings, in the order of portableKeys.
func Differences(before, after AppSettings) []Difference {
	var found []Difference
	scalar := func(field, was, now string) {
		if was != now {
			found = append(found, Difference{Field: field, Was: was, Now: now})
		}
	}
	scalar("theme", string(before.Theme), string(after.Theme))
	scalar("useSystemColor", strconv.FormatBool(before.UseSystemColor), strconv.FormatBool(after.UseSystemColor))
	scalar("seedColor", strconv.FormatUint(uint64(before.SeedColor), 16), strconv.FormatUint(uint64(after.SeedColor), 16))
	scalar("motion", string(before.Motion), string(after.Motion))
	scalar("language", string(before.Language), string(after.Language))
	scalar("railExpanded", strconv.FormatBool(before.RailExpanded), strconv.FormatBool(after.RailExpanded))
	scalar("overviewList", strconv.FormatBool(before.OverviewList), strconv.FormatBool(after.OverviewList))
	scalar("lightweight", strconv.FormatBool(before.Lightweight), strconv.FormatBool(after.Lightweight))
	scalar("editor", before.Editor, after.Editor)
	scalar("updateMirror", before.UpdateMirror, after.UpdateMirror)
	mapped := func(field string, was, now map[string]string) {
		keys := slices.Collect(maps.Keys(now))
		sort.Strings(keys)
		for _, key := range keys {
			if old, ok := was[key]; !ok || old != now[key] {
				found = append(found, Difference{Field: field, Subject: key, Was: old, Now: now[key]})
			}
		}
	}
	mapped("searches", before.Searches, after.Searches)
	mapped("extraEnvironment", before.ExtraEnvironment, after.ExtraEnvironment)
	// A set tells what was there: a search of the list for each entry of the other would take the square of their length.
	listed := func(field string, was, now []string) {
		known := setOf(was)
		for _, one := range now {
			if !known.has(one) {
				found = append(found, Difference{Field: field, Subject: one})
			}
		}
	}
	listed("projects", before.Projects, after.Projects)
	listed("ignoredFindings", before.IgnoredFindings, after.IgnoredFindings)
	for _, group := range after.Groups {
		index := GroupNamed(before.Groups, group.Name)
		switch {
		case index < 0:
			found = append(found, Difference{Field: "groups", Subject: group.Name, Now: describeGroup(group)})
		case !before.Groups[index].Equal(group):
			found = append(found, Difference{Field: "groups", Subject: group.Name, Was: describeGroup(before.Groups[index]), Now: describeGroup(group)})
		}
	}
	return found
}

// describeGroup writes what a group holds in one line: its versions, then its projects.
func describeGroup(group ProjectGroup) string {
	var parts []string
	keys := slices.Collect(maps.Keys(group.Versions))
	sort.Strings(keys)
	for _, key := range keys {
		parts = append(parts, key+"@"+group.Versions[key])
	}
	parts = append(parts, group.Projects...)
	return strings.Join(parts, ", ")
}
