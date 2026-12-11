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
	"encoding/json"

	core "github.com/version-fox/vfox-plus/mygo/core"
)

// migratingTo is the file that `vfox migrate` keeps in the folder that it moves
// the versions out of until it is done.
const migratingTo = ".vfox-migrating-to"

// InstallRoot is the folder that the vfox that runs with environment (see
// VfoxEnvironment) on a machine of goos, whose files are files, installs the
// versions into, with storage its storage.sdkPath: that folder, or the cache of
// VFOX_HOME, or of its folder in the home. It is empty without a home folder.
func InstallRoot(files core.Files, goos string, environment map[string]string, storage string) string {
	if storage != "" {
		return storage
	}
	if shared := core.Variable(goos, environment, "VFOX_HOME"); shared != "" {
		return files.Join(shared, "cache")
	}
	home := core.HomeDirectory(goos, environment)
	if home == "" {
		return ""
	}
	own := files.Join(home, ".version-fox")
	if !files.IsDir(own) {
		own = files.Join(home, ".vfox")
	}
	return files.Join(own, "cache")
}

// PendingMigration is the folder that an interrupted `vfox migrate` was moving
// the versions of root to, empty where none is: vfox refuses to install and to
// link there until it is run again with that folder.
func PendingMigration(files core.Files, root string) string {
	content, err := files.ReadFile(files.Join(root, migratingTo), 4<<10)
	if err != nil {
		return ""
	}
	var marker struct {
		Dest string `json:"dest"`
	}
	if json.Unmarshal(content, &marker) != nil {
		return ""
	}
	return marker.Dest
}
