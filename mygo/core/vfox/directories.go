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

package vfox

import (
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// SdkDirectory is a directory of an installed version that its plugin reports
// for build tools, and the command that prints it.
type SdkDirectory string

// The directories.
const (
	IncludeDirectory SdkDirectory = "include-path"
	LibDirectory     SdkDirectory = "lib-path"
)

// notReported is what vfox says of a plugin that reports no such directory, and
// notThere of one that names a directory that is not there.
const (
	notReported = "the plugin does not report one"
	notThere    = "which is not an existing directory"
)

// ReportedDirectory is the directory of kind of the version of name, as its
// plugin reports it (`vfox include-path|lib-path <name>@<version>`), and "" for
// a plugin that reports none, or one that is not there. Only a plugin with the Paths hook reports any (see
// profile.PluginFiles).
func (c *Client) ReportedDirectory(kind SdkDirectory, name, version string) (string, error) {
	checkedName, err := checkName(name)
	if err != nil {
		return "", err
	}
	checkedVersion, err := checkVersion(version)
	if err != nil {
		return "", err
	}
	if err := c.supported(); err != nil {
		return "", err
	}
	args := []string{string(kind), checkedName + "@" + checkedVersion}
	output, err := c.query(args, true)
	if err != nil {
		return "", err
	}
	if output.ExitCode != 0 {
		if message := core.StripANSI(output.Stderr); strings.Contains(message, notReported) || strings.Contains(message, notThere) {
			return "", nil
		}
		return "", c.failure(args, output)
	}
	return strings.TrimSpace(core.StripANSI(output.Stdout)), nil
}
