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
// other environments) and what is secret (the paired devices, the variables that look like keys) is never in the file.

package settings

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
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

// ErrNotExport reports a file that is no export of the settings, or one of a newer format.
var ErrNotExport = errors.New("this is not an export of the settings of vfox-plus")

// portableKeys are the keys of the settings that an export holds.
var portableKeys = []string{
	"theme", "useSystemColor", "seedColor", "motion", "language", "railExpanded", "overviewList",
	"lightweight", "editor", "updateMirror", "searches", "extraEnvironment", "projects", "ignoredFindings", "groups",
}

// secretName matches the name of an environment variable that holds a secret, which an export leaves out.
var secretName = regexp.MustCompile(`(?i)(TOKEN|SECRET|PASSWORD|PASSWD|CREDENTIAL|PRIVATE|API_?KEY|ACCESS_?KEY|AUTH|(^|_)KEY($|_))`)

// IsSecretName reports whether the environment variable name looks like it holds a secret.
func IsSecretName(name string) bool { return secretName.MatchString(name) }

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
		if !IsSecretName(key) {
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
// and sets the groups of its names; nothing of current is taken away. current is not changed.
func Import(data []byte, current AppSettings) (AppSettings, error) {
	if len(data) > MaxExportSize {
		return current, fmt.Errorf("%w: the file is larger than %d bytes", ErrNotExport, MaxExportSize)
	}
	var envelope struct {
		App      string                 `json:"app"`
		Kind     string                 `json:"kind"`
		Version  int                    `json:"version"`
		Settings map[string]interface{} `json:"settings"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.App != ExportApp || envelope.Kind != ExportKind || envelope.Settings == nil {
		return current, ErrNotExport
	}
	if envelope.Version < 1 || envelope.Version > ExportVersion {
		return current, fmt.Errorf("%w: the format %d is not one that this version reads", ErrNotExport, envelope.Version)
	}
	file := SettingsFromJSON(envelope.Settings)
	has := func(key string) bool { _, ok := envelope.Settings[key]; return ok }
	result := current.Clone()
	if has("theme") {
		result.Theme = file.Theme
	}
	if has("useSystemColor") {
		result.UseSystemColor = file.UseSystemColor
	}
	if has("seedColor") {
		result.SeedColor = file.SeedColor
	}
	if has("motion") {
		result.Motion = file.Motion
	}
	if has("language") {
		result.Language = file.Language
	}
	if has("railExpanded") {
		result.RailExpanded = file.RailExpanded
	}
	if has("overviewList") {
		result.OverviewList = file.OverviewList
	}
	// An export of an older version may name the choice of the picture of the installations (activityView): nobody chooses it
	// now (the family of the task that the overview shows does), so the key is read, and nothing of it is taken in.
	if has("lightweight") {
		result.Lightweight = file.Lightweight
	}
	if has("editor") {
		result.Editor = file.Editor
	}
	if has("updateMirror") {
		result.UpdateMirror = file.UpdateMirror
	}
	if result.Searches == nil {
		result.Searches = map[string]string{}
	}
	maps.Copy(result.Searches, file.Searches)
	if result.ExtraEnvironment == nil {
		result.ExtraEnvironment = map[string]string{}
	}
	for key, value := range file.ExtraEnvironment {
		if !IsSecretName(key) {
			result.ExtraEnvironment[key] = value
		}
	}
	for _, folder := range file.Projects {
		if !slices.Contains(result.Projects, folder) {
			result.Projects = append(result.Projects, folder)
		}
	}
	for _, id := range file.IgnoredFindings {
		if !slices.Contains(result.IgnoredFindings, id) {
			result.IgnoredFindings = append(result.IgnoredFindings, id)
		}
	}
	for _, group := range file.Groups {
		// A project is in one group: the group of the file takes it from the one that had it.
		for i := range result.Groups {
			if !strings.EqualFold(result.Groups[i].Name, group.Name) {
				result.Groups[i].Projects = slices.DeleteFunc(result.Groups[i].Projects, func(folder string) bool { return slices.Contains(group.Projects, folder) })
			}
		}
		if index := GroupNamed(result.Groups, group.Name); index >= 0 {
			result.Groups[index] = group.Clone()
		} else {
			result.Groups = append(result.Groups, group.Clone())
		}
	}
	return result, nil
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
	listed := func(field string, was, now []string) {
		for _, one := range now {
			if !slices.Contains(was, one) {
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
