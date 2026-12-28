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

package picture

// The pictures of the functions: the picture of the overview is not chosen by the person, but by the family of the task that it
// shows (core/scene.Family, which the hosts choose with scene.Choose). The installation has the conveyor, the one with the most
// detail, and the other four pictures are those of other functions of vfox that the application runs as tasks.

import "github.com/version-fox/vfox-plus/mygo/core/scene"

// FamilyModes is the one table that says which picture each family of work has. The person may pick other functions for the
// pictures: change an entry here, and the same in mygo/web/src/family.ts, which a test keeps equal; to move an operation to
// another family change its entry in scene.OperationFamilies. Every family of scene.Families has an entry, and every picture
// belongs to one family.
var FamilyModes = map[scene.Family]Mode{
	// The installation of a version, whose stages vfox says as it works.
	scene.FamilyInstall: ModeConveyor,
	// The version in use is switched.
	scene.FamilyUse: ModeOrbit,
	// The plugins are added, removed and updated.
	scene.FamilyPlugins: ModeLoom,
	// The directory of the SDKs is moved.
	scene.FamilyMigrate: ModeLocks,
	// A version is removed.
	scene.FamilyUninstall: ModeRhythm,
}

// ModeOf is the picture of the work of family, and false where the family has none.
func ModeOf(family scene.Family) (Mode, bool) {
	mode, ok := FamilyModes[family]
	return mode, ok
}

// mode is the picture that the spec asks for: the one that it names, or else that of its family, or else the conveyor.
func (s ActivitySpec) mode() Mode {
	if s.Mode != "" {
		return ParseMode(string(s.Mode))
	}
	if mode, ok := ModeOf(s.Family); ok {
		return mode
	}
	return ModeConveyor
}

// pictureRise is how far in dp below its place a picture sets off that takes the place of another one, as the views of the
// overview do (ui.viewRise).
const pictureRise = 24
