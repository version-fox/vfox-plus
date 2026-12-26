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

package picture_test

import (
	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The tests that go through every picture (budgets, rest, memory, text, pointer) build the pipelines of the installations that
// conveyorSpec and history() make; a picture of another function is given the parcels of its own family, as the host gives them
// (docs/en/dev/design-system.md#the-pictures-of-the-functions), and these helpers make them from the same pipeline.

// operationOf is the operation that the parcels of the family of each picture carry in these tests: the conveyor's are those of an
// installation, which have none.
var operationOf = map[picture.Mode]string{
	picture.ModeConveyor: "",
	picture.ModeOrbit:    "use",
	picture.ModeLoom:     "addPlugin",
	picture.ModeLocks:    "migrate",
	picture.ModeRhythm:   "uninstall",
}

// migrationTarget is the folder that the parcels of a migration move the versions to.
const migrationTarget = "/data/sdks"

// familyOfMode is the family of the work that a picture shows.
func familyOfMode(mode picture.Mode) scene.Family {
	for family, shown := range picture.FamilyModes {
		if shown == mode {
			return family
		}
	}
	return scene.FamilyInstall
}

// inFamily is a pipeline of installations as the parcels of the family of mode: the same tasks, statuses, lines and errors, with
// the operation of the family, and none of the stages and progress that only an installation has; a parcel of a plugin names the
// plugin and no version, and one of a migration no SDK and no version but the folder, as vfox's tasks do. The conveyor's own
// pipeline is returned as it is.
func inFamily(mode picture.Mode, pipeline scene.Pipeline) scene.Pipeline {
	if mode == picture.ModeConveyor {
		return pipeline
	}
	convert := func(parcel scene.Parcel) scene.Parcel {
		parcel.Operation = operationOf[mode]
		parcel.Stage, parcel.Progress = "", nil
		switch mode {
		case picture.ModeLoom:
			parcel.Version = ""
		case picture.ModeLocks:
			parcel.Sdk, parcel.Version, parcel.Target = "", "", migrationTarget
		}
		return parcel
	}
	var converted scene.Pipeline
	if pipeline.Current != nil {
		current := convert(*pipeline.Current)
		converted.Current = &current
	}
	for _, parcel := range pipeline.Queue {
		converted.Queue = append(converted.Queue, convert(parcel))
	}
	for _, parcel := range pipeline.Ended {
		converted.Ended = append(converted.Ended, convert(parcel))
	}
	return converted
}

// modeSpec is the spec of the picture of mode for pipeline, a pipeline of installations that is made the parcels of that
// picture's family (inFamily), with the words and the titles that a host gives it.
func modeSpec(mode picture.Mode, pipeline scene.Pipeline) picture.ActivitySpec {
	if mode == picture.ModeConveyor {
		spec := conveyorSpec(pipeline)
		spec.Mode = mode
		return spec
	}
	spec := familySpec(familyOfMode(mode), inFamily(mode, pipeline))
	spec.Mode = mode
	return spec
}
