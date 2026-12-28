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

package kit

// The dock of the work that runs: a bar at the bottom of the pages that says what
// runs wherever the person is, and opens the list of tasks
// (docs/en/dev/design-system.md#task-dock).

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// dockScope is the scope of the nodes of the task dock, which the census takes as fixed at the foot of the page.
const dockScope = "task-dock"

// DockSpec describes the task dock.
type DockSpec struct {
	// ID names the dock for the automation of the end-to-end tests (Element.Key), as it is made.
	ID string
	// Failed marks a task that failed, with an error icon in place of the loading
	// indicator.
	Failed bool
	// Title names the task, and Detail says how it stands.
	Title, Detail string
	// Progress is how far the task has come, from 0 to 1; negative for a task that
	// does not say.
	Progress float64
	// Actions build the buttons at the end, once, as the dock is made.
	Actions []func()
	// OnClick opens the list of tasks.
	OnClick func()
}

// DockValue is what TaskDock takes: a DockSpec, which it reads once, or a function giving one, which it follows.
type DockValue interface {
	DockSpec | func() DockSpec
}

// DockScope is what holds the card of a dock that a page draws itself, as pages.TaskDock does with parts of its own (the mark, the stages and the wave of a
// task): what build makes is in the scope of the task dock, which the census takes as fixed at the foot of the page, in the room that the page does not have.
// TaskDock is made in one, too.
func DockScope(k Ctx, build func()) ui.Element {
	holder := ui.Column()
	paints(k, holder, k.scope(holder, scopeOf{name: dockScope}), nil, nil)
	return holder.Children(build)
}

// TaskDock is the dock of the work that runs.
func TaskDock[D DockValue](k Ctx, spec D) ui.Element {
	d := follow[DockSpec](spec)
	first := peek(d)
	cs := k.Colors()
	name := func() string {
		spec := d()
		if spec.Detail != "" {
			return spec.Title + ", " + spec.Detail
		}
		return spec.Title
	}
	// What the dock holds is in its scope, the card too.
	return DockScope(k, func() {
		Card(k, func() CardSpec {
			return CardSpec{
				ID: first.ID, Color: cs.SurfaceContainerHigh, Radius: CornerLargeInc, Content: cs.OnSurface, Name: name(),
				OnClick: peek(d).OnClick,
				Children: func() {
					ui.Column().Style(s.Padding(8, 8, 8, 16), s.Gap(4)).Children(func() {
						ui.Row().Style(s.Wrap(true), s.Gap(12), s.GapY(4), s.Align(s.Center)).Children(func() {
							ui.Show(func() bool { return d().Failed }, func() {
								Icon(k, "error", 24, cs.Error, 1)
							}, func() {
								LoadingIndicator(k, func() LoadingSpec { return LoadingSpec{ID: "dock-busy", Size: 32, Label: d().Title} })
							})
							// The text keeps a room to be read in, and the buttons go under it
							// where both do not fit.
							ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(func() float32 { return 200 * k.TextScale() }), s.MinWidth(0)).Children(func() {
								Label(k, func() string { return d().Title }, Type(TitleSmall), cs.OnSurface, Lines(3), Breakable())
								ui.Show(func() bool { return d().Detail != "" }, func() {
									ui.DynamicOn(func() bool { return d().Failed }, func(failed bool) {
										color, options := cs.OnSurfaceVariant, []LabelOption{Lines(2), Breakable()}
										if failed {
											// The list of the tasks has the message of a failure in full.
											color, options = cs.Error, append(options, Excerpt())
										}
										Label(k, func() string { return d().Detail }, Type(BodySmall), color, options...)
									})
								})
							})
							ui.Row().Style(s.Gap(4), s.Align(s.Center)).Children(func() {
								for _, action := range first.Actions {
									action()
								}
							})
						})
						ui.Show(func() bool { spec := d(); return !spec.Failed && spec.Progress >= 0 }, func() {
							WavyProgress(k, func() WavySpec { return WavySpec{ID: "dock-progress", Value: d().Progress, Label: d().Title} })
						})
					})
				},
			}
		})
	})
}
