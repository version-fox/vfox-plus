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
	"fmt"
	"image"
	"slices"
	"testing"
	"time"

	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The pictures of the functions (docs/en/dev/design-system.md#the-pictures-of-the-functions): the picture of the overview is chosen by
// the family of the task that it shows, and no person chooses it.

// doingOf is a task of another family that runs.
func doingOf(operation string, status string) scene.Pipeline {
	parcel := scene.Parcel{Task: 12, Environment: "local", Sdk: "golang", Version: "1.24.1", Operation: operation, Status: status, Line: "go1.24.1"}
	if status == scene.StatusRunning {
		return scene.Pipeline{Current: &parcel}
	}
	return scene.Pipeline{Ended: []scene.Parcel{parcel}}
}

// familySpec is the spec that a host gives the picture of a family: the title of a task as the list of the tasks says it, and how it
// stands in the words of the tasks.
func familySpec(family scene.Family, pipeline scene.Pipeline) picture.ActivitySpec {
	spec := conveyorSpec(pipeline)
	spec.Family = family
	spec.Title = func(p scene.Parcel) string { return fmt.Sprintf("%s %s@%s", p.Operation, p.Sdk, p.Version) }
	spec.Status = picture.StatusWords{Queued: "Queued", Running: "Running", Done: "Done", Failed: "Failed", Cancelled: "Cancelled"}
	return spec
}

// pipelineOfFamily is a pipeline that a family may show, with work that runs.
func pipelineOfFamily(family scene.Family) scene.Pipeline {
	switch family {
	case scene.FamilyUse:
		return doingOf("use", scene.StatusRunning)
	case scene.FamilyPlugins:
		return doingOf("updatePlugin", scene.StatusRunning)
	case scene.FamilyMigrate:
		return doingOf("migrate", scene.StatusRunning)
	case scene.FamilyUninstall:
		return doingOf("uninstall", scene.StatusRunning)
	}
	return history()
}

// Every family has a picture of its own, and every picture is of a family: the table is one to one, which the web interface
// has too (families_web_test.go).
func TestEveryFamilyHasItsOwnPictureAndEveryPictureItsFamily(t *testing.T) {
	seen := map[picture.Mode]scene.Family{}
	for _, family := range scene.Families {
		mode, ok := picture.ModeOf(family)
		if !ok {
			t.Errorf("the family %q has no picture", family)
			continue
		}
		if other, taken := seen[mode]; taken {
			t.Errorf("the families %q and %q have the one picture %q", other, family, mode)
		}
		seen[mode] = family
		if !slices.Contains(picture.Modes[:], mode) {
			t.Errorf("the picture %q of the family %q is none that exists", mode, family)
		}
	}
	for _, mode := range picture.Modes {
		if _, ok := seen[mode]; !ok {
			t.Errorf("the picture %q is the picture of no family", mode)
		}
	}
	if len(picture.FamilyModes) != len(scene.Families) {
		t.Errorf("the table has %d pictures for %d families", len(picture.FamilyModes), len(scene.Families))
	}
	if mode, ok := picture.ModeOf(scene.FamilyNone); ok {
		t.Errorf("the work that no picture shows has the picture %q", mode)
	}
	if mode, _ := picture.ModeOf(scene.FamilyInstall); mode != picture.ModeConveyor {
		t.Errorf("the installation has the picture %q, which is the conveyor", mode)
	}
	// The pictures are in the order of the families that they show.
	for i, family := range scene.Families {
		if mode, _ := picture.ModeOf(family); picture.Modes[i] != mode {
			t.Errorf("the picture %d is %q, which is not that of %q (%q)", i, picture.Modes[i], family, mode)
		}
	}
}

// A spec that says its family is drawn as the spec that says the picture of that family, so that the hosts have only to say the
// family (the tests and the harness say the picture), and the pictures differ.
func TestASpecOfAFamilyIsDrawnAsThePictureOfThatFamily(t *testing.T) {
	for _, family := range scene.Families {
		mode, _ := picture.ModeOf(family)
		pipeline := pipelineOfFamily(family)
		byFamily, byMode := familySpec(family, pipeline), familySpec(family, pipeline)
		byMode.Family, byMode.Mode = "", mode
		a := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, byFamily) })
		b := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, byMode) })
		a.advance(2 * time.Second)
		b.advance(2 * time.Second)
		if n := differs(a.picture("family-"+string(family)), b.picture("mode-"+string(mode))); n != 0 {
			t.Errorf("the family %q is drawn in %d pixels otherwise than the picture %q", family, n, mode)
		}
	}
	// Each family is another picture, and not the same one with other words.
	conveyor := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, familySpec(scene.FamilyInstall, history())) })
	conveyor.advance(2 * time.Second)
	base := conveyor.picture("family-base")
	for _, family := range scene.Families[1:] {
		other := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, familySpec(family, pipelineOfFamily(family))) })
		other.advance(2 * time.Second)
		if differs(base, other.picture("family-other-"+string(family))) == 0 {
			t.Errorf("the family %q has the picture of the installations", family)
		}
	}
}

// Where a spec says no family, or one that has no picture, the conveyor is drawn, as the installations were before the pictures of
// the functions: an old computer says no more, and a new one may say a family that this version does not know. A picture that is
// named wins over the family, which is what the tests and the harness do.
func TestAFamilyThatHasNoPictureIsDrawnAsTheConveyor(t *testing.T) {
	plain := conveyorSpec(history())
	conveyor := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, plain) })
	conveyor.advance(2 * time.Second)
	want := conveyor.picture("none-conveyor")
	for _, family := range []scene.Family{scene.FamilyNone, "teleport", scene.FamilyInstall} {
		spec := conveyorSpec(history())
		spec.Family = family
		d := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, spec) })
		d.advance(2 * time.Second)
		if n := differs(want, d.picture("none-"+string(family))); n != 0 {
			t.Errorf("the family %q is drawn in %d pixels otherwise than the conveyor", family, n)
		}
	}
	named := conveyorSpec(pipelineOfFamily(scene.FamilyUse))
	named.Family, named.Mode = scene.FamilyInstall, picture.ModeOrbit
	byName := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, named) })
	byName.advance(2 * time.Second)
	orbit := conveyorSpec(pipelineOfFamily(scene.FamilyUse))
	orbit.Family = scene.FamilyUse
	byFamily := draw(t, 900, 300, false, false, func(k kit.Ctx) { picture.Activity(k, orbit) })
	byFamily.advance(2 * time.Second)
	if n := differs(byName.picture("named-orbit"), byFamily.picture("family-orbit")); n != 0 {
		t.Errorf("the picture that is named is not the one of its family: %d pixels differ", n)
	}
}

// The work of another family is another picture, which rises into the place of the one that went, and comes to rest there; the work
// of the same family stays in its picture.
func TestThePictureOfAnotherFamilyRisesIntoThePlaceOfTheOneThatWent(t *testing.T) {
	pictured := mui.NewSignalFunc(scene.Picture{Family: scene.FamilyInstall, Pipeline: history()}, nil)
	// The window is taller than the picture, whose height is 300 dp: what lies under it is the page.
	d := draw(t, 900, 340, false, false, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec {
			shown := pictured.Get()
			return familySpec(shown.Family, shown.Pipeline)
		})
	})
	// Where the picture is, and where the page is: the first rows of the picture show it where it is in place, and the page where
	// it is not yet, as it rises.
	at := func(img image.Image, y float32) [3]uint32 {
		scale := float32(img.Bounds().Dx()) / 900
		r, g, b, _ := img.At(int(450*scale), int(y*scale)).RGBA()
		return [3]uint32{r, g, b}
	}
	top := func(img image.Image) [3]uint32 { return at(img, 4) }
	d.advance(3 * time.Second)
	page := at(d.picture("rise-conveyor"), 336)
	// A task of another family has ended (what runs keeps its picture awake, and moving): the picture of its family comes in.
	used := scene.Picture{Family: scene.FamilyUse, Pipeline: doingOf("use", scene.StatusSucceeded)}
	pictured.Set(used)
	d.tester.Frame()
	d.tester.Advance(40 * time.Millisecond)
	rising := d.picture("rise-rising")
	d.advance(4 * time.Second)
	rest := d.picture("rise-rest")
	inPlace := top(rest)
	if inPlace == page {
		t.Fatalf("the top of the picture, %v, is the colour of the page: the test sees no difference between a picture in its place and one that is not", inPlace)
	}
	if top(rising) == inPlace {
		t.Error("the picture of the other family is in its place from the first frame: it does not rise")
	}
	if differs(rising, rest) == 0 {
		t.Error("the picture of the other family does not come")
	}
	d.advance(time.Second)
	if n := differs(rest, d.picture("rise-still")); n != 0 {
		t.Errorf("%d pixels change after it came to rest", n)
	}
	// It rests where the picture that is shown from the start does, and no lower.
	fresh := draw(t, 900, 340, false, false, func(k kit.Ctx) {
		picture.Activity(k, familySpec(used.Family, used.Pipeline))
	})
	fresh.advance(5 * time.Second)
	if n := differs(rest, fresh.picture("rise-fresh")); n != 0 {
		t.Errorf("the picture that rose into its place is %d pixels from the one that was there from the start", n)
	}
	// The work of the same family stays in its picture: the task ends there, and the picture does not come in again.
	pictured.Set(scene.Picture{Family: scene.FamilyUse, Pipeline: doingOf("unuse", scene.StatusFailed)})
	d.tester.Frame()
	d.tester.Advance(40 * time.Millisecond)
	same := d.picture("rise-same")
	if top(same) != inPlace {
		t.Error("the picture of the same family comes in again: it is not in its place as the work of its family changes")
	}
	if differs(rest, same) == 0 {
		t.Error("the picture does not follow the work of its own family")
	}
}

// With less motion nothing rises, and nothing moves: the picture of the other family is in its place at once.
func TestThePictureOfAnotherFamilyComesAtOnceWithLessMotion(t *testing.T) {
	pictured := mui.NewSignalFunc(scene.Picture{Family: scene.FamilyInstall, Pipeline: history()}, nil)
	d := draw(t, 900, 300, false, true, func(k kit.Ctx) {
		picture.Activity(k, func() picture.ActivitySpec {
			shown := pictured.Get()
			return familySpec(shown.Family, shown.Pipeline)
		})
	})
	d.advance(500 * time.Millisecond)
	before := d.picture("reduced-before")
	pictured.Set(scene.Picture{Family: scene.FamilyMigrate, Pipeline: pipelineOfFamily(scene.FamilyMigrate)})
	d.tester.Frame()
	// A spring would be a good part of the way still, a tenth of a second on: it is in its place.
	d.advance(100 * time.Millisecond)
	now := d.picture("reduced-now")
	if differs(before, now) == 0 {
		t.Error("the picture of the other family does not come")
	}
	d.advance(time.Second)
	if n := differs(now, d.picture("reduced-later")); n != 0 {
		t.Errorf("the picture of the other family is not in its place at once, or moves with less motion: %d pixels change after it came", n)
	}
}

// The words that the pictures say of a task are those of the tasks.
func TestWhatThePictureSaysOfItsTask(t *testing.T) {
	// The message and its arguments, which stand for the words that an application says.
	text := func(key string, args ...any) string {
		if len(args) == 0 {
			return key
		}
		return fmt.Sprintf("%s%v", key, args)
	}
	title := func(p scene.Parcel) string { return "Use " + p.Sdk }
	running := scene.Parcel{Task: 1, Sdk: "go", Version: "1.24", Operation: "use", Status: scene.StatusRunning}
	ended := func(status string) scene.Parcel { p := running; p.Status = status; return p }
	queued := ended(scene.StatusQueued)
	for _, test := range []struct {
		name    string
		picture scene.Picture
		title   func(scene.Parcel) string
		want    string
	}{
		{"an installation says what the conveyor says", scene.Picture{Family: scene.FamilyInstall, Pipeline: scene.Pipeline{Current: &running}}, title,
			text("conveyorInstalling", "name", "go", "version", "1.24")},
		{"the task that runs is its title", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Current: &running}}, title, "Use go"},
		{"a task that is done says so", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Ended: []scene.Parcel{ended(scene.StatusSucceeded)}}}, title,
			text("taskSucceeded", "title", "Use go")},
		{"a task that failed says so", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Ended: []scene.Parcel{ended(scene.StatusFailed)}}}, title,
			text("taskFailed", "title", "Use go")},
		{"a task that was cancelled says how it stands", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Ended: []scene.Parcel{ended(scene.StatusCancelled)}}}, title,
			"Use go · taskStatusCancelled"},
		{"a task that waits is said where none other is shown", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Queue: []scene.Parcel{queued}}}, title,
			"Use go · taskStatusQueued"},
		{"nothing is shown, and how many wait is said", scene.Picture{Family: scene.FamilyInstall, Pipeline: scene.Pipeline{Queue: []scene.Parcel{queued, queued}}}, title,
			text("conveyorQueued", "count", 2)},
		{"a picture with no title says what the conveyor says", scene.Picture{Family: scene.FamilyUse, Pipeline: scene.Pipeline{Current: &running}}, nil,
			text("conveyorInstalling", "name", "go", "version", "1.24")},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := picture.Says(text, test.picture, test.title); got != test.want {
				t.Errorf("says %q, want %q", got, test.want)
			}
		})
	}
	words := picture.StatusWordsOf(text)
	want := picture.StatusWords{Queued: "taskStatusQueued", Running: "taskStatusRunning", Done: "taskStatusSucceeded", Failed: "taskStatusFailed", Cancelled: "taskStatusCancelled"}
	if words != want {
		t.Errorf("the words of the tasks are %+v, want %+v", words, want)
	}
	for status, said := range map[string]string{
		scene.StatusQueued: "taskStatusQueued", scene.StatusRunning: "taskStatusRunning", scene.StatusSucceeded: "taskStatusSucceeded",
		scene.StatusFailed: "taskStatusFailed", scene.StatusCancelled: "taskStatusCancelled", "paused": "paused",
	} {
		if got := words.Of(status); got != said {
			t.Errorf("%q is said %q, want %q", status, got, said)
		}
	}
}
