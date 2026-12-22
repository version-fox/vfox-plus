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

import (
	"errors"
	"strconv"

	s "github.com/egoist/mygo/style"
	mui "github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/state"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// errorView explains an error in the middle of the space, with a button that
// tries again. It follows the title and the error, which it reads in a binding.
func (a *App) errorView(k kit.Ctx, title func() string, err func() error, retry func()) {
	var actions []func()
	if retry != nil {
		actions = append(actions, func() {
			kit.Button(k, func() kit.ButtonSpec {
				return kit.ButtonSpec{ID: "retry", Kind: kit.TonalButton, Icon: "retry", Label: a.T("actionRetry"), OnClick: retry}
			})
		})
	}
	kit.StatusMessage(k, func() kit.StatusSpec {
		body := ""
		if failure := err(); failure != nil {
			body = a.describeError(failure)
		}
		return kit.StatusSpec{
			Icon: "error", Shape: shapes.ShapeSoftBurst, IsError: true, Title: title(), Body: body, Actions: actions,
		}
	})
}

// loadingView shows that something is loading, in the middle of the space, with label, or a
// generic one where label says nothing.
func (a *App) loadingView(k kit.Ctx, label func() string) {
	// Where nothing is said, what loads is a list: its rows are drawn as blocks over a progress that has no end.
	mui.Show(func() bool { return label() == "" }, func() {
		kit.LoadingRows(k, func() string { return a.T("loading") })
	}, func() {
		kit.LoadingMessage(k, label, label)
	})
}

// loadingOrError shows the error when there is one, and else that something is
// loading.
func (a *App) loadingOrError(k kit.Ctx, title func() string, err func() error, retry func()) {
	mui.Show(func() bool { return err() != nil }, func() {
		a.errorView(k, title, err, retry)
	}, func() {
		a.loadingView(k, func() string { return "" })
	})
}

// refreshButton is the icon button that loads a resource again, which is disabled, and shows a loading indicator, while
// loading says that it loads.
func (a *App) refreshButton(k kit.Ctx, id string, loading func() bool, refresh func()) mui.Element {
	return kit.IconButton(k, func() kit.IconButtonSpec {
		spec := kit.IconButtonSpec{ID: id, Icon: "refresh", Tooltip: a.T("actionRefresh"), Disabled: loading(), OnClick: refresh}
		if spec.Disabled {
			spec.Busy = a.T("loading")
		}
		return spec
	})
}

// listWidth is the width of a List of mygo, which its rows take as their own (wide). mygo measures a row of a List at the
// width that what the row holds fits in, and places the row after it by that height, where it lays the row out as wide as
// the list: a row whose text breaks inside a word, as a long version name in large text or a line of the output of a task,
// was measured with a line fewer than it has, and the row after it was drawn over its last line; a row narrower than the
// list, with lines more, which left a gap under it. A row as wide as the list is measured as it is laid out.
type listWidth struct{ size mui.Reader[mui.Size] }

// sized has the rows follow the width of list. The list makes its rows as it lays them out, after the view that makes it.
func (w *listWidth) sized(list interface{ Size() mui.Reader[mui.Size] }) { w.size = list.Size() }

// wide holds what content makes in a row of the list, in a column as wide as the list once the list is laid out.
func (w *listWidth) wide(content func()) {
	mui.Column().Style(s.Width(func() s.Length {
		if w.size != nil {
			if width := w.size.Get().Width; width > 0 {
				return s.Px(width)
			}
		}
		return s.Auto
	})).Children(content)
}

// avatar is the avatar of a plugin in a list.
func avatar(k kit.Ctx, name string, size float32) {
	kit.Avatar(k, kit.AvatarSpec{Name: name, Size: size})
}

// projectTile is the tile of a project: the first letters of its name
// (core.ProjectMonogram) on a rounded square, in one of the colour pairs of the
// avatars, which tells projects apart from one another and from plugins.
func projectTile(k kit.Ctx, name string, size float32) {
	projectTileMarked(k, name, size, kit.SeverityNone, kit.Color{})
}

// projectTileMarked is projectTile with the badge of a severity, in a ring of the colour that the tile stands on.
func projectTileMarked(k kit.Ctx, name string, size float32, status kit.Severity, ground kit.Color) {
	background, foreground := kit.AvatarColors(name)
	tile := mui.Box().Style(s.Width(size), s.Height(size), s.NoShrink(true), s.Radius(size*0.3), k.Background(background),
		s.Align(s.Center), s.Justify(s.Center))
	kit.Badge(k, tile, status, size, ground)
	tile.Children(func() {
		style := kit.Emph(kit.TitleMedium).WithSize(kit.ScaleSize(size * 0.36)).WithWeight(700)
		kit.Line(k, core.ProjectMonogram(name), style, foreground, kit.InitialText())
	})
}

// run queues a command in the environment that the pages show, or tells the user
// why it cannot be queued: it cannot be built, or vfox there is only read.
func (a *App) run(command vfox.VfoxCommand, err error) {
	a.runIn(a.model(), command, err)
}

// runIn is run in the environment of model.
func (a *App) runIn(model *state.EnvModel, command vfox.VfoxCommand, err error) bool {
	_, queued := a.queueTask(model, command, err)
	return queued
}

// snackTask is the kind of the snack bars that say how a task ended.
const snackTask = "task"

// queueTask is runIn, and returns the task that it queued.
func (a *App) queueTask(model *state.EnvModel, command vfox.VfoxCommand, err error) (*state.VfoxTask, bool) {
	switch {
	case err != nil:
		a.notify(a.describeError(err))
	case model.Vfox.Availability() == state.VfoxOutdated:
		a.notify(a.T("environmentReadOnly"))
	default:
		return model.Run(command), true
	}
	return nil, false
}

// queueIn is runIn in the environment of model, for a command and the error of making it.
func (a *App) queueIn(model *state.EnvModel) func(command vfox.VfoxCommand, err error) bool {
	return func(command vfox.VfoxCommand, err error) bool { return a.runIn(model, command, err) }
}

// describeError is the message of an error that the user can read, in the language of the window: a query that vfox did
// not answer in time is said in words of the application, which it ended. It is the main thread's.
func (a *App) describeError(err error) string {
	var timeout *vfox.TimeoutError
	if errors.As(err, &timeout) {
		return a.T("refusalVfoxTimedOut")
	}
	var failure *vfox.VfoxError
	if errors.As(err, &failure) {
		return failure.Message
	}
	return err.Error()
}

// errorText is the message of err, empty for none: what a binding compares.
func (a *App) errorText(err error) string {
	if err == nil {
		return ""
	}
	return a.describeError(err)
}

// itoa formats a number.
func itoa(value int) string { return strconv.Itoa(value) }

// orQuestionMark is the text of a value that may be unknown.
func orQuestionMark(text string, known bool) string {
	if known {
		return text
	}
	return "?"
}

// icon is the leading icon of an item of a list, in the colour of the content of the item.
func icon(k kit.Ctx, name string) func(func() kit.Color) {
	return func(foreground func() kit.Color) { kit.Icon(k, name, 24, foreground, 0) }
}

// blank is the leading space of an item that has no icon, which aligns its text
// with the others.
func blank(k kit.Ctx) func(func() kit.Color) {
	return func(func() kit.Color) { kit.Gap(k, 24, 0) }
}

// scaled is a width in dp that follows the text scale of the system: what holds text is as wide as the text that it
// holds. A binding follows it.
func scaled(k kit.Ctx, width float32) float32 { return width * k.TextScale() }
