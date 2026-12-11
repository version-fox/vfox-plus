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
// (docs/en/dev/ui-spec.md#overview): that of the installations, in the mode that
// the person chooses, with its stages in words, and the map of what is in use.
// The conveyor and the map turn sideways only as a finger drags them, so that a
// swipe up or down scrolls the page. A computer with an older vfox+ has no
// pictures, and the overview then lists what is in use.

import (
	"encoding/json"
	"os"
	"path/filepath"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/internal/atomicfile"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The values of the choice between the map and the lists of what is in use, and
// the share of the width that the choice of the picture of the installations has
// at most before it becomes a button with a menu.
const (
	viewMap         = "map"
	viewList        = "list"
	modeChoiceShare = 0.45
)

// activityHeader is the title of what installs, with the choice of how it is
// pictured, which the phone keeps, and the button that shows all tasks.
func (r *Root) activityHeader(k kit.Ctx) {
	size := ui.Current().Size()
	kit.GroupHeader(k, msg("overviewActivity"), func() {
		kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
			return kit.ButtonGroupSpec{
				ID: "activityView", Selected: string(r.activityMode()), MaxWidth: size.Get().Width * modeChoiceShare, Collapse: true,
				OnSelect:      r.chooseActivity,
				Segments:      picture.ModeSegments(func(key string) string { return tr(key) }),
				CollapsedName: func(name string) string { return tr("activityView", "name", name) },
			}
		}).Style(s.Margin(0, 4, 0, 0))
		r.allTasksButton(k)
	}).Style(s.Align(s.Center))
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

// activity is the picture of the installations of every environment, which opens
// the list of tasks, and under it the stages of the installation that it shows. It
// follows pipeline.
func (r *Root) activity(k kit.Ctx, pipeline func() scene.Pipeline) {
	picture.Activity(k, func() picture.ActivitySpec {
		p := pipeline()
		parcel, shown := p.Shown()
		description := tr("conveyorQueued", "count", len(p.Queue))
		if shown {
			description = tr(picture.ParcelMessage(parcel), "name", parcel.Sdk, "version", parcel.Version)
		}
		return picture.ActivitySpec{
			ID: "activity", Mode: r.activityMode(), Pipeline: p, Description: description,
			Words: stageWords(), Shelf: tr("conveyorShelf"),
			Queued:   func(count int) string { return tr("conveyorQueued", "count", count) },
			OnClick:  r.openTasks,
			Sideways: true,
		}
	})
	ui.Show(func() bool {
		_, shown := pipeline().Shown()
		return shown
	}, func() {
		parcel := func() scene.Parcel {
			parcel, _ := pipeline().Shown()
			return parcel
		}
		picture.Stages(k, parcel, stageWords).Style(s.Margin(12, 4, 0, 4))
	})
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
// than drawn as a map, and how the installations are pictured.
type overviewView struct {
	List     bool   `json:"list"`
	Activity string `json:"activity,omitempty"`
}

// overviewChoices are the choices of how the overview shows, which the views follow:
// whether what is in use is listed, and how the installations are pictured.
type overviewChoices struct {
	list     *ui.Signal[bool]
	activity *ui.Signal[string]
}

// newOverviewChoices reads the choices that the phone keeps.
func newOverviewChoices() *overviewChoices {
	view := loadOverviewView()
	return &overviewChoices{list: ui.NewSignal(view.List), activity: ui.NewSignal(view.Activity)}
}

// saved is what the file of the choices holds.
func (c *overviewChoices) saved() overviewView {
	return overviewView{List: c.list.Peek(), Activity: c.activity.Peek()}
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

// activityMode is the mode of the picture of the installations, which a binding
// follows.
func (r *Root) activityMode() picture.Mode { return picture.ParseMode(r.overview.activity.Get()) }

// chooseActivity keeps the mode of the picture of the installations, as
// chooseList keeps its choice.
func (r *Root) chooseActivity(mode string) {
	r.overview.activity.Set(mode)
	_ = saveOverviewView(r.overview.saved())
}

func overviewViewPath() (string, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(dir, configDirName, overviewViewFile), nil
}

// loadOverviewView returns the saved choices; the map and the conveyor where none
// are saved, or the file is damaged.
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
