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

// What vfox knows of the projects of a person (see
// docs/en/dev/vfox-cli-contract.md#projects).

package vfox

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/BurntSushi/toml"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// ProjectFile is the file of a project that names the versions that it uses, which
// vfox writes.
const ProjectFile = ".vfox.toml"

// ProjectFiles are the files of a project that vfox reads its versions from: the
// first of them that there is.
var ProjectFiles = []string{ProjectFile, "vfox.toml"}

// ToolVersionsFile is the file of asdf, which vfox reads where a project has none
// of ProjectFiles, and then writes a .vfox.toml beside it.
const ToolVersionsFile = ".tool-versions"

// MaxProjectFile is the largest project file that is read. How deep it may nest
// is MaxProjectDepth.
const MaxProjectFile = 256 << 10

// Requirement is a version of an SDK that a project asks for.
type Requirement struct {
	// Sdk is the name of the plugin.
	Sdk string
	// Version is the version as the file writes it.
	Version string
	// Unlink says that a project use of the version has no symlink in .vfox/sdks,
	// as `vfox use --project --unlink` writes it.
	Unlink bool
}

// Refusal is why the application asks vfox for nothing of a requirement, empty
// where it may.
type Refusal string

// The refusals.
const (
	// RefusedPath: the name of the plugin or the version is a path (see
	// core.IsPath), which vfox would take into the paths of its folders.
	RefusedPath Refusal = "path"
	// RefusedName: the plugin or the version is not one that vfox takes (see
	// IsValidPluginName and IsValidVersion).
	RefusedName Refusal = "invalid"
)

// Refusal says why the application does not hand the requirement to vfox. A
// project, and so its .vfox.toml, may come from anyone.
func (r Requirement) Refusal() Refusal {
	switch {
	case core.IsPath(r.Sdk) || core.IsPath(r.Version):
		return RefusedPath
	case !IsValidPluginName(r.Sdk) || !IsValidVersion(r.Version):
		return RefusedName
	}
	return ""
}

// ParseProjectFile reads the tools of the project file name, one of ProjectFiles,
// by name, as vfox does: each is a version, or a table whose version it is.
//
//	[tools]
//	nodejs = "24.11.1"
//	java = { version = "21.0.8-tem" }
//
// A project file may come from anyone, and the parser takes time that grows with
// the square of how deep a file nests: a file that is larger than MaxProjectFile,
// or nests deeper than MaxProjectDepth, is refused before it is parsed.
func ParseProjectFile(name string, content []byte) ([]Requirement, error) {
	if len(content) > MaxProjectFile {
		return nil, fmt.Errorf("%s: %w", name, core.ErrTooLarge)
	}
	if err := checkDepth(content); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	var file struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(content, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", name, err)
	}
	versions := map[string]Requirement{}
	for _, tool := range slices.Sorted(maps.Keys(file.Tools)) {
		requirement := Requirement{Sdk: tool}
		switch value := file.Tools[tool].(type) {
		case string:
			requirement.Version = value
		case map[string]any:
			requirement.Version, _ = value["version"].(string)
			requirement.Unlink, _ = value["unlink"].(bool)
		default:
			return nil, fmt.Errorf("%s: invalid tool config format of %s", name, tool)
		}
		versions[tool] = requirement
	}
	return requirementsOf(versions), nil
}

// ParseToolVersions reads the tools of a .tool-versions as vfox does: each line is
// a name and a version, `#` starts a comment, a line with several versions is left
// out, and the last line of a name stands.
func ParseToolVersions(content []byte) []Requirement {
	versions := map[string]Requirement{}
	for line := range strings.Lines(string(content)) {
		line, _, _ = strings.Cut(line, "#")
		if fields := strings.Fields(line); len(fields) == 2 {
			versions[fields[0]] = Requirement{Sdk: fields[0], Version: fields[1]}
		}
	}
	return requirementsOf(versions)
}

// requirementsOf are the requirements of the versions that a project file names, by
// the names that it writes, in the order of the plugins. vfox looks a plugin up
// whatever the case of the name, which a plugin is added under in lower case only
// (see core.IsValidPluginName): a tool that is written with capitals is that
// plugin. Of two names that differ in the case alone, vfox takes the one in lower
// case, else the first in order, and so does this.
func requirementsOf(versions map[string]Requirement) []Requirement {
	counting := map[string]string{} // the name that counts, by the plugin
	for _, name := range slices.Sorted(maps.Keys(versions)) {
		sdk := strings.ToLower(name)
		if _, ok := counting[sdk]; !ok || name == sdk {
			counting[sdk] = name
		}
	}
	var requirements []Requirement
	for _, sdk := range slices.Sorted(maps.Keys(counting)) {
		if requirement := versions[counting[sdk]]; strings.TrimSpace(requirement.Version) != "" {
			requirement.Sdk = sdk
			requirements = append(requirements, requirement)
		}
	}
	return requirements
}

// CurrentIn returns what is in effect of each plugin in directory, which a
// project there decides (`vfox current` in it). It changes nothing. A vfox that
// can be changed answers with `--json`, which also says which version stands in
// for one that is not installed; an older one is read from its lines.
func (c *Client) CurrentIn(directory string) ([]CurrentDetail, error) {
	if !c.answersJSON() {
		output, err := c.queryIn(directory, []string{"current"}, false)
		if err != nil {
			return nil, err
		}
		return DetailsOf(c.parseCurrent(output.Stdout)), nil
	}
	args := []string{"current", "--json"}
	output, err := c.queryIn(directory, args, false)
	if err != nil {
		return nil, err
	}
	details, ok := ParseCurrentJSON(output.Stdout)
	if !ok {
		return nil, &VfoxError{Message: "Unrecognised current versions", Arguments: args, Stdout: output.Stdout, Stderr: output.Stderr}
	}
	return details, nil
}

// answersJSON reports whether vfox is known to take the `--json` of its newer
// queries.
func (c *Client) answersJSON() bool {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.version != "" && IsSupportedVersion(c.version)
}
