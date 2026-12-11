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

// ProjectFile is the file of a project that names the versions that it uses.
const ProjectFile = ".vfox.toml"

// MaxProjectFile is the largest project file that is read. How deep it may nest
// is MaxProjectDepth.
const MaxProjectFile = 256 << 10

// Requirement is a version of an SDK that a project asks for.
type Requirement struct {
	// Sdk is the name of the plugin.
	Sdk string
	// Version is the version as the file writes it.
	Version string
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

// ParseProjectFile reads the tools of a .vfox.toml, by name, as vfox does: each
// is a version, or a table whose version it is.
//
//	[tools]
//	nodejs = "24.11.1"
//	java = { version = "21.0.8-tem" }
//
// A project file may come from anyone, and the parser takes time that grows with
// the square of how deep a file nests: a file that is larger than MaxProjectFile,
// or nests deeper than MaxProjectDepth, is refused before it is parsed.
func ParseProjectFile(content []byte) ([]Requirement, error) {
	if len(content) > MaxProjectFile {
		return nil, fmt.Errorf("%s: %w", ProjectFile, core.ErrTooLarge)
	}
	if err := checkDepth(content); err != nil {
		return nil, fmt.Errorf("%s: %w", ProjectFile, err)
	}
	var file struct {
		Tools map[string]any `toml:"tools"`
	}
	if err := toml.Unmarshal(content, &file); err != nil {
		return nil, fmt.Errorf("%s: %w", ProjectFile, err)
	}
	var requirements []Requirement
	for _, name := range slices.Sorted(maps.Keys(file.Tools)) {
		version := ""
		switch value := file.Tools[name].(type) {
		case string:
			version = value
		case map[string]any:
			version, _ = value["version"].(string)
		default:
			return nil, fmt.Errorf("%s: invalid tool config format of %s", ProjectFile, name)
		}
		if strings.TrimSpace(version) != "" {
			requirements = append(requirements, Requirement{Sdk: name, Version: version})
		}
	}
	return requirements, nil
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
