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

package screens

// The pictures of the overview, which the desktop draws too
// (docs/en/dev/ui-spec.md#overview): that of the work that the computer runs as
// tasks, which the family of the task that it shows chooses and no person does
// (picture.FamilyModes), with the stages of an installation in words, and the map
// of what is in use. The conveyor and the map turn sideways only as a finger drags
// them, so that a swipe up or down scrolls the page. A computer with an older vfox+
// has no pictures, and the overview then lists what is in use; one that says only
// the installations has the conveyor, as before.

import (
	"encoding/json"
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The values of the choice between the map and the lists of what is in use.
const (
	viewMap  = "map"
	viewList = "list"
)

// activityHeader is the title of the work that the computer runs, with the button
// that shows all tasks. It comes in as one part of its page (kit.Arrivals).
func (r *Root) activityHeader(k kit.Ctx, in *kit.Arrivals) {
	in.Rise(k, kit.GroupHeader(k, msg("overviewActivity"), func() {
		r.allTasksButton(k)
	}).Style(s.Align(s.Center)))
}

// stageWords are the words of the stages of an installation.
func stageWords() picture.StageWords {
	return picture.StageWords{
		Names: [5]string{
			tr("conveyorResolve"), tr("conveyorDownload"), tr("conveyorVerify"),
			tr("conveyorUnpack"), tr("conveyorInstalled"),
		},
		Percent: func(percent int) string { return tr("conveyorPercent", "percent", percent) },
		Done:    tr("conveyorStepDone"), Current: tr("conveyorStepCurrent"), Waiting: tr("conveyorStepWaiting"),
		Failed: tr("conveyorFailed"), Cancelled: tr("taskStatusCancelled"),
	}
}

// activity is the picture of the work of every environment, which the family of the
// task that it shows chooses (picture.FamilyModes) and which opens the list of tasks,
// and, under the conveyor, the stages of the installation that it shows. It follows
// pictured. The picture has a pose of its own, as it is touched: it is held by a
// column that comes in on its turn as a part of its page (kit.Arrivals.Block).
func (r *Root) activity(k kit.Ctx, in *kit.Arrivals, pictured func() scene.Picture) {
	in.Block(k, func() {
		picture.Activity(k, func() picture.ActivitySpec {
			p := pictured()
			return picture.ActivitySpec{
				ID: "activity", Family: p.Family, Pipeline: p.Pipeline, Description: picture.Says(tr, p, parcelTitle),
				Words: stageWords(), Title: parcelTitle, Status: picture.StatusWordsOf(tr), Shelf: tr("conveyorShelf"),
				Queued:   func(count int) string { return tr("conveyorQueued", "count", count) },
				OnClick:  r.openTasks,
				Sideways: true,
				// A finger covers the picture that it touches: the motion is there to see for a second longer once the finger lifted.
				Tail: kit.PhoneTail,
			}
		})
	})
	// The stages are those of an installation, and no other task has any.
	installation := func() (scene.Parcel, bool) {
		p := pictured()
		if p.Family != scene.FamilyInstall {
			return scene.Parcel{}, false
		}
		return p.Pipeline.Shown()
	}
	ui.Show(func() bool {
		_, shown := installation()
		return shown
	}, func() {
		parcel := func() scene.Parcel {
			parcel, _ := installation()
			return parcel
		}
		picture.Stages(k, parcel, stageWords).Style(s.Margin(12, 4, 0, 4))
	})
}

// parcelTitle names what the task of a parcel does as the list of the tasks names
// it: "Install nodejs@24.11.0", "Use globally go@1.24", "Move installed versions to
// /data/sdks". A use is "globally" only where the computer says that it acts for the
// user (Parcel.Scope): one in a project, and one of a computer that says no scope, as
// the computers of before the scopes do, are named as the desktop names every use,
// "Use go@1.24", which says no more than is known.
func parcelTitle(parcel scene.Parcel) string {
	task := remote.Task{Operation: parcel.Operation, Sdk: parcel.Sdk, Version: parcel.Version}
	say := tr
	switch task.Operation {
	case "":
		task.Operation = remote.OperationInstall
	case remote.OperationMigrate:
		// The folder that the versions move to is what the command line ends with.
		task.CommandLine = "vfox migrate " + parcel.Target
	case remote.OperationUse:
		if parcel.Scope != scene.ScopeGlobal {
			global := taskTitleKeys[remote.OperationUse]
			say = func(key string, pairs ...any) string {
				if key == global {
					key = "taskUse"
				}
				return tr(key, pairs...)
			}
		}
	}
	return taskTitleBy(say, task)
}

// viewChoice chooses between the map and the lists of what is in use, which the
// phone keeps. view is the one shown.
func (r *Root) viewChoice(k kit.Ctx, view func() string) {
	size := ui.Current().Size()
	kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
		return kit.ButtonGroupSpec{
			ID: "overviewView", Selected: view(), MaxWidth: min(240, size.Get().Width*0.55), Collapse: true,
			OnSelect: func(value string) { r.chooseList(value == viewList) },
			Segments: []kit.Segment{
				{Value: viewMap, Label: tr("viewMap"), Icon: "map"},
				{Value: viewList, Label: tr("viewList"), Icon: "list"},
			},
		}
	})
}

// mapCard is the map of what is in use, which follows m.
func (r *Root) mapCard(k kit.Ctx, m func() scene.Map) {
	picture.Atlas(k, func() picture.AtlasSpec {
		shown := m()
		count := map[scene.NodeKind]int{}
		for _, n := range shown.Nodes {
			count[n.Kind]++
		}
		return picture.AtlasSpec{
			ID: "atlas", Map: shown,
			Bands:  [3]string{tr("mapProjects"), tr("mapVersions"), tr("mapPlugins")},
			Global: tr("mapGlobal"),
			Description: tr("phoneMapDescription", "projects", count[scene.KindProject], "versions", count[scene.KindVersion],
				"plugins", count[scene.KindPlugin]),
			Describe: nodeSays,
			OnOpen:   func(n scene.Node) { r.openNode(shown, n) },
			Sideways: true,
			Tail:     kit.PhoneTail,
		}
	})
}

// nodeSays says what a node of the map stands for.
func nodeSays(n scene.Node) string {
	key, args := picture.NodeMessage(n)
	said := tr(key, args...)
	if more := picture.NodeMore(n); more > 0 {
		said = tr("mapNodeMore", "node", said, "count", more)
	}
	return said
}

// openNode opens what a node stands for: a project, the toolchain for the global
// versions, the page of a plugin, or, for what is missing, the project that
// misses it.
func (r *Root) openNode(m scene.Map, n scene.Node) {
	switch n.Kind {
	case scene.KindProject:
		r.app.Push(app.Page{Kind: app.PageProject, Name: n.Path})
		return
	case scene.KindGlobal:
		r.app.SelectTab(app.TabToolchain)
		return
	}
	if n.State == scene.StateMissing {
		if project, ok := m.MissedBy(n); ok {
			r.app.Push(app.Page{Kind: app.PageProject, Name: project.Path})
			return
		}
	}
	r.app.Push(app.Page{Kind: app.PageSDK, Name: n.Sdk})
}

// overviewViewFile is the file of the choices of how the overview shows, which
// the phone keeps in its configuration directory.
const overviewViewFile = "overview-view.json"

// overviewView is what the file holds: whether what is in use is listed rather
// than drawn as a map. An older file also has "activity", the choice of how the
// installations were pictured: nobody chooses that now (the family of the task that
// the overview shows does), so it is read by nobody and the next save drops it.
type overviewView struct {
	List bool `json:"list"`
}

// overviewChoices are the choices of how the overview shows, which the views follow:
// whether what is in use is listed.
type overviewChoices struct {
	list *ui.Signal[bool]
}

// newOverviewChoices reads the choices that the phone keeps.
func newOverviewChoices() *overviewChoices {
	return &overviewChoices{list: ui.NewSignal(loadOverviewView().List)}
}

// saved is what the file of the choices holds.
func (c *overviewChoices) saved() overviewView {
	return overviewView{List: c.list.Peek()}
}

// prefersList reports whether the person chose the lists of what is in use over
// the map, which a binding follows.
func (r *Root) prefersList() bool { return r.overview.list.Get() }

// chooseList keeps the choice between the map and the lists. A choice that cannot
// be saved holds while the app runs.
func (r *Root) chooseList(list bool) {
	r.overview.list.Set(list)
	_ = saveOverviewView(r.overview.saved())
}

func overviewViewPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configDirName, overviewViewFile), nil
}

// loadOverviewView returns the saved choices; the map where none are saved, or the
// file is damaged.
func loadOverviewView() overviewView {
	path, err := overviewViewPath()
	if err != nil {
		return overviewView{}
	}
	// The path joins the configuration directory and the name of the file.
	data, err := os.ReadFile(filepath.Clean(path))
	var saved overviewView
	if err != nil || json.Unmarshal(data, &saved) != nil {
		return overviewView{}
	}
	return saved
}

// saveOverviewView keeps the choices, in a file that replaces the old one whole
// (see atomicfile).
func saveOverviewView(view overviewView) error {
	path, err := overviewViewPath()
	if err != nil {
		return err
	}
	data, err := json.Marshal(view)
	if err != nil {
		return err
	}
	return atomicfile.WriteFile(path, data, atomicfile.Options{DirPerm: 0o700})
}
