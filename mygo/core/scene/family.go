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

package scene

// The families of work that the overview pictures: the operations of vfox that the application runs as tasks, grouped by what
// they do for the person. A picture is chosen by the family of the task that it shows (ui/picture), and not by the person.

// Family is a kind of work that has a picture of its own.
type Family string

// The families. FamilyNone is the work that no picture shows.
const (
	FamilyNone Family = ""
	// FamilyInstall is the installation of a version, whose stages vfox says as it works.
	FamilyInstall Family = "install"
	// FamilyUse is the switch of the version in use: a version made the global one, or given up.
	FamilyUse Family = "use"
	// FamilyPlugins is the work on the plugins: adding, removing and updating them.
	FamilyPlugins Family = "plugins"
	// FamilyMigrate is the move of the directory that the versions are installed in.
	FamilyMigrate Family = "migrate"
	// FamilyUninstall is the removal of an installed version.
	FamilyUninstall Family = "uninstall"
)

// Families are the families that have a picture, in the order that the choice of the picture looks at them.
var Families = [...]Family{FamilyInstall, FamilyUse, FamilyPlugins, FamilyMigrate, FamilyUninstall}

// OperationFamilies is the family of each operation of vfox that the application runs as a task, by the name that the task gives
// the operation (Parcel.Operation: the operations of mygo/core/vfox, which the remote API names alike). It is the one table
// that says which function has which picture of the overview: to give another function a picture, or a function another one,
// change its entry here and the entry of its family in ui/picture (and in mygo/web/src/family.ts, which a test keeps equal).
// An operation with no picture is listed all the same, as FamilyNone, so that a new operation that is in no list fails a test.
var OperationFamilies = map[string]Family{
	"install":          FamilyInstall,
	"installUse":       FamilyInstall,
	"use":              FamilyUse,
	"unuse":            FamilyUse,
	"addPlugin":        FamilyPlugins,
	"removePlugin":     FamilyPlugins,
	"updatePlugin":     FamilyPlugins,
	"updateAllPlugins": FamilyPlugins,
	"migrate":          FamilyMigrate,
	"uninstall":        FamilyUninstall,
	"link":             FamilyNone,
	"linkDetect":       FamilyNone,
	"aliasSet":         FamilyNone,
	"aliasUnset":       FamilyNone,
	"doctorAdopt":      FamilyNone,
}

// FamilyOf is the family of an operation: FamilyInstall for the empty name of a parcel of the conveyor, and FamilyNone for an
// operation that has no picture or that this version does not know, as of a newer computer.
func FamilyOf(operation string) Family {
	if operation == "" {
		return FamilyInstall
	}
	return OperationFamilies[operation]
}

// Picture is what the picture of the overview shows: the family of the work that it pictures, and the parcels of that family, as
// the conveyor gets them. Family is FamilyNone where there is nothing to picture.
type Picture struct {
	Family   Family
	Pipeline Pipeline
}

// Choose is the picture of the overview for the installations and the other tasks of the computer, which no person chooses: the
// family of the task that runs, an installation before another kind and, of several that run, the one that was started last;
// else the family of the task that ended last, each family counted by the parcel that it shows (see endedAfter); else the family
// of the first that waits. The parcels of the picture are those of that family only.
func Choose(installs, doing Pipeline) Picture {
	if installs.Current != nil {
		return Picture{Family: FamilyInstall, Pipeline: installs}
	}
	if parcel, ok := doing.newestRunning(); ok {
		return pictureOf(FamilyOf(parcel.Operation), installs, doing)
	}
	// The parcel that each family shows is the first that ended of it, as the conveyor shows it.
	best, found := Parcel{}, false
	if len(installs.Ended) > 0 {
		best, found = installs.Ended[0], true
	}
	seen := map[Family]bool{}
	for _, parcel := range doing.Ended {
		family := FamilyOf(parcel.Operation)
		if family == FamilyNone || family == FamilyInstall || seen[family] {
			continue
		}
		seen[family] = true
		if !found || endedAfter(parcel, best) {
			best, found = parcel, true
		}
	}
	if found {
		return pictureOf(FamilyOf(best.Operation), installs, doing)
	}
	if len(installs.Queue) > 0 {
		return Picture{Family: FamilyInstall, Pipeline: installs}
	}
	for _, parcel := range doing.Queue {
		if family := FamilyOf(parcel.Operation); family != FamilyNone && family != FamilyInstall {
			return pictureOf(family, installs, doing)
		}
	}
	return Picture{}
}

// endedAfter says whether the task of the parcel ended after that of the other: by the time that each says it ended at, and by the
// task numbers, which grow as tasks are started, where one of them says none or both say the same. A task that was started first
// may end last, as the tasks of other environments run beside each other, and then its end is what the picture is to show: that
// of an installation that failed, whatever else ended while it ran.
func endedAfter(parcel, other Parcel) bool {
	if parcel.Ended > 0 && other.Ended > 0 && parcel.Ended != other.Ended {
		return parcel.Ended > other.Ended
	}
	return parcel.Task > other.Task
}

// pictureOf is the picture of a family of the installations and the other tasks.
func pictureOf(family Family, installs, doing Pipeline) Picture {
	if family == FamilyInstall {
		return Picture{Family: family, Pipeline: installs}
	}
	return Picture{Family: family, Pipeline: doing.Of(family)}
}

// Picture is what the picture of the overview shows of the scene (Choose).
func (s Scene) Picture() Picture { return Choose(s.Pipeline, s.Doing) }

// newestRunning is the parcel that runs and was started last, of a family that has a picture of its own.
func (p Pipeline) newestRunning() (Parcel, bool) {
	var best Parcel
	found := false
	consider := func(parcel Parcel) {
		family := FamilyOf(parcel.Operation)
		if parcel.Status != StatusRunning || family == FamilyNone || family == FamilyInstall {
			return
		}
		if !found || parcel.Task > best.Task {
			best, found = parcel, true
		}
	}
	if p.Current != nil {
		consider(*p.Current)
	}
	for _, parcel := range p.Queue {
		consider(parcel)
	}
	return best, found
}

// Of is the pipeline of the parcels of one family, as the conveyor gets them: the one that runs and was started last as the
// current one, the others that run or wait after it, the oldest first, and those that ended, the newest first. The parcels of
// the others are left out.
func (p Pipeline) Of(family Family) Pipeline {
	of := Pipeline{Queue: []Parcel{}, Ended: []Parcel{}}
	var active []Parcel
	if p.Current != nil && FamilyOf(p.Current.Operation) == family {
		active = append(active, *p.Current)
	}
	for _, parcel := range p.Queue {
		if FamilyOf(parcel.Operation) == family {
			active = append(active, parcel)
		}
	}
	// What runs and was started last is current, as the conveyor of the installations has it.
	at := -1
	for i, parcel := range active {
		if parcel.Status == StatusRunning && (at < 0 || parcel.Task > active[at].Task) {
			at = i
		}
	}
	for i, parcel := range active {
		if i == at {
			current := parcel
			of.Current = &current
			continue
		}
		of.Queue = append(of.Queue, parcel)
	}
	for _, parcel := range p.Ended {
		if FamilyOf(parcel.Operation) == family {
			of.Ended = append(of.Ended, parcel)
		}
	}
	return of
}
