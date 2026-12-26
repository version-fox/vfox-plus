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

// Package scene is what the pictures of the overview show: the conveyor of the
// installations, whose stages vfox says as it works, the other work that the
// application runs as tasks (the plugins, the version in use, a migration, the
// removal of a version), and the map of an environment, with its projects over the
// versions that they use over its plugins. state/scene lays it out from the state of
// the application, so that the desktop, the web interface and the phone app, which
// reads it as JSON from the remote API, draw the same
// (docs/en/dev/ui-spec.md#overview).
package scene

// Scene is what the pictures of one environment show.
type Scene struct {
	// Pipeline is the conveyor of the installations only, which the rivers of the map read too. A client that is older than
	// Doing draws these and no others, as it always did, and a computer that is older than Doing leaves Doing out.
	Pipeline Pipeline `json:"pipeline"`
	// Doing are the parcels of the other tasks that have a picture (see Family), by their Operation: left out where there are
	// none. Of a family it keeps the same as Pipeline does, the three latest that ended; the picture of the overview is chosen
	// from both (Choose).
	Doing Pipeline `json:"doing,omitzero"`
	Map   Map      `json:"map"`
}

// The statuses of a parcel, which are those of its task.
const (
	StatusQueued    = "queued"
	StatusRunning   = "running"
	StatusSucceeded = "succeeded"
	StatusFailed    = "failed"
	StatusCancelled = "cancelled"
)

// The scopes of a use and of an unuse (Parcel.Scope): the version of the user, which every new shell has, and the version of one
// folder, which the project file of that folder pins.
const (
	ScopeGlobal  = "global"
	ScopeProject = "project"
)

// The stages of an installation that vfox says it reaches.
const (
	StageResolving   = "resolve"
	StageDownloading = "download"
	StageVerifying   = "verify"
	StageUnpacking   = "unpack"
	StageInstalled   = "done"
)

// Parcel is a task that a picture shows: an installation on the conveyor, or work of another family (Operation). Only an
// installation has stages and a download that comes along; vfox says a line or two of the others at their end ("Now using
// ...", "Migrated ..."), so that what a picture shows of them is their Status, the last Line and the Error, and nothing is
// invented between.
type Parcel struct {
	Task        int    `json:"task"`
	Environment string `json:"environment"`
	// Sdk and Version are what the task acts on: the SDK and its version, the plugin as Sdk where it works on one, and
	// neither where it works on all of them. Target says the rest.
	Sdk     string `json:"sdk"`
	Version string `json:"version"`
	// Operation is the operation of the task, by the name that vfox+ gives it (mygo/core/vfox): empty for an installation,
	// which is every parcel of Pipeline. Family says what it is.
	Operation string `json:"operation,omitempty"`
	// Target is what else the task acts on: the folder that a migration moves the installed versions to.
	Target string `json:"target,omitempty"`
	// Scope is where a use or an unuse acts: ScopeGlobal for the user, ScopeProject for one folder, as the flag of the command
	// line says (`vfox use --global|--project`). It is left out of every other task, and by a computer that is older, so that the
	// picture of the version in use says no scope where it does not know one.
	Scope string `json:"scope,omitempty"`
	// Status is that of the task.
	Status string `json:"status"`
	// Stage is the stage that vfox said it reached, empty before it said any. Only an installation has one.
	Stage string `json:"stage,omitempty"`
	// Progress is how far the download has come, from 0 to 1. Only an installation has one.
	Progress *float64 `json:"progress,omitempty"`
	// Ended is when the task ended, in milliseconds since the epoch: left out of a task that has not ended, and by a computer that is
	// older, which does not say it. Of the tasks of several families that ended the picture of the overview takes that of the one that
	// ended last (Choose), by this, and by the task numbers, which grow as tasks are started, where a parcel does not say.
	Ended int64 `json:"ended,omitempty"`
	// Line is the last line that vfox printed.
	Line string `json:"line,omitempty"`
	// Error is what vfox said of a failure.
	Error string `json:"error,omitempty"`
}

// Family is the family of the parcel's operation (FamilyOf).
func (p Parcel) Family() Family { return FamilyOf(p.Operation) }

// Active reports whether the installation waits or runs.
func (p Parcel) Active() bool { return p.Status == StatusQueued || p.Status == StatusRunning }

// The stations of the conveyor, which a parcel goes through in this order.
const (
	StationResolve = iota
	StationDownload
	StationVerify
	StationUnpack
	// StationDone is where an installed parcel ends: on the shelf.
	StationDone
)

// Station is where the parcel is on the conveyor: at the stage that vfox said it
// reached, at the first before it said any, and at the end once installed.
func (p Parcel) Station() int {
	if p.Status == StatusSucceeded {
		return StationDone
	}
	switch p.Stage {
	case StageDownloading:
		return StationDownload
	case StageVerifying:
		return StationVerify
	case StageUnpacking:
		return StationUnpack
	case StageInstalled:
		return StationDone
	}
	return StationResolve
}

// Front is how far the water of the installation has come along its river of the
// map, from 0 to 1: as far as the stage that vfox reached, and while it downloads
// as far as the download has come.
func (p Parcel) Front() float64 {
	switch p.Status {
	case StatusSucceeded:
		return 1
	case StatusQueued:
		return 0
	}
	switch p.Station() {
	case StationDownload:
		progress := 0.0
		if p.Progress != nil {
			progress = min(max(*p.Progress, 0), 1)
		}
		return 0.15 + 0.65*progress
	case StationVerify:
		return 0.85
	case StationUnpack:
		return 0.93
	case StationDone:
		return 1
	}
	return 0.08
}

// Pipeline is the conveyor: the installation on it, those that wait for their
// turn, the oldest first, and the latest that ended, the newest first. Scene.Doing is
// one of the other tasks, of every family that has a picture, which Of cuts into the
// pipeline of one.
type Pipeline struct {
	Current *Parcel  `json:"current,omitempty"`
	Queue   []Parcel `json:"queue"`
	Ended   []Parcel `json:"ended"`
}

// Shown is the parcel that the conveyor shows: the one that runs, or else the one
// that ended last.
func (p Pipeline) Shown() (Parcel, bool) {
	if p.Current != nil {
		return *p.Current, true
	}
	if len(p.Ended) > 0 {
		return p.Ended[0], true
	}
	return Parcel{}, false
}

// IsEmpty reports whether nothing was installed, waits or installs.
func (p Pipeline) IsEmpty() bool { return p.Current == nil && len(p.Queue) == 0 && len(p.Ended) == 0 }

// IsZero says that an empty pipeline is left out of the JSON of a scene where it is the field of one that is optional
// (Scene.Doing).
func (p Pipeline) IsZero() bool { return p.IsEmpty() }

// Layer is a plane of the map, counted from the top.
type Layer int

// The planes of the map.
const (
	LayerProjects Layer = iota
	LayerVersions
	LayerPlugins
)

// NodeKind is what a node of the map stands for.
type NodeKind string

// The kinds of nodes.
const (
	// KindGlobal stands for the versions that new shells use, which an
	// interface names.
	KindGlobal  NodeKind = "global"
	KindProject NodeKind = "project"
	KindVersion NodeKind = "version"
	KindPlugin  NodeKind = "plugin"
)

// NodeState says whether what a node stands for is there.
type NodeState string

// The states of nodes and links.
const (
	StateReady      NodeState = "ready"
	StateMissing    NodeState = "missing"
	StateInstalling NodeState = "installing"
)

// Node is a thing of the map.
type Node struct {
	ID    string   `json:"id"`
	Layer Layer    `json:"layer"`
	Kind  NodeKind `json:"kind"`
	// Label is the name of a project, of a version or of a plugin.
	Label string `json:"label,omitempty"`
	// Sdk is the plugin of a version or of a plugin, Path the folder of a
	// project, and Versions how many versions a plugin has installed.
	Sdk      string    `json:"sdk,omitempty"`
	Path     string    `json:"path,omitempty"`
	Versions int       `json:"versions,omitempty"`
	State    NodeState `json:"state"`
	// X and Z place the node in its band of the map, from -1 to 1: across it, and
	// from front to back.
	X float64 `json:"x"`
	Z float64 `json:"z"`
	// Progress is how far the water of a version that installs has come along its
	// river, as Parcel.Front says it.
	Progress *float64 `json:"progress,omitempty"`
	// InUse are the versions in use that Merged put into the node of their plugin,
	// the one that the node shows first.
	InUse []Use `json:"-"`
}

// Link joins a node to one of the next band that it uses.
type Link struct {
	From  string    `json:"from"`
	To    string    `json:"to"`
	State NodeState `json:"state"`
}

// Map is the map of an environment: the nodes of each band in the order that they
// are placed in, and the links between them.
type Map struct {
	Nodes []Node `json:"nodes"`
	Links []Link `json:"links"`
}

// MissedBy is the first project that uses what a node stands for, a version or a
// plugin, and misses it.
func (m Map) MissedBy(missing Node) (Node, bool) {
	nodes := make(map[string]Node, len(m.Nodes))
	for _, n := range m.Nodes {
		nodes[n.ID] = n
	}
	for _, link := range m.Links {
		from, to := nodes[link.From], nodes[link.To]
		if from.Kind != KindProject || link.State != StateMissing {
			continue
		}
		if to.ID == missing.ID || missing.Kind == KindPlugin && to.Sdk == missing.Sdk {
			return from, true
		}
	}
	return Node{}, false
}
