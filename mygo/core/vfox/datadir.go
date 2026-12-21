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
	"os"
	"path/filepath"
	"strings"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// DataDirectories are the folders of the machine of the application whose
// contents the commands of vfox change, as vfox 1.1 finds them when it runs with
// environment (see VfoxEnvironment) on a machine of goos, with storage, the
// storage.sdkPath of its configuration (see Client.StoragePath):
//
//   - its folder in the home folder (see core.HomeDirectory): ~/.version-fox where
//     there is one, ~/.vfox otherwise. It holds the .vfox.toml and the links of the
//     global scope, the configuration of the user and the temporary folders;
//   - VFOX_HOME, where it is set: the plugins and the installations, and a
//     configuration, which the users of the folder share. Without it they are in
//     the folder in the home;
//   - storage.sdkPath, where it is set: the installations.
//
// They come in that order, each once, and without a path that is not whole, which
// vfox would take from the folder that it runs in. The tasks lock them in another
// order, that of what they are (see core.LockDataDirectories). There are none
// without a home folder, where vfox does not run.
func DataDirectories(goos string, environment map[string]string, storage string) []string {
	home := core.HomeDirectory(goos, environment)
	if home == "" {
		return nil
	}
	own := filepath.Join(home, ".version-fox")
	if info, err := os.Stat(own); err != nil || !info.IsDir() {
		own = filepath.Join(home, ".vfox")
	}
	var directories []string
	for _, directory := range []string{own, core.Variable(goos, environment, "VFOX_HOME"), storage} {
		if !filepath.IsAbs(directory) {
			continue
		}
		directory = filepath.Clean(directory)
		duplicate := false
		for _, earlier := range directories {
			duplicate = duplicate || earlier == directory || goos == "windows" && strings.EqualFold(earlier, directory)
		}
		if !duplicate {
			directories = append(directories, directory)
		}
	}
	return directories
}

// StoragePath is the storage.sdkPath of the configuration of vfox, the folder of
// the installations, empty where none is set: `vfox config storage.sdkPath`
// prints the value on a line of its own, the last that it prints.
func (c *Client) StoragePath() (string, error) {
	output, err := c.query([]string{"config", "storage.sdkPath"}, false)
	if err != nil {
		return "", err
	}
	// The value is the last line that has text, and only a folder: a notice that vfox prints after it is not one.
	lines := strings.Split(strings.TrimRight(output.Stdout, "\r\n \t"), "\n")
	value := strings.TrimSpace(lines[len(lines)-1])
	if !IsAbsoluteDirectory(c.LaunchConfig().OS, value) {
		return "", nil
	}
	return value, nil
}
