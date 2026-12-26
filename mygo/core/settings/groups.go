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

package settings

import (
	"maps"
	"slices"
	"strings"
)

// MaxGroupName is the longest name of a group, in characters. The groups that the person makes are held to it, and so are
// those that an import brings in.
const MaxGroupName = 48

// MaxGroupVersions is how many versions a group holds, one for each plugin: far more than a person keeps in one, and what bounds
// what another device, or a file that is imported, may have the group hold. The versions that are set, those that an undo puts back
// and those that an import brings in are all held to it, and state.MaxGroupVersions is this constant, and no other that has to be
// kept equal to it.
const MaxGroupVersions = 100

// A ProjectGroup is projects that the user keeps on the same versions: the versions
// of its SDKs are those of every project in it. Changing a version of the group uses
// it in each of its projects (`vfox use --project`); the group itself only
// remembers them.
//
// A project is in at most one group.
type ProjectGroup struct {
	// Name is what the group is called; no two groups have the same name.
	Name string `json:"name"`
	// Projects are the folders of its projects, in the order they were added; each
	// is a folder of the environment that the group belongs to.
	Projects []string `json:"projects,omitempty"`
	// Versions are the versions of the group by the name of the plugin: the version
	// that each of its projects uses.
	Versions map[string]string `json:"versions,omitempty"`
}

// Clone returns a copy that shares nothing with g.
func (g ProjectGroup) Clone() ProjectGroup {
	g.Projects = slices.Clone(g.Projects)
	g.Versions = maps.Clone(g.Versions)
	return g
}

// Equal reports whether two groups are equal.
func (g ProjectGroup) Equal(other ProjectGroup) bool {
	return g.Name == other.Name && slices.Equal(g.Projects, other.Projects) && maps.Equal(g.Versions, other.Versions)
}

// CloneGroups returns a copy of groups that shares nothing with it.
func CloneGroups(groups []ProjectGroup) []ProjectGroup {
	if groups == nil {
		return nil
	}
	copied := make([]ProjectGroup, len(groups))
	for i, group := range groups {
		copied[i] = group.Clone()
	}
	return copied
}

// EqualGroups reports whether two lists of groups are equal.
func EqualGroups(a, b []ProjectGroup) bool { return slices.EqualFunc(a, b, ProjectGroup.Equal) }

// GroupOf returns the index of the group that holds the project in folder, or -1.
func GroupOf(groups []ProjectGroup, folder string) int {
	return slices.IndexFunc(groups, func(group ProjectGroup) bool { return slices.Contains(group.Projects, folder) })
}

// GroupNamed returns the index of the group called name, or -1. Names are the same
// whatever their case.
func GroupNamed(groups []ProjectGroup, name string) int {
	return slices.IndexFunc(groups, func(group ProjectGroup) bool { return strings.EqualFold(group.Name, name) })
}

// readGroups reads the groups of decoded JSON, leaving out what cannot be one: a group
// without a name, a name that an earlier group has, and a project that an earlier group
// has (a project is in one group).
func readGroups(value interface{}) []ProjectGroup {
	list, _ := value.([]interface{})
	var groups []ProjectGroup
	for _, item := range list {
		object, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		name, _ := object["name"].(string)
		name = strings.TrimSpace(name)
		if name == "" || GroupNamed(groups, name) >= 0 {
			continue
		}
		group := ProjectGroup{Name: name}
		for _, folder := range readProjects(object["projects"]) {
			if GroupOf(groups, folder) < 0 {
				group.Projects = append(group.Projects, folder)
			}
		}
		if versions, ok := object["versions"].(map[string]interface{}); ok {
			for sdk, version := range versions {
				if text, ok := version.(string); ok && sdk != "" && text != "" {
					if group.Versions == nil {
						group.Versions = map[string]string{}
					}
					group.Versions[sdk] = text
				}
			}
		}
		groups = append(groups, group)
	}
	return groups
}
