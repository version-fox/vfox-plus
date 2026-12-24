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

// Package scene lays out what the pictures of the overview show (see core/scene)
// from the state of the application: the conveyor of the installations and the
// other tasks that have a picture from the tasks, and the map of an environment from
// what vfox said of it (docs/en/dev/ui-spec.md#overview).
package scene

import (
	"cmp"
	"slices"
	"strings"
	"time"

	core "github.com/version-fox/vfox-plus/mygo/core"
	pictures "github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
)

// endedShown is how many tasks of a family that ended the picture of the family keeps.
const endedShown = 3

// NewPipeline is the conveyor of the installations among tasks, which are listed the newest first.
func NewPipeline(tasks []*state.VfoxTask) pictures.Pipeline {
	return pipelineOf(tasks, func(family pictures.Family) bool { return family == pictures.FamilyInstall })
}

// NewDoing is the pipeline of the tasks among tasks that are no installation and have a picture of their own (see
// core/scene.Family), which are listed the newest first: the one of them that runs and was started last, the others that run or
// wait, and of every family the three latest that ended.
func NewDoing(tasks []*state.VfoxTask) pictures.Pipeline {
	return pipelineOf(tasks, func(family pictures.Family) bool {
		return family != pictures.FamilyInstall && family != pictures.FamilyNone
	})
}

// NewPipelines are the conveyor of the installations among tasks, which are listed the newest first, and the pipeline of the
// other tasks that have a picture.
func NewPipelines(tasks []*state.VfoxTask) (installs, doing pictures.Pipeline) {
	return NewPipeline(tasks), NewDoing(tasks)
}

// familyOf is the family of the operation of a task.
func familyOf(task *state.VfoxTask) pictures.Family {
	switch {
	case task.Command.IsInstall():
		return pictures.FamilyInstall
	case task.Command.Operation == "":
		// FamilyOf takes the missing name for that of an installation, which a command that is none is not.
		return pictures.FamilyNone
	}
	return pictures.FamilyOf(string(task.Command.Operation))
}

// pipelineOf is the pipeline of the tasks of the families that wanted says yes to, which are listed the newest first.
func pipelineOf(tasks []*state.VfoxTask, wanted func(pictures.Family) bool) pictures.Pipeline {
	pipeline := pictures.Pipeline{Queue: []pictures.Parcel{}, Ended: []pictures.Parcel{}}
	type end struct {
		parcel pictures.Parcel
		family pictures.Family
		at     time.Time
		// ending is whether the task was cancelled and its process has not exited
		// yet, which ends later than those that have.
		ending bool
	}
	var ends []end
	// One reading of the clock for every task that is ending, so that they keep the order that they are listed in.
	now := time.Now()
	for _, task := range tasks {
		family := familyOf(task)
		if !wanted(family) {
			continue
		}
		parcel := parcelOf(task)
		switch task.Status() {
		case state.TaskRunning:
			// The conveyor carries one installation, and the pipeline of the others one task, the one that was started
			// last (core/scene.Pipeline.Of cuts it into one for each family); those that run in other environments beside
			// it wait at its start, as they are.
			if pipeline.Current == nil {
				pipeline.Current = &parcel
				continue
			}
			pipeline.Queue = append(pipeline.Queue, parcel)
		case state.TaskQueued:
			pipeline.Queue = append(pipeline.Queue, parcel)
		default:
			at, finished := task.FinishedAt()
			switch {
			case !finished:
				// Cancelled while it ran, and its process has not exited: it ends now, as far as the picture can say.
				parcel.Ended = now.UnixMilli()
			case !at.IsZero():
				parcel.Ended = at.UnixMilli()
			}
			ends = append(ends, end{parcel: parcel, family: family, at: at, ending: !finished})
		}
	}
	// Tasks end in another order than they were queued in: those of other
	// environments run beside each other, and a queued one is cancelled while an
	// older one runs.
	slices.SortStableFunc(ends, func(x, y end) int {
		switch {
		case x.ending != y.ending:
			if x.ending {
				return -1
			}
			return 1
		default:
			return y.at.Compare(x.at)
		}
	})
	// Of every family the latest that ended: each picture shows its own, whatever the others did since.
	kept := map[pictures.Family]int{}
	for _, e := range ends {
		if kept[e.family] < endedShown {
			kept[e.family]++
			pipeline.Ended = append(pipeline.Ended, e.parcel)
		}
	}
	slices.Reverse(pipeline.Queue)
	return pipeline
}

// parcelOf is the parcel of a task. An installation has its stage and how far its download has come, as vfox says them;
// the other tasks say a line or two at their end, and have what they act on, and no stage.
func parcelOf(task *state.VfoxTask) pictures.Parcel {
	parcel := pictures.Parcel{
		Task: task.ID, Environment: task.Environment, Sdk: task.Command.Sdk, Version: task.Command.Version,
		Status: string(task.Status()),
	}
	if task.Command.IsInstall() {
		parcel.Stage = string(task.Stage())
		if progress, ok := task.Progress(); ok {
			parcel.Progress = &progress
		}
	} else {
		parcel.Operation = string(task.Command.Operation)
		// `vfox migrate <path>` ends with the folder.
		if task.Command.Operation == vfox.OperationMigrate && len(task.Command.Arguments) > 0 {
			parcel.Target = task.Command.Arguments[len(task.Command.Arguments)-1]
		}
		parcel.Scope = scopeOf(task.Command)
	}
	if line, ok := task.LastLine(); ok {
		parcel.Line = line
	}
	if message, ok := task.ErrorMessage(); ok {
		parcel.Error = message
	}
	return parcel
}

// scopeOf is where a use or an unuse acts, as the flag that follows its name on the command line says
// (`vfox use --global|--project <name>@<version>`, `vfox unuse --global|--project <name>`): the scope of the version in use,
// which the picture of the use reads in the sky. It is empty for every other command, and for a command whose flag is none of
// the two, so that nothing is said that the command line did not say.
func scopeOf(command vfox.VfoxCommand) string {
	if (command.Operation != vfox.OperationUse && command.Operation != vfox.OperationUnuse) || len(command.Arguments) < 2 {
		return ""
	}
	switch command.Arguments[1] {
	case "--global":
		return pictures.ScopeGlobal
	case "--project":
		return pictures.ScopeProject
	}
	return ""
}

// Project is what the map shows of a project.
type Project struct {
	Name, Path string
	Tools      []state.ProjectTool
}

// The IDs of the nodes.
func versionID(sdk, version string) string { return "version:" + sdk + "@" + version }
func pluginID(sdk string) string           { return "plugin:" + sdk }
func projectID(path string) string         { return "project:" + path }

const globalID = "global"

// builder collects the nodes and links of a map.
type builder struct {
	nodes map[string]*pictures.Node
	order []string
	links []pictures.Link
}

// node is the node with id, which is made from n the first time.
func (b *builder) node(id string, n pictures.Node) *pictures.Node {
	if existing, ok := b.nodes[id]; ok {
		return existing
	}
	n.ID = id
	b.nodes[id] = &n
	b.order = append(b.order, id)
	return &n
}

// version is the node of a version of sdk, linked to its plugin.
func (b *builder) version(sdk, version string, state pictures.NodeState) *pictures.Node {
	plugin := b.node(pluginID(sdk), pictures.Node{
		Layer: pictures.LayerPlugins, Kind: pictures.KindPlugin, Label: sdk, Sdk: sdk, State: pictures.StateMissing,
	})
	id := versionID(sdk, version)
	if existing, ok := b.nodes[id]; ok {
		return existing
	}
	n := b.node(id, pictures.Node{Layer: pictures.LayerVersions, Kind: pictures.KindVersion, Label: version, Sdk: sdk, State: state})
	b.links = append(b.links, pictures.Link{From: id, To: plugin.ID, State: state})
	return n
}

// NewMap is the map of an environment that has the installed SDKs, the projects
// and the installations that run or wait: the versions in use, those that the
// projects miss and those that are installed now, over their plugins.
func NewMap(installed []core.InstalledSdk, projects []Project, installs []pictures.Parcel) pictures.Map {
	b := &builder{nodes: map[string]*pictures.Node{}}
	for _, sdk := range installed {
		b.node(pluginID(sdk.Name), pictures.Node{
			Layer: pictures.LayerPlugins, Kind: pictures.KindPlugin, Label: sdk.Name, Sdk: sdk.Name, Versions: len(sdk.Versions),
			State: pictures.StateReady,
		})
	}
	for _, sdk := range installed {
		if !sdk.HasCurrent {
			continue
		}
		global := b.node(globalID, pictures.Node{Layer: pictures.LayerProjects, Kind: pictures.KindGlobal, State: pictures.StateReady})
		version := b.version(sdk.Name, sdk.Current, pictures.StateReady)
		b.links = append(b.links, pictures.Link{From: global.ID, To: version.ID, State: pictures.StateReady})
	}
	for _, project := range projects {
		node := b.node(projectID(project.Path), pictures.Node{
			Layer: pictures.LayerProjects, Kind: pictures.KindProject, Label: project.Name, Path: project.Path, State: pictures.StateReady,
		})
		for _, tool := range project.Tools {
			name, state := tool.Current, pictures.StateReady
			if tool.Missing() {
				name, state = tool.Required, pictures.StateMissing
				node.State = pictures.StateMissing
			}
			version := b.version(tool.Sdk, name, state)
			b.links = append(b.links, pictures.Link{From: node.ID, To: version.ID, State: state})
		}
	}
	for _, parcel := range installs {
		if parcel.Sdk == "" || parcel.Version == "" {
			continue
		}
		id := versionID(parcel.Sdk, parcel.Version)
		node := b.version(parcel.Sdk, parcel.Version, pictures.StateInstalling)
		node.State = pictures.StateInstalling
		// A version that installs more than once, as in a reinstall that waits
		// for the first, is as far as the one that has come farthest.
		if front := parcel.Front(); node.Progress == nil || front > *node.Progress {
			node.Progress = &front
		}
		for i, link := range b.links {
			if link.From == id || link.To == id {
				b.links[i].State = pictures.StateInstalling
			}
		}
	}
	return b.layout()
}

// perRow is how many nodes a row of a plane holds before another one starts,
// widestStep how far apart, of half the plane, the nodes of a single row stand at
// most, so that their names have room in a narrow window, and widestRowStep how
// far apart the rows stand at most, of half the depth of the plane. The pictures
// show the map turned a little, which moves what is farther back to the left:
// lean is how far to the right, of half the plane, a node stands for each half
// depth that it is back, so that the nodes show evenly spaced.
const (
	perRow        = 6
	widestStep    = 0.7
	widestRowStep = 1.2
	lean          = 0.085
)

// layout places the nodes of each plane, in an order that crosses few links: the
// plugins by name, the versions under them, the newest first, and the top plane
// over the middle of what each of its nodes uses.
func (b *builder) layout() pictures.Map {
	planes := map[pictures.Layer][]*pictures.Node{}
	for _, id := range b.order {
		n := b.nodes[id]
		planes[n.Layer] = append(planes[n.Layer], n)
	}
	plugins := planes[pictures.LayerPlugins]
	slices.SortStableFunc(plugins, func(x, y *pictures.Node) int { return cmp.Compare(x.Sdk, y.Sdk) })
	place(plugins)
	rank := map[string]int{}
	for i, n := range plugins {
		rank[n.Sdk] = i
	}
	versions := planes[pictures.LayerVersions]
	slices.SortStableFunc(versions, func(x, y *pictures.Node) int {
		return cmp.Or(cmp.Compare(rank[x.Sdk], rank[y.Sdk]), core.CompareVersions(y.Label, x.Label))
	})
	place(versions)
	// The barycentre of what a node of the top plane uses; the global node is
	// first among those over the same place.
	used := map[string][]float64{}
	for _, link := range b.links {
		if from, to := b.nodes[link.From], b.nodes[link.To]; from.Layer == pictures.LayerProjects {
			used[from.ID] = append(used[from.ID], to.X)
		}
	}
	// A node that uses nothing goes after the others.
	centre := func(n *pictures.Node) float64 {
		if len(used[n.ID]) == 0 {
			return 2
		}
		total := 0.0
		for _, x := range used[n.ID] {
			total += x
		}
		return total / float64(len(used[n.ID]))
	}
	tops := planes[pictures.LayerProjects]
	slices.SortStableFunc(tops, func(x, y *pictures.Node) int {
		return cmp.Or(cmp.Compare(centre(x), centre(y)), cmp.Compare(strings.ToLower(x.Label), strings.ToLower(y.Label)))
	})
	place(tops)
	result := pictures.Map{Nodes: []pictures.Node{}, Links: b.links}
	if result.Links == nil {
		result.Links = []pictures.Link{}
	}
	for _, plane := range [][]*pictures.Node{tops, versions, plugins} {
		for _, n := range plane {
			result.Nodes = append(result.Nodes, *n)
		}
	}
	return result
}

// place spreads the nodes of a plane, in their order from left to right, centred
// on it. The nodes of a single row stand apart, up to widestStep between two, so
// that their names have room on a narrow window. More than perRow nodes go on
// several rows in a zigzag, each node as it shows a little to the right of the one
// before, so that none stands behind another and the order from the left stays
// that of the links.
func place(nodes []*pictures.Node) {
	rows := (len(nodes) + perRow - 1) / perRow
	if len(nodes) < 2 {
		return
	}
	if rows == 1 {
		step := min(widestStep, 2/float64(len(nodes)-1))
		for i, n := range nodes {
			n.X = (float64(i) - float64(len(nodes)-1)/2) * step
		}
		return
	}
	rowStep := min(widestRowStep, 2/float64(rows-1))
	// How far to each side the zigzag goes, leaving room for the lean.
	half := 1 - lean*rowStep*float64(rows-1)/2
	for i, n := range nodes {
		n.Z = (float64(i%rows) - float64(rows-1)/2) * rowStep
		n.X = -half + float64(i)*2*half/float64(len(nodes)-1) + lean*n.Z
	}
}

// Of is the scene of model, from what is known now: the conveyor of the
// installations of every environment, the other tasks that have a picture, and the map
// of model. What the map shows of the projects is what vfox said of them; asking again
// is for the caller. The map reads the installations only.
func Of(model *state.EnvModel, tasks []*state.VfoxTask) pictures.Scene {
	pipeline, doing := NewPipelines(tasks)
	scene := pictures.Scene{Pipeline: pipeline, Doing: doing}
	installed, _ := model.Installed.Value()
	var projects []Project
	for _, ref := range model.Projects.List() {
		status, ok := model.Projects.Status(ref.Path).Value()
		if !ok {
			status = state.Project{}
		}
		projects = append(projects, Project{Name: ref.Name(), Path: ref.Path, Tools: status.Tools})
	}
	var installs []pictures.Parcel
	for _, task := range tasks {
		if task.Environment == model.ID() && task.Command.IsInstall() && task.Status().IsActive() {
			installs = append(installs, parcelOf(task))
		}
	}
	scene.Map = NewMap(installed, projects, installs)
	return scene
}
