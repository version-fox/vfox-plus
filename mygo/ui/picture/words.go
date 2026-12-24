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

// What the desktop and the phone app say beside the pictures: the stages of an
// installation in a row of chips under the picture, what a picture says of the task that
// it shows (the accessible name of the picture), and the messages of a parcel and of a node,
// which both applications keep under the same keys (docs/en/dev/ui-spec.md#overview). The
// words are those that the application has: a picture of the overview adds none.

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core/scene"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// ParcelMessage is the key of the message that says what an installation does, or
// did; its arguments are the name and the version of the parcel.
func ParcelMessage(p scene.Parcel) string {
	switch p.Status {
	case scene.StatusSucceeded:
		return "conveyorDone"
	case scene.StatusFailed:
		return "conveyorBroke"
	case scene.StatusCancelled:
		return "conveyorCancelled"
	}
	return "conveyorInstalling"
}

// Text says a message of the application by its key, with its arguments: pairs of names and values (the T of the desktop, the tr
// of the phone app).
type Text func(key string, args ...any) string

// StatusWords say how a task stands, in the words of the list of the tasks.
type StatusWords struct {
	Queued, Running, Done, Failed, Cancelled string
}

// StatusWordsOf are the words of the tasks that text says: taskStatusQueued, taskStatusRunning, taskStatusSucceeded,
// taskStatusFailed and taskStatusCancelled.
func StatusWordsOf(text Text) StatusWords {
	return StatusWords{
		Queued: text("taskStatusQueued"), Running: text("taskStatusRunning"), Done: text("taskStatusSucceeded"),
		Failed: text("taskStatusFailed"), Cancelled: text("taskStatusCancelled"),
	}
}

// Of says how a task of that status stands (scene.Status…), and the status itself where it is none that is known.
func (w StatusWords) Of(status string) string {
	switch status {
	case scene.StatusQueued:
		return w.Queued
	case scene.StatusRunning:
		return w.Running
	case scene.StatusSucceeded:
		return w.Done
	case scene.StatusFailed:
		return w.Failed
	case scene.StatusCancelled:
		return w.Cancelled
	}
	return status
}

// DoingSays says what a task that is no installation does, or did, as the snack bar says it: its title, which the list of the
// tasks names it by, as done (taskSucceeded) or as failed (taskFailed) where it ended so, and with how it stands after it where it
// waits or was cancelled. A task that runs is its title.
func DoingSays(text Text, title string, parcel scene.Parcel) string {
	switch parcel.Status {
	case scene.StatusSucceeded:
		return text("taskSucceeded", "title", title)
	case scene.StatusFailed:
		return text("taskFailed", "title", title)
	case scene.StatusQueued:
		return title + " · " + text("taskStatusQueued")
	case scene.StatusCancelled:
		return title + " · " + text("taskStatusCancelled")
	}
	return title
}

// Says is what a picture of the overview says of itself, its accessible name (ActivitySpec.Description): of an installation what
// the conveyor says (ParcelMessage), of another family what its task says in the words of the tasks (DoingSays, with the title
// that title gives), and, where no parcel is shown, how many wait. Where only tasks of another family wait, the first of them is
// what the picture says.
func Says(text Text, picture scene.Picture, title func(scene.Parcel) string) string {
	pipeline := picture.Pipeline
	parcel, shown := pipeline.Shown()
	if !shown && picture.Family != scene.FamilyInstall && len(pipeline.Queue) > 0 {
		parcel, shown = pipeline.Queue[0], true
	}
	switch {
	case !shown:
		return text("conveyorQueued", "count", len(pipeline.Queue))
	case picture.Family == scene.FamilyInstall || title == nil:
		return text(ParcelMessage(parcel), "name", parcel.Sdk, "version", parcel.Version)
	}
	return DoingSays(text, title(parcel), parcel)
}

// NodeMessage is the key of the message that says what a node of the map stands
// for, with its arguments: pairs of names and values. Of a plugin of a crowded
// map (scene.Map.Merged) it says the version that it shows, and NodeMore how many
// more are in use.
func NodeMessage(n scene.Node) (key string, args []any) {
	if n.Kind == scene.KindPlugin && len(n.InUse) > 0 {
		shown := n.InUse[0]
		n.Kind, n.Label, n.State = scene.KindVersion, shown.Version, shown.State
	}
	switch n.Kind {
	case scene.KindGlobal:
		return "mapNodeGlobal", nil
	case scene.KindProject:
		key = "mapNodeProject"
		if n.State == scene.StateMissing {
			key = "mapNodeProjectMissing"
		}
		return key, []any{"name", n.Label}
	case scene.KindVersion:
		key = "mapNodeVersion"
		switch n.State {
		case scene.StateMissing:
			key = "mapNodeVersionMissing"
		case scene.StateInstalling:
			key = "mapNodeVersionInstalling"
		}
		return key, []any{"name", n.Sdk, "version", n.Label}
	}
	if n.State == scene.StateMissing {
		return "mapNodePluginMissing", []any{"name", n.Sdk}
	}
	return "mapNodePlugin", []any{"name", n.Sdk, "count", n.Versions}
}

// NodeMore is how many more versions are in use than the one that NodeMessage
// says, of a plugin of a crowded map; the message "mapNodeMore" says them after it,
// with the arguments "node", what NodeMessage says, and "count".
func NodeMore(n scene.Node) int { return max(len(n.InUse)-1, 0) }

// StageWords are the words of the stages under the conveyor.
type StageWords struct {
	// Names name the stages: resolve, download, verify, unpack and installed.
	Names [5]string
	// Percent writes how far a download has come, from 0 to 100.
	Percent func(int) string
	// What a stage says of itself to assistive technology, beside its name.
	Done, Current, Waiting, Failed, Cancelled string
}

// ParcelValue is what Stages takes as its parcel: a scene.Parcel, which it reads once, or a function giving one, which it
// follows.
type ParcelValue interface {
	scene.Parcel | func() scene.Parcel
}

// WordsValue is what Stages takes as its words: StageWords, which it reads once, or a function giving them, which it
// follows.
type WordsValue interface {
	StageWords | func() StageWords
}

// stageChip is what the chip of a stage shows: its colours, its icon, its name, and what it says of itself.
type stageChip struct {
	background, foreground kit.Color
	icon, name, said       string
}

// Stages are the stages of an installation in a row of chips: those that are
// over, the one that it is at, and those to come. It follows parcel and words,
// given as functions.
func Stages[P ParcelValue, W WordsValue](k kit.Ctx, parcel P, words W) ui.Element {
	shown, said := valueOf[scene.Parcel](parcel), valueOf[StageWords](words)
	cs := k.Colors()
	icons := [5]string{"search", "install", "verified", "unpack", "succeeded"}
	chipOf := func(i int) stageChip {
		parcel, words := shown(), said()
		at, status := parcel.Station(), parcel.Status
		c := stageChip{
			background: cs.SurfaceContainerHigh, foreground: cs.OnSurfaceVariant, icon: icons[i], name: words.Names[i], said: words.Waiting,
		}
		switch {
		case i < at || status == scene.StatusSucceeded:
			c.background, c.foreground, c.icon, c.said = cs.TertiaryContainer, cs.OnTertiaryContainer, "check", words.Done
		case i != at:
		case status == scene.StatusRunning:
			c.background, c.foreground, c.said = cs.PrimaryContainer, cs.OnPrimaryContainer, words.Current
			if i == scene.StationDownload && parcel.Progress != nil {
				c.name += " " + words.Percent(int(*parcel.Progress*100+0.5))
			}
		case status == scene.StatusFailed:
			c.background, c.foreground, c.icon, c.said = cs.ErrorContainer, cs.OnErrorContainer, "error", words.Failed
		case status == scene.StatusCancelled:
			c.icon, c.said = "cancel", words.Cancelled
		}
		return c
	}
	return ui.Row().Key("steps").Style(s.Wrap(true), s.Gap(8), s.GapY(4)).Children(func() {
		for i := range len(icons) {
			chip := ui.NewMemo(func() stageChip { return chipOf(i) })
			foreground := func() kit.Color { return chip.Get().foreground }
			ui.Row().Key(i).Style(s.Align(s.Center), s.Gap(4), s.Padding(4, 12, 4, 8), s.Radius(kit.CornerSmall),
				s.Background(func() s.Color { return chip.Get().background.In(k.Theme()) })).
				Label(func() string { return chip.Get().name + ", " + chip.Get().said }).Children(func() {
				kit.Icon(k, func() string { return chip.Get().icon }, 18, foreground, 0)
				kit.Label(k, func() string { return chip.Get().name }, kit.Type(kit.LabelLarge), foreground)
			})
		}
	})
}
