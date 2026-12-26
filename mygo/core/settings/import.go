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

// The reading of the file of an import (see Import): each key of it is taken only with a value that the setting can have, and
// what a list or a map holds is added to what the settings have, each entry once.

package settings

import (
	"bytes"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strings"
	"unicode/utf8"

	core "github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/update"
)

// importSettings is Import and ImportFromDevice: the second leaves what only the computer changes as it is.
func importSettings(data []byte, current AppSettings, fromDevice bool) (AppSettings, error) {
	object, err := readExportObject(data)
	if err != nil {
		return current, err
	}
	if err := checkEntries(object); err != nil {
		return current, err
	}
	result := current.Clone()
	readPreferences(object, &result, fromDevice)
	if result.Searches == nil {
		result.Searches = map[string]string{}
	}
	readSearches(object, result.Searches)
	if !fromDevice {
		if result.ExtraEnvironment == nil {
			result.ExtraEnvironment = map[string]string{}
		}
		readVariables(object, result.ExtraEnvironment)
		result.Projects = addFolders(result.Projects, object["projects"])
	}
	result.IgnoredFindings = addTexts(result.IgnoredFindings, object["ignoredFindings"])
	// The groups come last: a member of a group is a project of the settings that are made.
	mergeGroups(&result, readFileGroups(object["groups"], result.Projects))
	return result, nil
}

// readExportObject reads the envelope of a file and returns the settings that it holds, as decoded JSON. A file that begins with
// the byte order mark of UTF-8, which an editor of Windows may write, is read without it, as the web interface reads it.
func readExportObject(data []byte) (map[string]interface{}, error) {
	if len(data) > MaxExportSize {
		return nil, fmt.Errorf("%w: the file is larger than %d bytes", ErrNotExport, MaxExportSize)
	}
	data = bytes.TrimPrefix(data, []byte("\uFEFF"))
	var envelope struct {
		App      string                 `json:"app"`
		Kind     string                 `json:"kind"`
		Version  int                    `json:"version"`
		Settings map[string]interface{} `json:"settings"`
	}
	if err := json.Unmarshal(data, &envelope); err != nil || envelope.App != ExportApp || envelope.Kind != ExportKind || envelope.Settings == nil {
		return nil, ErrNotExport
	}
	if envelope.Version < 1 || envelope.Version > ExportVersion {
		return nil, fmt.Errorf("%w: the format %d is not one that this version reads", ErrNotExport, envelope.Version)
	}
	return envelope.Settings, nil
}

// checkEntries refuses a file whose lists hold more than an import takes (see MaxImportedProjects), before any work is done on
// them: the work of an import and the lines that a preview of it lists follow what the file holds, and no file of a person has
// near as many.
func checkEntries(object map[string]interface{}) error {
	tooMany := func(list string, most int) error {
		return fmt.Errorf("%w: more than %d entries in %s", ErrNotExport, most, list)
	}
	for _, c := range []struct {
		key  string
		most int
	}{{"projects", MaxImportedProjects}, {"ignoredFindings", MaxImportedFindings}, {"groups", MaxImportedGroups}} {
		if list, ok := object[c.key].([]interface{}); ok && len(list) > c.most {
			return tooMany(c.key, c.most)
		}
	}
	for _, c := range []struct {
		key  string
		most int
	}{{"extraEnvironment", MaxImportedVariables}, {"searches", MaxImportedSearches}} {
		if entries, ok := object[c.key].(map[string]interface{}); ok && len(entries) > c.most {
			return tooMany(c.key, c.most)
		}
	}
	groups, _ := object["groups"].([]interface{})
	for _, item := range groups {
		if group, ok := item.(map[string]interface{}); ok {
			if members, ok := group["projects"].([]interface{}); ok && len(members) > MaxImportedMembers {
				return tooMany("the projects of a group", MaxImportedMembers)
			}
		}
	}
	return nil
}

// readPreferences takes the preferences that the file names, each with a value that it can have. One with another value stays
// as it is, as if the file did not name it: a file that was edited by hand, or written by a newer version, resets nothing.
func readPreferences(object map[string]interface{}, result *AppSettings, fromDevice bool) {
	if theme, ok := object["theme"].(string); ok {
		switch ThemePreference(theme) {
		case ThemeSystem, ThemeLight, ThemeDark:
			result.Theme = ThemePreference(theme)
		}
	}
	if use, ok := object["useSystemColor"].(bool); ok {
		result.UseSystemColor = use
	}
	// JSON numbers decode as float64. Zero is no colour that the application offers: it would paint the theme black.
	if seed, ok := object["seedColor"].(float64); ok && seed > 0 && seed <= math.MaxUint32 && seed == math.Trunc(seed) {
		result.SeedColor = uint32(seed)
	}
	if motion, ok := object["motion"].(string); ok {
		switch MotionPreference(motion) {
		case MotionSystem, MotionFull, MotionReduced:
			result.Motion = MotionPreference(motion)
		}
	}
	if language, ok := object["language"].(string); ok {
		switch LanguagePreference(language) {
		case LanguageSystem, LanguageEnglish, LanguageSimplifiedChinese:
			result.Language = LanguagePreference(language)
		}
	}
	if expanded, ok := object["railExpanded"].(bool); ok {
		result.RailExpanded = expanded
	}
	if list, ok := object["overviewList"].(bool); ok {
		result.OverviewList = list
	}
	// An export of an older version may name the choice of the picture of the installations (activityView): nobody chooses it
	// now (the family of the task that the overview shows does), so the key is read, and nothing of it is taken in.
	if lightweight, ok := object["lightweight"].(bool); ok {
		result.Lightweight = lightweight
	}
	// The editor is the command that "Open in editor" runs on the computer, which no device may name.
	if editor, ok := object["editor"].(string); ok && !fromDevice {
		result.Editor = strings.TrimSpace(editor)
	}
	// The mirror is checked as the web interface checks it, so that a file that was edited by hand cannot name another scheme.
	if mirror, ok := object["updateMirror"].(string); ok && update.ValidMirror(mirror) {
		result.UpdateMirror = strings.TrimSpace(mirror)
	}
}

// readSearches adds the choices of searches that the file names, each for the name of a plugin that vfox can store
// (core.IsValidPluginName) and with a value that the command takes as the argument of its search (core.IsValidSearchArgument):
// the two checks that `vfox search <plugin> <argument>` makes, so that nothing is kept that no search could be run with.
//
// Whether the value is one of the choices of the profile of the plugin is not checked, since the settings know no profile. A
// value that is none is kept all the same, and is as if there were none where the plugin is shown, which takes the default for a
// value that the profile does not offer; the route by which a device sets a choice (PUT /api/sdks/<name>/search) refuses it
// (unknownSearch), which an import does not.
func readSearches(object map[string]interface{}, into map[string]string) {
	searches, _ := object["searches"].(map[string]interface{})
	for plugin, value := range searches {
		if text, ok := value.(string); ok && core.IsValidPluginName(plugin) && core.IsValidSearchArgument(text) {
			into[plugin] = text
		}
	}
}

// readVariables adds the variables of vfox that the file names, but for those that are secret (see IsSecretVariable): a file may
// carry what an export would have left out.
func readVariables(object map[string]interface{}, into map[string]string) {
	variables, _ := object["extraEnvironment"].(map[string]interface{})
	for name, value := range variables {
		// A name that is not one of a variable would be passed to the environment as it is, which the text form refuses too.
		if text, ok := value.(string); ok && isEnvironmentKey(name) && !IsSecretVariable(name, text) {
			into[name] = text
		}
	}
}

// addFolders adds the folders of the projects that value lists to have, each cleaned (see CleanFolder, by the style that the
// folder is written in) and once; a folder that is no absolute path is not one that a project can be, and is left out.
func addFolders(have []string, value interface{}) []string {
	list, _ := value.([]interface{})
	known := setOf(have)
	for _, item := range list {
		text, ok := item.(string)
		if !ok {
			continue
		}
		if folder, ok := cleanFolderOfItsStyle(text); ok && !known.has(folder) {
			known.add(folder)
			have = append(have, folder)
		}
	}
	return have
}

// addTexts adds the texts that value lists to have, each once and none empty.
func addTexts(have []string, value interface{}) []string {
	list, _ := value.([]interface{})
	known := setOf(have)
	for _, item := range list {
		if text, ok := item.(string); ok && text != "" && !known.has(text) {
			known.add(text)
			have = append(have, text)
		}
	}
	return have
}

// readFileGroups reads the groups of a file, leaving out what cannot be one: a group without a name or with a name of more
// than MaxGroupName characters, a name that an earlier group has, and a member that is no project (one of projects, which are
// the folders that the settings have) or that an earlier group has (a project is in one group). The members are cleaned as the
// folders of projects are, and the versions are those that a group holds (see readVersions).
func readFileGroups(value interface{}, projects []string) []ProjectGroup {
	list, _ := value.([]interface{})
	listed := setOf(projects)
	taken := setOf(nil)
	var groups []ProjectGroup
	for _, item := range list {
		object, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := object["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" || utf8.RuneCountInString(name) > MaxGroupName || GroupNamed(groups, name) >= 0 {
			continue
		}
		group := ProjectGroup{Name: name}
		members, _ := object["projects"].([]interface{})
		for _, member := range members {
			text, ok := member.(string)
			if !ok {
				continue
			}
			if folder, ok := cleanFolderOfItsStyle(text); ok && listed.has(folder) && !taken.has(folder) {
				taken.add(folder)
				group.Projects = append(group.Projects, folder)
			}
		}
		group.Versions = readVersions(object["versions"])
		groups = append(groups, group)
	}
	return groups
}

// readVersions reads the versions of a group of a file as a group holds them (see MaxGroupVersions): the pairs of a plugin that
// vfox can store (core.IsValidPluginName) and a version that it takes (core.IsValidVersion), and no other, and of those the first
// MaxGroupVersions by the name of the plugin. What is left out does not count against the limit, and a map has no order of its
// own, so that the same file makes the same group. Every other way to a group holds it to the same (a change of the versions, and
// the group that an undo puts back), and a file is the way that anybody may write: a version such as `1 2;rm -rf /` that was kept
// would be shown as one of the group, and a group of any number of plugins would fill every list that shows it. It returns nil
// where nothing is left.
func readVersions(value interface{}) map[string]string {
	versions, _ := value.(map[string]interface{})
	var plugins []string
	for sdk, version := range versions {
		if text, ok := version.(string); ok && core.IsValidPluginName(sdk) && core.IsValidVersion(text) {
			plugins = append(plugins, sdk)
		}
	}
	slices.Sort(plugins)
	var held map[string]string
	for _, sdk := range plugins[:min(len(plugins), MaxGroupVersions)] {
		if held == nil {
			held = map[string]string{}
		}
		held[sdk] = versions[sdk].(string)
	}
	return held
}

// mergeGroups adds the groups of a file to the groups of result. A group of the name of one that result has (as GroupNamed says)
// is added to it: it gets the members that it lacks, and the versions of the file win for the plugins that both name, while those
// that only the file names are added as far as MaxGroupVersions leaves room (see mergeVersions). A project is in one group, so a
// group of the file takes its members from the groups that had them, but for the group of its own name, which keeps what it has.
func mergeGroups(result *AppSettings, incoming []ProjectGroup) {
	if len(incoming) == 0 {
		return
	}
	owner := map[string]int{}
	for i, group := range incoming {
		for _, folder := range group.Projects {
			owner[folder] = i
		}
	}
	for i := range result.Groups {
		own := slices.IndexFunc(incoming, func(group ProjectGroup) bool { return strings.EqualFold(group.Name, result.Groups[i].Name) })
		result.Groups[i].Projects = slices.DeleteFunc(result.Groups[i].Projects, func(folder string) bool {
			index, claimed := owner[folder]
			return claimed && index != own
		})
	}
	for _, group := range incoming {
		index := GroupNamed(result.Groups, group.Name)
		if index < 0 {
			result.Groups = append(result.Groups, group)
			continue
		}
		merged := &result.Groups[index]
		has := setOf(merged.Projects)
		for _, folder := range group.Projects {
			if !has.has(folder) {
				merged.Projects = append(merged.Projects, folder)
			}
		}
		if len(group.Versions) > 0 {
			if merged.Versions == nil {
				merged.Versions = map[string]string{}
			}
			mergeVersions(merged.Versions, group.Versions)
		}
	}
}

// mergeVersions adds the versions of a group of a file to those that the group of the same name has (have, which it changes):
// the version of the file wins for a plugin that both name, and a plugin that only the file names is added while the group holds
// fewer than MaxGroupVersions, in the order of the names of the plugins, so that the same file makes the same group. Each of the
// two holds a hundred at most, and the sum of them is not what a group holds: what the group had is never taken away to make
// room, and a group that held more than it may (a file of settings that was written by hand) is not grown by an import.
func mergeVersions(have, incoming map[string]string) {
	for _, sdk := range slices.Sorted(maps.Keys(incoming)) {
		if _, held := have[sdk]; !held && len(have) >= MaxGroupVersions {
			continue
		}
		have[sdk] = incoming[sdk]
	}
}

// stringSet is a set of texts: the lists of an import are searched for what they hold once for each entry of a file, which a
// search of the list would make as many times as the list is long.
type stringSet map[string]struct{}

// setOf is the set of the entries of list.
func setOf(list []string) stringSet {
	set := make(stringSet, len(list))
	for _, one := range list {
		set[one] = struct{}{}
	}
	return set
}

func (s stringSet) has(one string) bool { _, ok := s[one]; return ok }

func (s stringSet) add(one string) { s[one] = struct{}{} }
