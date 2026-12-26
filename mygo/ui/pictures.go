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

package ui

// The pictures of the overview: that of the work that the application runs as tasks, which the family of the task that it shows
// chooses (picture.FamilyModes) and which no person chooses, with the stages of an installation in words, and the map of what is
// in use (docs/en/dev/ui-spec.md#overview).

import (
	"github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	layout "github.com/version-fox/vfox-plus/mygo/state/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/picture"
)

// The values of the choice between the map and the lists of what is in use,
// which gives up its icons, and at last becomes a dropdown, where it would be
// wider than viewChoiceWidth dp or than viewChoiceShare of the page.
const (
	viewMap         = "map"
	viewList        = "list"
	viewChoiceWidth = 240
	viewChoiceShare = 0.55
)

// activityHeader is the title of the work that the application runs, with the way to all tasks.
func (a *App) activityHeader(k kit.Ctx, in *kit.Arrivals) {
	in.Rise(k, kit.SectionHeader(k, func() string { return a.T("overviewActivity") }, func() {
		a.allTasksButton(k)
	}).Style(style.Align(style.Center)))
}

// tasks are the tasks of the computer, the newest first.
func (a *App) tasks() []*state.VfoxTask {
	views := a.mirror.tasks.Get()
	tasks := make([]*state.VfoxTask, len(views))
	for i, view := range views {
		tasks[i] = view.Task
	}
	return tasks
}

// pipeline is what installs, as the conveyor and the rivers of the map show it, which a binding follows.
func (a *App) pipeline() scene.Pipeline { return layout.NewPipeline(a.tasks()) }

// pictured is the picture of the overview: the family of the task that it shows, which runs, or else the one that was started
// last of those that ended, and the parcels of that family. Its family is none where there is no task to picture. It is a binding's.
func (a *App) pictured() scene.Picture {
	tasks := a.tasks()
	return scene.Choose(layout.NewPipeline(tasks), layout.NewDoing(tasks))
}

// hasPicture reports whether there is a task to picture, which a binding follows.
func (a *App) hasPicture() bool { return a.pictured().Family != scene.FamilyNone }

// activityCard is the picture of the work that the application runs, which the family of the task that it shows chooses, and,
// under the conveyor, the stages of the installation that it shows.
func (a *App) activityCard(k kit.Ctx, in *kit.Arrivals) {
	pictured := mui.NewMemoFunc(a.pictured, nil)
	// The picture has a pose of its own, as it is touched: it is held by a column that comes in on its turn.
	in.Block(k, func() {
		picture.Activity(k, func() picture.ActivitySpec {
			current := pictured.Get()
			return picture.ActivitySpec{
				ID: "activity", Family: current.Family, Pipeline: current.Pipeline, Description: picture.Says(a.T, current, a.parcelTitle),
				Words: a.stageWords(), Title: a.parcelTitle, Status: picture.StatusWordsOf(a.T), Shelf: a.T("conveyorShelf"),
				Queued:  func(count int) string { return a.T("conveyorQueued", "count", count) },
				OnClick: a.showTasks,
			}
		})
	})
	// The stages are those of an installation, and no other task has any.
	installation := func() (scene.Parcel, bool) {
		current := pictured.Get()
		if current.Family != scene.FamilyInstall {
			return scene.Parcel{}, false
		}
		return current.Pipeline.Shown()
	}
	mui.Show(func() bool { _, shown := installation(); return shown }, func() {
		picture.Stages(k, func() scene.Parcel { parcel, _ := installation(); return parcel }, a.stageWords).
			Style(style.Margin(gapM, gapXS, 0, gapXS))
	})
}

// parcelTitle names what the task of a parcel does as the list of the tasks names it: "Install nodejs@24.11.0", "Use go@1.24",
// "Move installed versions to /data/sdks".
func (a *App) parcelTitle(parcel scene.Parcel) string {
	command := vfox.VfoxCommand{Operation: vfox.VfoxOperation(parcel.Operation), Sdk: parcel.Sdk, Version: parcel.Version}
	switch command.Operation {
	case "":
		command.Operation = vfox.OperationInstall
	case vfox.OperationMigrate:
		command.Arguments = []string{"migrate", parcel.Target}
	}
	return a.taskTitle(command)
}

// stageWords are the words of the stages of an installation.
func (a *App) stageWords() picture.StageWords {
	return picture.StageWords{
		Names: [5]string{
			a.T("conveyorResolve"), a.T("conveyorDownload"), a.T("conveyorVerify"), a.T("conveyorUnpack"), a.T("conveyorInstalled"),
		},
		Percent: func(percent int) string { return a.T("conveyorPercent", "percent", percent) },
		Done:    a.T("conveyorStepDone"), Current: a.T("conveyorStepCurrent"), Waiting: a.T("conveyorStepWaiting"),
		Failed: a.T("conveyorFailed"), Cancelled: a.T("taskStatusCancelled"),
	}
}

// inUseMap is the map of what is in use in the environment of model, which a binding follows.
func (a *App) inUseMap(model *state.EnvModel) scene.Map {
	em := a.mirror.env(model)
	var projects []layout.Project
	for _, entry := range em.projects.Get().Projects {
		projects = append(projects, layout.Project{Name: entry.Ref.Name(), Path: entry.Ref.Path, Tools: entry.Status.Value.Tools})
	}
	// The installations that run and wait, as the conveyor has them, in the order of the tasks (layout.Of).
	pipeline := a.pipeline()
	parcels := map[int]scene.Parcel{}
	if pipeline.Current != nil {
		parcels[pipeline.Current.Task] = *pipeline.Current
	}
	for _, parcel := range pipeline.Queue {
		parcels[parcel.Task] = parcel
	}
	var installs []scene.Parcel
	for _, task := range a.mirror.tasks.Get() {
		if parcel, ok := parcels[task.ID]; ok && task.Environment == model.ID() {
			installs = append(installs, parcel)
		}
	}
	return layout.NewMap(em.installed.Get().Value, projects, installs)
}

// inUseSection is what is in use: the global version of each plugin, and the
// versions that each project uses, drawn as a map or listed.
func (a *App) inUseSection(k kit.Ctx, model *state.EnvModel, in *kit.Arrivals) {
	atlas := mui.NewMemoFunc(func() scene.Map { return a.inUseMap(model) }, nil)
	// A map of nothing says less than the list, which says that nothing is in use.
	drawable := func() bool { return len(atlas.Get().Links) > 0 }
	view := func() string {
		if a.mirror.settings.Get().OverviewList || !drawable() {
			return viewList
		}
		return viewMap
	}
	in.Rise(k, kit.SectionHeader(k, func() string { return a.T("overviewInUse") }, func() {
		mui.Show(drawable, func() {
			kit.ButtonGroup(k, func() kit.ButtonGroupSpec {
				return kit.ButtonGroupSpec{
					ID: "overview-view", Selected: view(), MaxWidth: min(viewChoiceWidth, a.pageWidth()*viewChoiceShare), Collapse: true,
					OnSelect: func(value string) {
						a.updateSettings(func(s *settings.AppSettings) { s.OverviewList = value == viewList })
					},
					Segments: []kit.Segment{
						{Value: viewMap, Label: a.T("viewMap"), Icon: "map"},
						{Value: viewList, Label: a.T("viewList"), Icon: "list"},
					},
				}
			})
		})
	}))
	// What is in use comes in on its turn, and the view that the choice picks rises into its place as the one that was there goes.
	in.Block(k, func() {
		switchView(k, view, func(view string) {
			if view == viewList {
				a.inUseList(k, model)
				return
			}
			a.mapCard(k, atlas.Get)
		})
	})
}

// mapCard is the map of what is in use.
func (a *App) mapCard(k kit.Ctx, atlas func() scene.Map) {
	picture.Atlas(k, func() picture.AtlasSpec {
		m := atlas()
		count := map[scene.NodeKind]int{}
		for _, n := range m.Nodes {
			count[n.Kind]++
		}
		return picture.AtlasSpec{
			ID: "atlas", Map: m,
			Bands: [3]string{a.T("mapProjects"), a.T("mapVersions"), a.T("mapPlugins")}, Global: a.T("mapGlobal"),
			Description: a.T("mapDescription", "projects", count[scene.KindProject], "versions", count[scene.KindVersion], "plugins", count[scene.KindPlugin]),
			Describe:    a.nodeSays,
			OnOpen:      func(n scene.Node) { a.openNode(m, n) },
		}
	})
}

// nodeSays says what a node of the map stands for.
func (a *App) nodeSays(n scene.Node) string {
	key, args := picture.NodeMessage(n)
	said := a.T(key, args...)
	if more := picture.NodeMore(n); more > 0 {
		said = a.T("mapNodeMore", "node", said, "count", more)
	}
	return said
}

// openNode opens the page of what a node stands for: a project, the versions of
// a plugin, or, for what is missing, the project that misses it.
func (a *App) openNode(m scene.Map, n scene.Node) {
	switch n.Kind {
	case scene.KindProject:
		a.showProject(n.Path)
		return
	case scene.KindGlobal:
		a.showSdk("")
		return
	}
	if n.State == scene.StateMissing {
		if project, ok := m.MissedBy(n); ok {
			a.showProject(project.Path)
			return
		}
	}
	a.showSdk(n.Sdk)
}
