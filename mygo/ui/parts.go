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
	"slices"
	"strconv"
	"strings"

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
		a.notifyOf(model, a.describeError(err))
	case model.Vfox.Availability() == state.VfoxOutdated:
		a.notifyOf(model, a.T("environmentReadOnly"))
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
// not answer in time is said in words of the application, which it ended, and so is why a group cannot be changed, in the words
// that the other interfaces say it in, and what an undo left as it is, the commands of a plan and the projects of a group. It is the
// main thread's. An error that joins several says each of them, a plugin or a version that vfox does not take in the words that the
// other interfaces say it in, and what no word of the window is for, such as the message of vfox, as it is.
func (a *App) describeError(err error) string {
	var timeout *vfox.TimeoutError
	if errors.As(err, &timeout) {
		return a.T("refusalVfoxTimedOut")
	}
	// An undo that left things as they are says which, and why, in the words of the window and not in those of the state. The list
	// of the tasks is the whole of what is said of a plan: the state joins to it the error of each name that vfox does not take, which
	// the list holds already, and a message that said both would say it twice.
	var skipped *state.UndoSkippedError
	var unknown *state.UndoUnknownError
	var unwritable *state.UndoUnwritableError
	var changed *state.UndoChangedError
	// All are looked for: an undo of a change of a group may leave projects as they are for any of these reasons, or several.
	hasUnknown, hasUnwritable, hasChanged := errors.As(err, &unknown), errors.As(err, &unwritable), errors.As(err, &changed)
	if errors.As(err, &skipped) {
		return a.undoSkippedText(skipped)
	}
	// An error that joins several (errors.Join, as the undo of a change of a group does: the projects that it left as they are, and
	// those for which it could make no command) is said whole: the first that is found for the sake of one kind would hide the
	// rest, and the person would believe that what a project was not put back for was put back.
	parts := joinedErrors(err)
	var refused []*state.UndoRefusedError
	for _, one := range parts {
		var project *state.UndoRefusedError
		if errors.As(one, &project) {
			refused = append(refused, project)
		}
	}
	if hasUnknown || hasUnwritable || hasChanged || len(refused) > 0 || len(parts) > 1 {
		return a.joinedText(parts, unknown, unwritable, changed, refused)
	}
	var invalid *state.InvalidVersionError
	if errors.As(err, &invalid) {
		if text := a.notTakenText(invalid); text != "" {
			return text
		}
	}
	switch {
	case errors.Is(err, state.ErrNoGroup):
		return a.T("refusalNoSuchGroup")
	case errors.Is(err, state.ErrGroupNameTaken):
		return a.T("refusalGroupNameTaken")
	case errors.Is(err, state.ErrGroupNameLong):
		return a.T("refusalGroupNameLong")
	case errors.Is(err, state.ErrGroupNameEmpty):
		return a.T("refusalGroupNameEmpty")
	}
	var failure *vfox.VfoxError
	if errors.As(err, &failure) {
		return failure.Message
	}
	return err.Error()
}

// joinedErrors lists the errors that err is made of: err itself, or, where it joins several (errors.Join), each of those, down to
// the ones that join no more. A single wrapping of one error (fmt.Errorf with %w) is not taken apart: it is one error.
func joinedErrors(err error) []error {
	many, ok := err.(interface{ Unwrap() []error })
	if !ok {
		return []error{err}
	}
	var all []error
	for _, one := range many.Unwrap() {
		all = append(all, joinedErrors(one)...)
	}
	return all
}

// joinedText says what a join of several errors says, each in a line of its own and in the language of the window: first the
// projects that an undo did not put back, which are told apart together (unknown, unwritable and changed, each may be nil, and
// refused), and then each of the others as describeError says it. A line that two errors say, such as a version that two of them
// name, is said once.
func (a *App) joinedText(parts []error, unknown *state.UndoUnknownError, unwritable *state.UndoUnwritableError, changed *state.UndoChangedError, refused []*state.UndoRefusedError) string {
	var lines []string
	if unknown != nil || unwritable != nil || changed != nil || len(refused) > 0 {
		lines = append(lines, a.undoProjectsText(unknown, unwritable, changed, refused))
	}
	for _, one := range parts {
		var ofUnknown *state.UndoUnknownError
		var ofUnwritable *state.UndoUnwritableError
		var ofChanged *state.UndoChangedError
		var ofRefused *state.UndoRefusedError
		// The projects are said already, by what was found for them in the whole.
		if errors.As(one, &ofUnknown) || errors.As(one, &ofUnwritable) || errors.As(one, &ofChanged) || errors.As(one, &ofRefused) {
			continue
		}
		if line := a.describeError(one); !slices.Contains(lines, line) {
			lines = append(lines, line)
		}
	}
	return strings.Join(lines, "\n")
}

// notTakenText says in the words of the window why vfox is not asked for the plugin or the version of problem, as the computer says it
// to the web interface and the phone (refusalInvalidPluginName, refusalInvalidVersion): the plugin is looked at first, so that a name
// with a space is the plugin's fault and not the version's. It is empty where neither is one that vfox does not take, such as for the
// error of a command that was refused for another reason, which the caller says as it is.
func (a *App) notTakenText(problem *state.InvalidVersionError) string {
	switch {
	case !vfox.IsValidPluginName(problem.Sdk):
		return a.T("refusalInvalidPluginName", "name", problem.Sdk)
	case problem.Version != "" && !vfox.IsValidVersion(problem.Version):
		return a.T("refusalInvalidVersion", "version", problem.Version)
	}
	return ""
}

// undoProjectsText says which projects the undo of a change of a group did not put back, and why: those whose version before the
// change was not read, those whose version cannot be written back as it was, those that were changed since, and those for which no
// command is made (refused), each kind in a sentence of its own and the sentences one after the other, as the lines of a message
// (the one that errors.Join makes of several). Each of the first three may be nil. A project that no command puts back is said as the undo of a plan says a command that it left as it is, the
// project for the command and why for the reason, as the web interface says it. The projects are told apart by the folders that
// tell them apart among all that the message names, as the lists of the page tell them: two projects of one name, of whatever
// kinds, are not left as the same "app". Each kind lists the first of its projects and says how many more there are
// (listedProjects).
func (a *App) undoProjectsText(unknown *state.UndoUnknownError, unwritable *state.UndoUnwritableError, changed *state.UndoChangedError, refused []*state.UndoRefusedError) string {
	var folders []string
	if unknown != nil {
		folders = append(folders, unknown.Folders...)
	}
	if unwritable != nil {
		folders = append(folders, unwritable.Folders...)
	}
	if changed != nil {
		folders = append(folders, changed.Folders...)
	}
	for _, one := range refused {
		folders = append(folders, one.Folder)
	}
	names := state.NamesApart(folders)
	var lines []string
	if unknown != nil {
		lines = append(lines, a.T("undoUnknown", "projects", a.listedProjects(names[:len(unknown.Folders)])))
		names = names[len(unknown.Folders):]
	}
	if unwritable != nil {
		lines = append(lines, a.T("undoUnwritable", "projects", a.listedProjects(names[:len(unwritable.Folders)])))
		names = names[len(unwritable.Folders):]
	}
	if changed != nil {
		lines = append(lines, a.T("undoChangedProjects", "projects", a.listedProjects(names[:len(changed.Folders)])))
		names = names[len(changed.Folders):]
	}
	if len(refused) > 0 {
		items := make([]string, len(refused))
		for i, one := range refused {
			items[i] = a.T("planUndoSkip", "line", names[i], "reason", asReason(a.describeError(one.Err)))
		}
		lines = append(lines, a.T("planUndoSkipped", "list", a.listedProjects(items)))
	}
	return strings.Join(lines, "\n")
}

// asReason is a sentence as it stands in a list after what it is the reason of: on one line, as the lines of a message are those of
// its kinds, and without its full stop, as the sentences of a list lose theirs.
func asReason(sentence string) string {
	return strings.TrimRight(strings.Join(strings.Fields(sentence), " "), ".。")
}

// maxSkippedListed is how many of the commands of a plan, or of the projects of a group, that an undo left as they are the message
// lists: the first of them, and the number of the rest. The phone app and the web interface say the same four. The message stays
// until it is closed (mustSee), so that it has to fit a window whatever the plan or the group was: eight commands, each with its
// reason, are taller than the narrowest window at the largest text (892 dp on the phone), and the person acts on the first few and
// on how many there are, which the whole list is not needed for.
const maxSkippedListed = 4

// listedProjects is the first of the projects that the undo of a change of a group left as they are, each as items says it, and,
// where there are more than maxSkippedListed, how many more, as the last item of the list: a group holds as many projects as the
// person put in it.
func (a *App) listedProjects(items []string) string {
	shown := items[:min(len(items), maxSkippedListed)]
	if more := len(items) - len(shown); more > 0 {
		shown = append(slices.Clip(shown), a.T("groupUndoMore", "count", more))
	}
	return strings.Join(shown, a.T("listSeparator"))
}

// undoSkippedText lists the tasks of a plan that its undo did not take back, each with why: what the person has to put right by
// hand. The reason is said in the words of the window, except for the name that vfox does not take, which is vfox's own, and a
// reason that a later state adds, which the state says in its own words. Only the first maxSkippedListed are listed, and the others
// are counted as the last item of the list; the error keeps them all.
func (a *App) undoSkippedText(skipped *state.UndoSkippedError) string {
	listed := skipped.Skipped[:min(len(skipped.Skipped), maxSkippedListed)]
	items := make([]string, 0, len(listed)+1)
	for _, skip := range listed {
		var reason string
		switch {
		case skip.Reason == state.UndoUnknown:
			reason = a.T("planUndoSkipUnknown")
			if skip.Err != nil {
				// Why the read failed, as the state says it (UndoSkip.Message), after the reason of the window.
				reason += ": " + skip.Err.Error()
			}
		case skip.Reason == state.UndoUnwritable:
			reason = a.T("planUndoSkipUnwritable")
		case skip.Reason == state.UndoAmbiguous:
			reason = a.T("planUndoSkipAmbiguous")
		case skip.Reason == state.UndoChanged:
			reason = a.T("planUndoSkipChanged")
		case skip.Reason == state.UndoUnread:
			reason = a.T("planUndoSkipUnread")
		case skip.Reason == state.UndoInUse:
			reason = a.T("planUndoSkipInUse")
		case skip.Err != nil:
			reason = skip.Err.Error()
		default:
			reason = skip.Message()
		}
		items = append(items, a.T("planUndoSkip", "line", skip.Line, "reason", reason))
	}
	if more := len(skipped.Skipped) - len(listed); more > 0 {
		items = append(items, a.T("planUndoSkipMore", "count", more))
	}
	return a.T("planUndoSkipped", "list", strings.Join(items, a.T("listSeparator")))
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
