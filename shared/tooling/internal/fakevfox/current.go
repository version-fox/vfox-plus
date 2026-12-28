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

package fakevfox

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// legacyVersionFiles are the version files besides .vfox.toml that the fake
// reads, with the plugin that each is for.
var legacyVersionFiles = map[string]string{".nvmrc": "nodejs", ".node-version": "nodejs"}

// currentFixtures are the captures of `current` and `list` of the machine that
// each inventory plays.
var currentFixtures = map[string][2]string{
	"":                {"current", "list"},
	"profiles":        {"current-profiles", "list-profiles"},
	"plugins":         {"current-plugins", "list-plugins"},
	"python":          {"current-python", "list-python"},
	"system":          {"current-system", "list-system"},
	officialInventory: {"current-official", "list-official"},
}

type sdkJSON struct {
	Sdk       string  `json:"sdk"`
	Required  *string `json:"required"`
	Scope     *string `json:"scope"`
	Installed bool    `json:"installed"`
	Active    *string `json:"active"`
}

// currentJSON prints what `vfox current --json` prints in the folder wd: the
// global versions of the capture of `current`, with those that were set and
// taken away since (see StateVariable), and those that the .vfox.toml and the
// version files of the folder ask for.
func currentJSON(wd, fixtures, inventory string, out io.Writer) int {
	names, ok := currentFixtures[inventory]
	if !ok {
		names = currentFixtures[""]
	}
	read := func(path string) string {
		content, err := os.ReadFile(path) //nolint:gosec // A file of the fixtures or of the project of a test.
		if err != nil {
			return ""
		}
		return string(content)
	}
	current, _, err := currentText(fixtures, names[0], os.Getenv(StateVariable))
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	installed := installedTree(string(DecodePercentB(read(filepath.Join(fixtures, names[1]+".stdout")))))
	asked := map[string]string{}
	if !isRoot(wd) {
		for file, plugin := range legacyVersionFiles {
			if version := strings.TrimSpace(read(filepath.Join(wd, file))); version != "" {
				asked[plugin] = version
			}
		}
		for name, version := range projectTools(read(filepath.Join(wd, ".vfox.toml"))) {
			asked[name] = version
		}
	}
	text := func(value string) *string { return &value }
	sdks := []sdkJSON{}
	for _, line := range strings.Split(strings.TrimRight(current, "\n"), "\n") {
		name, value, found := strings.Cut(line, " -> ")
		if !found {
			continue
		}
		value = strings.TrimSpace(value)
		sdk := sdkJSON{Sdk: name}
		if value != "" && !strings.HasPrefix(value, "N/A") {
			sdk.Required, sdk.Scope, sdk.Installed, sdk.Active = text(value), text("global"), true, text(value)
		}
		if version, ok := asked[name]; ok {
			sdk.Required, sdk.Scope = text(version), text("project")
			sdk.Installed = slices.Contains(installed[name], version)
			if sdk.Installed {
				sdk.Active = text(version)
			}
		}
		sdks = append(sdks, sdk)
	}
	encoded, err := json.MarshalIndent(map[string]any{"sdks": sdks}, "", "  ")
	if err != nil {
		fmt.Fprintln(out, err)
		return 1
	}
	fmt.Fprintln(out, string(encoded))
	return 0
}
