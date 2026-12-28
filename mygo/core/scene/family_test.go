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

package scene_test

import (
	"encoding/json"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
)

// The mapping of the pictures to the functions (docs/en/dev/design-system.md#the-pictures-of-the-functions): the installation has
// the conveyor, and the other functions that the application runs as tasks have the other pictures, or none where nothing true can
// be drawn of them. Every operation of vfox is in the table, so that a new one without a family fails here.
func TestEveryOperationOfVfoxHasAFamily(t *testing.T) {
	want := map[vfox.VfoxOperation]scene.Family{
		vfox.OperationInstall:          scene.FamilyInstall,
		vfox.OperationInstallUse:       scene.FamilyInstall,
		vfox.OperationUse:              scene.FamilyUse,
		vfox.OperationUnuse:            scene.FamilyUse,
		vfox.OperationAddPlugin:        scene.FamilyPlugins,
		vfox.OperationRemovePlugin:     scene.FamilyPlugins,
		vfox.OperationUpdatePlugin:     scene.FamilyPlugins,
		vfox.OperationUpdateAllPlugins: scene.FamilyPlugins,
		vfox.OperationMigrate:          scene.FamilyMigrate,
		vfox.OperationUninstall:        scene.FamilyUninstall,
		vfox.OperationLink:             scene.FamilyNone,
		vfox.OperationLinkDetect:       scene.FamilyNone,
		vfox.OperationAliasSet:         scene.FamilyNone,
		vfox.OperationAliasUnset:       scene.FamilyNone,
		vfox.OperationDoctorAdopt:      scene.FamilyNone,
	}
	for _, operation := range vfox.Operations {
		family, listed := scene.OperationFamilies[string(operation)]
		if !listed {
			t.Errorf("the operation %q has no family: list it in OperationFamilies, as FamilyNone where it has no picture", operation)
			continue
		}
		expected, decided := want[operation]
		if !decided {
			t.Errorf("the operation %q is new to this test: say which family it has", operation)
		}
		if family != expected || scene.FamilyOf(string(operation)) != expected {
			t.Errorf("%q is of the family %q (FamilyOf: %q), want %q", operation, family, scene.FamilyOf(string(operation)), expected)
		}
	}
	// Nothing is listed that vfox does not have.
	for name := range scene.OperationFamilies {
		if !slices.Contains(vfox.Operations[:], vfox.VfoxOperation(name)) {
			t.Errorf("OperationFamilies lists %q, which is no operation", name)
		}
	}
}

func TestAParcelWithoutAnOperationIsAnInstallation(t *testing.T) {
	for operation, want := range map[string]scene.Family{
		"": scene.FamilyInstall, "install": scene.FamilyInstall, "use": scene.FamilyUse,
		// What a newer computer sends and this version does not know has no picture.
		"teleport": scene.FamilyNone, "Use": scene.FamilyNone,
	} {
		if got := scene.FamilyOf(operation); got != want {
			t.Errorf("FamilyOf(%q) = %q, want %q", operation, got, want)
		}
		if got := (scene.Parcel{Operation: operation}).Family(); got != want {
			t.Errorf("the parcel of %q is of the family %q, want %q", operation, got, want)
		}
	}
}

func TestEveryFamilyIsListed(t *testing.T) {
	seen := map[scene.Family]bool{}
	for _, family := range scene.OperationFamilies {
		seen[family] = true
	}
	for _, family := range scene.Families {
		if !seen[family] {
			t.Errorf("no operation is of the family %q", family)
		}
		delete(seen, family)
	}
	delete(seen, scene.FamilyNone)
	if len(seen) > 0 {
		t.Errorf("families that Families lacks: %v", seen)
	}
}

func parcelOf(task int, operation, status string) scene.Parcel {
	return scene.Parcel{Task: task, Environment: "local", Sdk: "go", Version: "1.24", Operation: operation, Status: status}
}

func run(task int, operation string) *scene.Parcel {
	parcel := parcelOf(task, operation, scene.StatusRunning)
	return &parcel
}

func TestThePictureIsOfTheFamilyOfTheTaskThatRunsAnInstallationBeforeAnotherKind(t *testing.T) {
	installs := scene.Pipeline{Current: run(4, ""), Ended: []scene.Parcel{parcelOf(2, "", scene.StatusSucceeded)}}
	doing := scene.Pipeline{Current: run(5, "use"), Ended: []scene.Parcel{parcelOf(3, "migrate", scene.StatusSucceeded)}}
	// Both run: the installation, even though the other was started later.
	if got := scene.Choose(installs, doing); got.Family != scene.FamilyInstall || !reflect.DeepEqual(got.Pipeline, installs) {
		t.Errorf("both run: %q %+v", got.Family, got.Pipeline)
	}
	// Only the other kind runs: its family, with its parcels only.
	installs.Current = nil
	got := scene.Choose(installs, doing)
	if got.Family != scene.FamilyUse || got.Pipeline.Current == nil || got.Pipeline.Current.Task != 5 || len(got.Pipeline.Ended) != 0 {
		t.Errorf("only a use runs: %q %+v", got.Family, got.Pipeline)
	}
}

func TestOfSeveralTasksThatRunTheOneStartedLastIsPictured(t *testing.T) {
	older, newer := run(6, "migrate"), run(9, "addPlugin")
	for name, doing := range map[string]scene.Pipeline{
		"the newer is current": {Current: newer, Queue: []scene.Parcel{*older}},
		"the older is current": {Current: older, Queue: []scene.Parcel{*newer}},
		"no current":           {Queue: []scene.Parcel{*older, *newer}},
	} {
		got := scene.Choose(scene.Pipeline{}, doing)
		if got.Family != scene.FamilyPlugins || got.Pipeline.Current == nil || got.Pipeline.Current.Task != 9 || len(got.Pipeline.Queue) != 0 {
			t.Errorf("%s: %q %+v", name, got.Family, got.Pipeline)
		}
	}
}

func TestWhereNothingRunsAndNoParcelSaysItsEndThePictureIsOfTheTaskStartedLastThatEnded(t *testing.T) {
	installs := scene.Pipeline{Ended: []scene.Parcel{parcelOf(7, "", scene.StatusFailed), parcelOf(2, "", scene.StatusSucceeded)}}
	// The newest that ended first, as the pipelines list them: a task that was started earlier may end later (5 ended after 8).
	doing := scene.Pipeline{Ended: []scene.Parcel{
		parcelOf(5, "uninstall", scene.StatusSucceeded), parcelOf(8, "use", scene.StatusSucceeded),
		parcelOf(6, "unuse", scene.StatusFailed), parcelOf(3, "uninstall", scene.StatusSucceeded),
	}}
	// Each family is counted by the parcel that its picture shows, the first that ended of it, and the picture of the one
	// that was started last is chosen.
	cases := []struct {
		name     string
		installs scene.Pipeline
		doing    scene.Pipeline
		family   scene.Family
		shown    int
	}{
		{"an installation is the last", installs, scene.Pipeline{Ended: []scene.Parcel{parcelOf(5, "uninstall", scene.StatusSucceeded)}}, scene.FamilyInstall, 7},
		{"another kind is the last", installs, doing, scene.FamilyUse, 8},
		{"only another kind", scene.Pipeline{}, scene.Pipeline{Ended: doing.Ended[:1]}, scene.FamilyUninstall, 5},
		{"two of another kind", scene.Pipeline{}, scene.Pipeline{Ended: doing.Ended[2:]}, scene.FamilyUse, 6},
	}
	for _, c := range cases {
		got := scene.Choose(c.installs, c.doing)
		shown, ok := got.Pipeline.Shown()
		if got.Family != c.family || !ok || shown.Task != c.shown {
			t.Errorf("%s: %q shows %d (%v), want %q showing %d", c.name, got.Family, shown.Task, ok, c.family, c.shown)
		}
		for _, parcel := range got.Pipeline.Ended {
			if parcel.Family() != c.family {
				t.Errorf("%s: the picture of %q holds the parcel %+v of another family", c.name, c.family, parcel)
			}
		}
	}
}

// A task that was started first may end last, as the tasks of other environments run beside each other: where the parcels say when
// their tasks ended, the picture is of the one that ended last, so that the end of an installation that failed is not hidden by a
// use that was started after it and ended while it ran.
func TestWhereTheParcelsSayTheirEndThePictureIsOfTheTaskThatEndedLast(t *testing.T) {
	endedAt := func(parcel scene.Parcel, at int64) scene.Parcel {
		parcel.Ended = at
		return parcel
	}
	install := parcelOf(4, "", scene.StatusFailed)
	use := parcelOf(5, "use", scene.StatusSucceeded)
	migrate := parcelOf(6, "migrate", scene.StatusSucceeded)
	cases := []struct {
		name         string
		installs     scene.Pipeline
		doing        scene.Pipeline
		family       scene.Family
		shown        int
		ofTheNumbers scene.Family
	}{
		{
			name:     "the installation was started first and ended last",
			installs: scene.Pipeline{Ended: []scene.Parcel{endedAt(install, 9000)}},
			doing:    scene.Pipeline{Ended: []scene.Parcel{endedAt(use, 5000)}},
			family:   scene.FamilyInstall, shown: 4, ofTheNumbers: scene.FamilyUse,
		},
		{
			name:     "the use was started last and ended last",
			installs: scene.Pipeline{Ended: []scene.Parcel{endedAt(install, 5000)}},
			doing:    scene.Pipeline{Ended: []scene.Parcel{endedAt(use, 9000)}},
			family:   scene.FamilyUse, shown: 5, ofTheNumbers: scene.FamilyUse,
		},
		{
			name:     "of two kinds, the one that was started first ended last",
			installs: scene.Pipeline{},
			doing:    scene.Pipeline{Ended: []scene.Parcel{endedAt(use, 9000), endedAt(migrate, 4000)}},
			family:   scene.FamilyUse, shown: 5, ofTheNumbers: scene.FamilyMigrate,
		},
		{
			// The numbers decide where one of the two says nothing: a computer that is older does not say when its tasks ended.
			name:     "one says its end and the other does not",
			installs: scene.Pipeline{Ended: []scene.Parcel{endedAt(install, 9000)}},
			doing:    scene.Pipeline{Ended: []scene.Parcel{use}},
			family:   scene.FamilyUse, shown: 5, ofTheNumbers: scene.FamilyUse,
		},
		{
			name:     "both end in the same millisecond",
			installs: scene.Pipeline{Ended: []scene.Parcel{endedAt(install, 7000)}},
			doing:    scene.Pipeline{Ended: []scene.Parcel{endedAt(use, 7000)}},
			family:   scene.FamilyUse, shown: 5, ofTheNumbers: scene.FamilyUse,
		},
	}
	for _, c := range cases {
		got := scene.Choose(c.installs, c.doing)
		shown, ok := got.Pipeline.Shown()
		if got.Family != c.family || !ok || shown.Task != c.shown {
			t.Errorf("%s: %q shows %d (%v), want %q showing %d", c.name, got.Family, shown.Task, ok, c.family, c.shown)
		}
		// Told apart from the numbers, which the same parcels without their ends would be chosen by.
		bare := func(pipeline scene.Pipeline) scene.Pipeline {
			pipeline.Ended = slices.Clone(pipeline.Ended)
			for i := range pipeline.Ended {
				pipeline.Ended[i].Ended = 0
			}
			return pipeline
		}
		if got := scene.Choose(bare(c.installs), bare(c.doing)); got.Family != c.ofTheNumbers {
			t.Errorf("%s: by the task numbers the picture is of %q, want %q", c.name, got.Family, c.ofTheNumbers)
		}
	}
}

func TestWhatWaitsIsPicturedOnlyWhereNothingRunsOrEnded(t *testing.T) {
	waiting := scene.Pipeline{Queue: []scene.Parcel{parcelOf(3, "migrate", scene.StatusQueued)}}
	if got := scene.Choose(scene.Pipeline{}, waiting); got.Family != scene.FamilyMigrate || len(got.Pipeline.Queue) != 1 {
		t.Errorf("a migration that waits: %q %+v", got.Family, got.Pipeline)
	}
	installing := scene.Pipeline{Queue: []scene.Parcel{parcelOf(2, "", scene.StatusQueued)}}
	if got := scene.Choose(installing, waiting); got.Family != scene.FamilyInstall {
		t.Errorf("an installation and a migration wait: %q", got.Family)
	}
	// What ended is shown before what waits, as the conveyor does.
	waiting.Ended = []scene.Parcel{parcelOf(1, "use", scene.StatusSucceeded)}
	if got := scene.Choose(installing, waiting); got.Family != scene.FamilyUse {
		t.Errorf("a use ended and an installation waits: %q", got.Family)
	}
	if got := scene.Choose(scene.Pipeline{}, scene.Pipeline{}); got.Family != scene.FamilyNone || !got.Pipeline.IsEmpty() {
		t.Errorf("nothing to picture: %q %+v", got.Family, got.Pipeline)
	}
}

// What a newer computer sends and this version does not know is not pictured, and does not hide what is.
func TestAParcelOfAnOperationThatIsNotKnownIsNotPictured(t *testing.T) {
	strange := parcelOf(9, "teleport", scene.StatusRunning)
	doing := scene.Pipeline{Current: &strange, Queue: []scene.Parcel{parcelOf(8, "teleport", scene.StatusQueued)},
		Ended: []scene.Parcel{parcelOf(10, "teleport", scene.StatusSucceeded), parcelOf(4, "use", scene.StatusSucceeded)}}
	got := scene.Choose(scene.Pipeline{}, doing)
	if got.Family != scene.FamilyUse || got.Pipeline.Current != nil || len(got.Pipeline.Queue) != 0 || len(got.Pipeline.Ended) != 1 {
		t.Errorf("%q %+v", got.Family, got.Pipeline)
	}
	only := scene.Pipeline{Current: &strange, Ended: []scene.Parcel{parcelOf(10, "teleport", scene.StatusSucceeded)}}
	if got := scene.Choose(scene.Pipeline{}, only); got.Family != scene.FamilyNone {
		t.Errorf("only what is not known: %q", got.Family)
	}
}

// The picture of a family has the parcels of that family, as the conveyor gets them: the one that runs, those that wait, the
// oldest first, and those that ended, the newest first.
func TestThePipelineOfAFamilyHoldsItsParcelsOnly(t *testing.T) {
	doing := scene.Pipeline{
		Current: run(9, "removePlugin"),
		Queue: []scene.Parcel{
			parcelOf(5, "use", scene.StatusRunning), parcelOf(6, "addPlugin", scene.StatusQueued),
			parcelOf(7, "use", scene.StatusQueued), parcelOf(8, "updateAllPlugins", scene.StatusQueued),
		},
		Ended: []scene.Parcel{
			parcelOf(4, "unuse", scene.StatusFailed), parcelOf(3, "updatePlugin", scene.StatusSucceeded), parcelOf(2, "use", scene.StatusCancelled),
		},
	}
	tasks := func(parcels []scene.Parcel) []int {
		var numbers []int
		for _, parcel := range parcels {
			numbers = append(numbers, parcel.Task)
		}
		return numbers
	}
	plugins := doing.Of(scene.FamilyPlugins)
	if plugins.Current == nil || plugins.Current.Task != 9 || !slices.Equal(tasks(plugins.Queue), []int{6, 8}) || !slices.Equal(tasks(plugins.Ended), []int{3}) {
		t.Errorf("plugins: current %+v, queue %v, ended %v", plugins.Current, tasks(plugins.Queue), tasks(plugins.Ended))
	}
	// A task of the family that runs beside another that was started later is its current one, where the other is of
	// another family.
	use := doing.Of(scene.FamilyUse)
	if use.Current == nil || use.Current.Task != 5 || !slices.Equal(tasks(use.Queue), []int{7}) || !slices.Equal(tasks(use.Ended), []int{4, 2}) {
		t.Errorf("use: current %+v, queue %v, ended %v", use.Current, tasks(use.Queue), tasks(use.Ended))
	}
	if other := doing.Of(scene.FamilyMigrate); !other.IsEmpty() || other.Queue == nil || other.Ended == nil {
		t.Errorf("a family with no task: %+v", other)
	}
	// What was cut leaves the pipeline as it was.
	if doing.Current.Task != 9 || len(doing.Queue) != 4 || len(doing.Ended) != 3 {
		t.Errorf("the pipeline was changed: %+v", doing)
	}
}

func TestTheSceneOfAnOldComputerIsOfInstallationsOnly(t *testing.T) {
	old := `{"pipeline":{"current":{"task":4,"environment":"local","sdk":"java","version":"21","status":"running","stage":"download","progress":0.4},
		"queue":[{"task":5,"environment":"local","sdk":"go","version":"1.24","status":"queued"}],
		"ended":[{"task":3,"environment":"local","sdk":"go","version":"1.23","status":"succeeded"}]},"map":{"nodes":[],"links":[]}}`
	var decoded scene.Scene
	if err := json.Unmarshal([]byte(old), &decoded); err != nil {
		t.Fatal(err)
	}
	if !decoded.Doing.IsEmpty() || decoded.Pipeline.Current == nil || decoded.Pipeline.Current.Operation != "" || decoded.Pipeline.Current.Target != "" {
		t.Errorf("decoded %+v", decoded)
	}
	got := decoded.Picture()
	if got.Family != scene.FamilyInstall || got.Pipeline.Current == nil || got.Pipeline.Current.Task != 4 || len(got.Pipeline.Queue) != 1 || len(got.Pipeline.Ended) != 1 {
		t.Errorf("the picture of an old scene: %q %+v", got.Family, got.Pipeline)
	}
	for _, parcel := range append([]scene.Parcel{*decoded.Pipeline.Current}, append(decoded.Pipeline.Queue, decoded.Pipeline.Ended...)...) {
		if parcel.Family() != scene.FamilyInstall {
			t.Errorf("the parcel %+v of an old scene is not an installation", parcel)
		}
	}
}

// A client that is older than the families has the scene of a computer that has them: it ignores what it does not know and
// draws the installations as it always did.
func TestTheSceneOfANewComputerIsReadByAnOldClient(t *testing.T) {
	type oldParcel struct {
		Task        int      `json:"task"`
		Environment string   `json:"environment"`
		Sdk         string   `json:"sdk"`
		Version     string   `json:"version"`
		Status      string   `json:"status"`
		Stage       string   `json:"stage,omitempty"`
		Progress    *float64 `json:"progress,omitempty"`
		Line        string   `json:"line,omitempty"`
		Error       string   `json:"error,omitempty"`
	}
	type oldPipeline struct {
		Current *oldParcel  `json:"current,omitempty"`
		Queue   []oldParcel `json:"queue"`
		Ended   []oldParcel `json:"ended"`
	}
	type oldScene struct {
		Pipeline oldPipeline `json:"pipeline"`
		Map      scene.Map   `json:"map"`
	}
	fresh := scene.Scene{
		Pipeline: scene.Pipeline{Current: run(4, ""), Queue: []scene.Parcel{}, Ended: []scene.Parcel{}},
		Doing: scene.Pipeline{
			Current: run(5, "migrate"), Queue: []scene.Parcel{}, Ended: []scene.Parcel{parcelOf(3, "use", scene.StatusSucceeded)},
		},
		Map: scene.Map{Nodes: []scene.Node{}, Links: []scene.Link{}},
	}
	fresh.Doing.Current.Target = "/data/sdks"
	encoded, err := json.Marshal(fresh)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(encoded), `"doing":{"current":{"task":5,"environment":"local","sdk":"go","version":"1.24","operation":"migrate","target":"/data/sdks","status":"running"}`) {
		t.Errorf("the JSON of the scene: %s", encoded)
	}
	decoder := json.NewDecoder(strings.NewReader(string(encoded)))
	var old oldScene
	if err := decoder.Decode(&old); err != nil {
		t.Fatalf("an old client cannot read %s: %v", encoded, err)
	}
	if old.Pipeline.Current == nil || old.Pipeline.Current.Task != 4 || len(old.Pipeline.Queue) != 0 || len(old.Pipeline.Ended) != 0 {
		t.Errorf("an old client reads %+v", old.Pipeline)
	}
	// And a new client reads its own JSON back, with the families.
	var back scene.Scene
	if err := json.Unmarshal(encoded, &back); err != nil || !reflect.DeepEqual(back, fresh) {
		t.Errorf("the scene does not come back: %v\n%+v\n%+v", err, back, fresh)
	}
}

func TestTheSceneLeavesOutWhatNoTaskHas(t *testing.T) {
	encoded, err := json.Marshal(scene.Scene{Pipeline: scene.Pipeline{Queue: []scene.Parcel{}, Ended: []scene.Parcel{}}, Doing: scene.Pipeline{Queue: []scene.Parcel{}, Ended: []scene.Parcel{}}})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(encoded), "doing") {
		t.Errorf("a scene without other tasks has them: %s", encoded)
	}
	if !strings.Contains(string(encoded), `"pipeline":{"queue":[],"ended":[]}`) {
		t.Errorf("a scene leaves out its pipeline: %s", encoded)
	}
	parcel, err := json.Marshal(scene.Parcel{Task: 1, Status: scene.StatusQueued})
	if err != nil || strings.Contains(string(parcel), "operation") || strings.Contains(string(parcel), "target") {
		t.Errorf("an installation has an operation: %s %v", parcel, err)
	}
}
