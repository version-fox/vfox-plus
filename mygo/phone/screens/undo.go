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

// What an Undo checks before it writes: it writes back what was there before only while what the action wrote is still
// there, so that a change made since, on the computer or from another device, stays (docs/en/dev/ui-spec.md#undo). It reads
// and writes where the action was done, whatever the phone shows by then, and says of what it leaves as it is what that is.
// The snack bar that offers it stays as the phone shows another environment, and names that of the action then (offer), and
// goes as the phone has another computer, which it cannot be sent to (followComputer). What says that something was left as it is
// stays then, and names the computer that it was on (elsewhere).

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// unchanged reports whether what an action wrote at place is there still, and errUnread where the computer cannot read it.
type unchanged func(ctx context.Context, place app.Place) (bool, error)

// errUnread is that the computer is reading what an Undo checks, or could not read it.
var errUnread = errors.New("what the Undo checks cannot be read")

// undoSubject is what an Undo puts back: what was taken away, which item names, at place, whose environment where names, on the
// computer that the phone paired under the name computer.
type undoSubject struct {
	place                 app.Place
	item, where, computer string
}

// subjectOf is what an Undo puts back of what is taken away now, at the place that the phone shows, which item names. It is called
// on the main thread, as the action is asked for: by the time that the Undo says what it leaves, the phone may show another place.
func (r *Root) subjectOf(item string) undoSubject {
	return r.subjectAt(r.service.Place(), item)
}

// subjectAt is subjectOf at place, one of the computer that the phone has, or of one that it has left, whatever environment it
// shows. It is called on the main thread.
func (r *Root) subjectAt(place app.Place, item string) undoSubject {
	if place.Computer < r.computer {
		// A computer that the phone has left: it and its environments are called what they were when the phone had it
		// (followComputer), and one that the window never showed is called nothing.
		subject := undoSubject{place: place, item: item}
		if left, shown := r.left[place.Computer]; shown {
			subject.computer, subject.where = left.name, cmp.Or(left.known[place.Environment].Name, place.Environment)
		}
		return subject
	}
	listed, _ := r.service.Environments().Value()
	// The computer's own environment is named also where it is all that the computer lists, which the tasks do not name: the phone
	// may show another one by the time that this is said.
	where := cmp.Or(r.taskPlaceIn(once, listed, remote.Task{Environment: place.Environment}), once("environmentLocal"))
	return undoSubject{place: place, item: item, where: where, computer: r.paired}
}

// elsewhere names the environment of subject while the phone shows another place, which a snack bar says before its words
// (kit.Snack.Where): a binding follows the place that the phone shows. Once the phone has the computer of subject no longer, it
// names that computer, and then the environment where that was another than the computer's own: the name of an environment alone
// would be taken for one of the computer that the phone has then.
func (r *Root) elsewhere(subject undoSubject) func() string {
	return func() string {
		switch shown := r.place.Get(); {
		case shown == subject.place:
			return ""
		case shown.Computer == subject.place.Computer:
			return subject.where
		case subject.place.Environment == remote.LocalEnvironment:
			return subject.computer
		}
		return sdkJoin(" · ", subject.computer, subject.where)
	}
}

// elsewhereAt is elsewhere for place, whose environment it is called now, or was last called. It is called on the main thread.
func (r *Root) elsewhereAt(place app.Place) func() string {
	return r.elsewhere(r.subjectAt(place, ""))
}

// onceLeft is elsewhereAt for a snack bar that says that what was asked at place was done: it names nothing while the phone has
// the computer of place, whatever environment it shows. It is called on the main thread.
func (r *Root) onceLeft(place app.Place) func() string {
	where := r.elsewhereAt(place)
	return func() string {
		if r.place.Get().Computer == place.Computer {
			return ""
		}
		return where()
	}
}

// computerItself is the computer that the phone has, as the place of what is asked of it about none of its environments.
func (r *Root) computerItself() app.Place {
	return app.Place{Computer: r.service.Place().Computer, Environment: remote.LocalEnvironment}
}

// placeOf is the place that err, the failure of a request, was about (remote.EnvironmentError): an environment of the computer
// that the request was made to, which the phone may have left by now, that computer's own for a request about none of them. It is
// the zero Place where err says nothing of a place.
func (r *Root) placeOf(err error) app.Place {
	var about *remote.EnvironmentError
	if !errors.As(err, &about) {
		return app.Place{}
	}
	return app.Place{
		Computer:    cmp.Or(about.Computer, r.service.Place().Computer),
		Environment: cmp.Or(about.Environment, remote.LocalEnvironment),
	}
}

// failedIn names the place that err was about while the phone shows another one, which the snack bar that says the failure says
// before its words (kit.Snack.Where); nil where it was about none (placeOf). It is called on the main thread.
func (r *Root) failedIn(err error) func() string {
	if place := r.placeOf(err); place != (app.Place{}) {
		return r.elsewhereAt(place)
	}
	return nil
}

// offer shows sn, the snack bar that offers to undo or cancel what was done at place, or says that it was, or how a task ended
// there, whose environment it names while the phone shows another place. Where the phone has another computer by now it shows
// nothing: what the bar offers could not be sent there. It is called on the main thread.
func (r *Root) offer(place app.Place, sn kit.Snack) {
	if r.service.Place().Computer != place.Computer {
		return
	}
	// The bar goes with the computer (followComputer), and says on its way out what it said before: it is not renamed after it.
	where, said := r.elsewhereAt(place), ""
	sn.Where = func() string {
		if r.place.Get().Computer == place.Computer {
			said = where()
		}
		return said
	}
	sn.Kind = computerKind(place.Computer)
	r.env.ShowSnackbar(sn)
}

// computerKind is the kind of the snack bars that offer something of the computer, to undo or cancel what was done there (offer)
// or to view a task that ended there (announceTasks), which go with it.
func computerKind(computer int) string { return "computer:" + strconv.Itoa(computer) }

// leftComputer is what the window knows of a computer that the phone has left: the name under which the phone paired it, and its
// environments as they were last listed, by ID.
type leftComputer struct {
	name  string
	known map[string]remote.Environment
}

// followComputer takes away what offers something of the computer that the phone has left (computerKind), as it was paired with
// another one or disconnected: an undo or a cancel could not be sent there, and the tasks that would be viewed are another's. What
// an undo could not take back there is no offer, and stays, and what comes of that computer later is still said, under the names
// that it and its environments had (subjectAt). sync calls it, on the main thread.
func (r *Root) followComputer(place app.Place) {
	if place.Computer != r.computer {
		r.env.DismissSnackbars(computerKind(r.computer))
		r.left[r.computer] = leftComputer{name: r.paired, known: r.known}
		r.computer, r.known = place.Computer, map[string]remote.Environment{}
	}
	r.paired = r.status.Peek().Server.Name
}

// undoTask queues undo, which takes back the task with id that was started to take subject away, where it was. A task that failed
// or was stopped changed nothing that undo should write back. undo writes the version that was chosen before the task
// (chosenBefore). Where what it writes was changed since, or the version is to be taken away (overtaken), or, once the task has
// ended, the computer has something else by now, nothing is written, and where that cannot be read, or the computer refuses the
// write, nothing either; the person is told which. A task that has not ended has written nothing yet, and undo runs after it.
func (r *Root) undoTask(ctx context.Context, subject undoSubject, id int, undo remote.TaskRequest, still unchanged) error {
	place := subject.place
	// What the phone has asked for and the computer has not answered may not be in its list of tasks. It is read before the
	// list, which has it once it is answered.
	asked := r.service.Asking(place)
	task, err := r.service.TaskAtAfterTaken(ctx, place, id)
	ended := true
	switch {
	case errors.Is(err, remote.ErrNotFound):
		// The task was cleared from the list, which it left only once it had ended.
		// A newer computer can keep a task's actual taken value for Undo; if that
		// task is no longer available, do not fall back to a possibly stale phone value.
		inventory, readErr := r.service.InventoryAt(ctx, place)
		if readErr != nil {
			return r.unchecked(subject, readErr)
		}
		if inventory.Supports(remote.FeatureTaskTaken) {
			return r.unchecked(subject, errUnread)
		}
	case err != nil:
		return r.unchecked(subject, err)
	case taskActive(task.Status):
		ended = false
	case task.Status != remote.TaskSucceeded:
		return nil
	}
	tasks, err := r.service.TasksAt(ctx, place)
	if err != nil {
		return r.unchecked(subject, err)
	}
	// The computer read what the task took under its locks before it ran. Write that back even where the phone still showed
	// an older version because a terminal changed it before the action. Newer servers explicitly say when the read failed;
	// in that case, do not risk restoring the possibly stale value shown by the phone.
	undo.Version = chosenBefore(undo, place.Environment, task, tasks)
	if task.TakenReady != nil {
		if !*task.TakenReady || task.TakenKnown == nil || !*task.TakenKnown {
			return r.unchecked(subject, errUnread)
		}
		if task.Taken == "" {
			r.sayLeft(subject, once("undoNothingToRestore"))
			return nil
		}
		undo.Version, undo.Unlink = task.Taken, task.TakenUnlink
	}
	same := undo.Version != "" && !overtaken(undo, place.Environment, id, tasks, asked)
	if same && ended {
		if same, err = still(ctx, place); err != nil {
			return r.unchecked(subject, err)
		}
	}
	if !same {
		r.sayLeft(subject, once("undoChangedSince"))
		return nil
	}
	_, err = r.service.UndoTaskAt(ctx, place, undo)
	return r.writeFailed(subject, err)
}

// unchecked says that an Undo of subject wrote nothing, as what it checks could not be read, as where the phone shows another
// computer by now, and returns nil. It returns the error that says that the app went to the background as it is.
func (r *Root) unchecked(subject undoSubject, err error) error {
	if app.KindOf(err) == app.KindCanceled {
		return err
	}
	r.sayLeft(subject, once("undoUnchecked"))
	return nil
}

// writeFailed says why the write of an Undo of subject was not made, in the words of the computer where it refused it and else in
// those of the kind of the failure, and returns nil. It returns as they are no failure, one that says that the app went to the
// background, and one that says that the change was made all the same (app.Unsaved).
func (r *Root) writeFailed(subject undoSubject, err error) error {
	switch {
	case err == nil || app.KindOf(err) == app.KindCanceled || app.Unsaved(err):
		return err
	case errors.Is(err, app.ErrPlaceChanged):
		return r.unchecked(subject, err)
	}
	r.sayLeft(subject, sdkErrorTextBy(once, err))
	return nil
}

// sayLeft says why an Undo leaves subject as it is, with the name of its environment while the phone shows another place. It
// stays until it is dismissed, as what was not taken back would pass for what was. It is called from any goroutine.
func (r *Root) sayLeft(subject undoSubject, reason string) {
	r.later(func() {
		r.env.ShowSnackbar(r.stayingAt(subject, once("undoAbout", "name", subject.item, "reason", reason)))
	})
}

// sayRefusalOf is sayRefusal of what was asked to take back or cancel what was done at subject.place, whose environment it
// names while the phone shows another place. It is called from any goroutine.
func (r *Root) sayRefusalOf(subject undoSubject, err error) error {
	reason, refused := refusalOf(err)
	if !refused {
		return err
	}
	r.later(func() {
		r.env.ShowSnackbar(kit.Snack{Text: reason, Where: r.elsewhere(subject)})
	})
	return nil
}

// stayingAt is staying of text about what was done at subject.place, which it names while the phone shows another place
// (elsewhere).
func (r *Root) stayingAt(subject undoSubject, text string) kit.Snack {
	snack := staying(text)
	snack.Where = r.elsewhere(subject)
	return snack
}

// chosenBefore is the version that undo writes back after action: the one that the page showed, which is undo.Version,
// unless a task that writes the same had not ended when action was made. The person had then chosen what the last of those
// asks for, though the page did not show it yet. It is empty where that one gives the version up. One that failed or was
// stopped chose nothing. An action that is not in the list any more is none, with no time to compare with.
func chosenBefore(undo remote.TaskRequest, environment string, action remote.Task, tasks []remote.Task) string {
	made, err := time.Parse(time.RFC3339, action.CreatedAt)
	if err != nil {
		return undo.Version
	}
	version, last := undo.Version, 0
	for _, task := range tasks {
		if task.ID <= last || task.ID >= action.ID || taskEnvironment(task) != environment ||
			task.Status == remote.TaskFailed || task.Status == remote.TaskCancelled {
			continue
		}
		// The page shows what one did that had ended. The computer says its times to the second.
		if finished, err := time.Parse(time.RFC3339, task.FinishedAt); err == nil && finished.Before(made) {
			continue
		}
		if chosen, same := chooses(task, undo); same {
			version, last = chosen, task.ID
		}
	}
	return version
}

// overtaken reports whether what request writes in environment was written, or is to be, since the task with id was
// started, or the version that it writes is to be taken away: by a task that was started after it and has neither failed nor
// been stopped, by one that takes the version or the plugin away and has not ended, or by one that is asked for and not
// answered. One that waits or runs has written nothing yet that could be read, and one that has succeeded may have put back
// what the action had written.
func overtaken(request remote.TaskRequest, environment string, id int, tasks []remote.Task, asked []remote.TaskRequest) bool {
	concerns := func(task remote.Task) bool {
		_, chosen := chooses(task, request)
		return chosen || takesAway(task, request)
	}
	return slices.ContainsFunc(asked, func(a remote.TaskRequest) bool { return concerns(askedAs(a)) }) ||
		slices.ContainsFunc(tasks, func(task remote.Task) bool {
			if taskEnvironment(task) != environment {
				return false
			}
			if taskActive(task.Status) && takesAway(task, request) {
				return true
			}
			return task.ID > id && (taskActive(task.Status) || task.Status == remote.TaskSucceeded) && concerns(task)
		})
}

// askedAs is the task that the computer makes of request, as far as what it writes and takes away goes.
func askedAs(request remote.TaskRequest) remote.Task {
	task := remote.Task{
		Operation: request.Operation, Sdk: request.Sdk, Version: request.Version, Alias: request.Alias, Path: request.Path,
	}
	switch {
	case request.Operation == remote.RequestInstall && request.Use:
		task.Operation, task.Version = remote.OperationInstallUse, cmp.Or(request.As, request.Version)
	case request.Operation == remote.RequestRemove:
		task.Operation = remote.OperationRemovePlugin
	}
	return task
}

// chooses reports whether task sets what request writes, an alias of a plugin, the global version of one or the version that
// a project asks for, and to which version, which is empty where it gives it up. A computer with an older vfox+ names no
// folder for a task, so that a use in a project counts as one of the global version there.
func chooses(task remote.Task, request remote.TaskRequest) (version string, same bool) {
	if !strings.EqualFold(task.Sdk, request.Sdk) {
		return "", false
	}
	switch request.Operation {
	case remote.RequestAliasSet:
		switch {
		case task.Alias != request.Alias:
		case task.Operation == remote.OperationAliasSet:
			return task.Version, true
		case task.Operation == remote.OperationAliasUnset:
			return "", true
		}
	case remote.RequestUse:
		switch task.Operation {
		case remote.OperationUse:
			return task.Version, task.Path == request.Path
		case remote.OperationUnuse:
			return "", task.Path == request.Path
		case remote.OperationInstallUse:
			return task.Version, request.Path == ""
		}
	}
	return "", false
}

// takesAway reports whether task removes what request writes back: that version, or its plugin.
func takesAway(task remote.Task, request remote.TaskRequest) bool {
	return strings.EqualFold(task.Sdk, request.Sdk) && (task.Operation == remote.OperationRemovePlugin ||
		task.Operation == remote.OperationUninstall && task.Version == request.Version)
}

// undoGroup is the group of the snack bars that offer to undo what was done to one thing of place, such as an alias of a
// plugin: the last of them is the one that stands, as an older one would write back what was there before the one that it
// is of.
func undoGroup(place app.Place, thing ...string) string {
	return "undo:" + strconv.Itoa(place.Computer) + "/" + place.Environment + "/" + strings.Join(thing, "/")
}

// staying is the snack bar of text, which is said already (once), that stays until it is dismissed.
func staying(text string) kit.Snack {
	return kit.Snack{Text: text, Persist: true, Closable: true, CloseLabel: once("actionClose")}
}

// sayNotUndone says, with the message of key, why an Undo of what was done to the computer of place, to none of its environments
// alone, wrote nothing, in a snack bar that what comes after it, such as how a task ended, does not push out, and that names the
// computer once the phone has it no longer. It is called from any goroutine.
func (r *Root) sayNotUndone(place app.Place, key string) {
	r.later(func() {
		computer := r.subjectAt(place, "").computer
		r.env.ShowSnackbar(kit.Snack{Text: once(key), Keep: true, Where: func() string {
			if r.place.Get().Computer == place.Computer {
				return ""
			}
			return computer
		}})
	})
}

// noGlobalVersion is that the plugin name is installed and has no global version, as giving it up left it.
func (r *Root) noGlobalVersion(name string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		inventory, err := r.service.InventoryAt(ctx, place, "installed")
		if err == nil && !readNow(inventory.Vfox, inventory.Installed.Loading, inventory.Installed.Error) {
			err = errUnread
		}
		sdk, installed := sdkFindInstalled(inventory.Installed.Value, name)
		return installed && !sdk.HasCurrent, err
	}
}

// readNow reports whether a section of an inventory that was just read says what it holds: vfox runs, and the section was
// read to its end without an error.
func readNow(status remote.VfoxStatus, loading bool, problem string) bool {
	runs := status.Availability == remote.AvailabilityReady || status.Availability == remote.AvailabilityOutdated
	return runs && !loading && problem == ""
}

// noAlias is that the plugin name has no alias of that name, as removing it left it.
func (r *Root) noAlias(name, alias string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		aliases, err := r.service.AliasesAt(ctx, place, name)
		return !slices.ContainsFunc(aliases, func(a remote.VersionAlias) bool { return a.Alias == alias }), err
	}
}

// noTool is that the project in path asks for no version of sdk in its .vfox.toml, as taking it out left it. A version
// file such as .tool-versions may name it all the same.
func (r *Root) noTool(path, sdk string) unchanged {
	return func(ctx context.Context, place app.Place) (bool, error) {
		list, err := r.service.ProjectsAt(ctx, place)
		project, listed := list.Find(path)
		if err == nil && (!listed || project.Loading || project.Error != "") {
			err = errUnread
		}
		return !slices.ContainsFunc(project.Tools, func(t remote.ProjectTool) bool {
			return !t.Legacy && strings.EqualFold(t.Sdk, sdk)
		}), err
	}
}

// configAt is what the key of the configuration of vfox is set to as the computer reads it anew, at place, empty where it
// is not set, and an error where the computer cannot read the configuration.
func (r *Root) configAt(ctx context.Context, place app.Place, key string) (string, error) {
	inventory, err := r.service.InventoryAt(ctx, place, "config")
	if err == nil && !readNow(inventory.Vfox, inventory.Config.Loading, inventory.Config.Error) {
		err = errUnread
	}
	return sdkConfigValue(inventory, key), err
}
