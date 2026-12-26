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

import (
	"reflect"
	"slices"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/core"
	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// taskListing is what the list of tasks shows: the IDs of the tasks in the order of
// the list, how many older ones it leaves out, and the places in line of those that
// wait (see waitingPlaces).
type taskListing struct {
	ids    []int
	cut    int
	places map[int]int
}

// taskListHead is the key of the empty row that the list of tasks begins with (tasksPage), which no task has: the IDs of the tasks are positive.
const taskListHead = -1

// The states of a list of tasks: its tasks, or why it has none.
const (
	tasksListed = iota
	tasksFailed
	tasksLoading
	tasksNone
)

// tasksPage is the list of tasks: what vfox has done and is doing, in every
// environment, the newest first. A row opens its output under it, and the task page
// and the full log open from there. The list is a virtual list, so that only the rows
// on the screen are made, and a row stays while its task changes. The button that
// forgets the finished tasks is in the bar of the page.
func (r *Root) tasksPage(k kit.Ctx) {
	listing := ui.NewMemoFunc(func() taskListing {
		tasks, cut := newestTasks(r.tasks.Get().Tasks)
		// What runs, what waits in the order that it starts in, then what ended, the
		// newest first.
		tasks = core.OrderTasks(tasks, taskStatus)
		ids := make([]int, len(tasks))
		for i, task := range tasks {
			ids[i] = task.ID
		}
		return taskListing{ids: ids, cut: cut, places: waitingPlaces(tasks)}
	}, func(a, b taskListing) bool { return reflect.DeepEqual(a, b) })
	state := ui.NewMemo(func() int {
		st := r.tasks.Get()
		switch {
		case !st.Loaded && st.resource().Phase() == app.Failed:
			return tasksFailed
		case !st.Loaded:
			return tasksLoading
		case len(st.Tasks) == 0:
			return tasksNone
		}
		return tasksListed
	})
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.DynamicOn(state.Get, func(state int) {
			ui.Column().Style(s.Grow(1), s.Shrink(1)).Children(func() {
				switch state {
				case tasksFailed:
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{
							Icon: "error", IsError: true, Title: tr("phoneFailed"),
							Body: noticeText(app.KindOf(r.tasks.Get().Err)),
							Actions: []func(){func() {
								kit.Button(k, func() kit.ButtonSpec {
									return kit.ButtonSpec{ID: "refresh", Kind: kit.TonalButton, Label: tr("actionRefresh"), Icon: "refresh", OnClick: r.service.Refresh}
								})
							}},
						}
					})
				case tasksLoading:
					kit.LoadingMessage(k, "", msg("loading"))
				case tasksNone:
					kit.StatusMessage(k, func() kit.StatusSpec {
						return kit.StatusSpec{Icon: "tasks", Title: tr("phoneNoTasks"), Body: tr("phoneNoTasksNext")}
					})
				default:
					// The note that older tasks are left out grows in as it comes, on a spring.
					kit.Collapsible(k, "taskListCapped", func() bool { return listing.Get().cut > 0 }, func() {
						note := func() string { return tr("phoneTaskListCapped", "count", len(listing.Get().ids)) }
						kit.Label(k, note, kit.Type(kit.BodySmall), k.Colors().OnSurfaceVariant, kit.Lines(2)).Style(s.Margin(0, 16, 8, 16))
					})
					ids := func() []int { return listing.Get().ids }
					// The first row of the list is an empty one, as the desktop's list has its header, and for the same reason: a row that is made as the
					// tasks change above all the rows that glide comes down from above with them, where one made between rows that glide shows at its
					// place and rises (the engine's glideIn), so that a task that is queued at the top would not rise without a row above it.
					rows := ui.NewMemoFunc(func() []int { return append([]int{taskListHead}, listing.Get().ids...) }, slices.Equal[[]int])
					// A task that is queued after the list was shown rises into it; those that were there are in their places. The rows below a
					// row that comes glide down to give way to it, those below a row that goes glide up into its room, and a row that moves in the
					// order, as a task begins or ends, glides to its place (pages.RowGlide), as the rows of the desktop do; a scroll is not glided.
					arrives := newcomers(func() []int { return ui.Untrack(ids) })
					ui.List(rows.Get, func(id int) int { return id }, func(id int, row ui.ListRow) {
						if id == taskListHead {
							// It has no height, and is not in the accessibility tree, which would read a list item with no name.
							row.Element().AccessHidden(true)
							ui.Box().Style(s.Height(0))
							return
						}
						position := func() kit.Position {
							l := listing.Get()
							return kit.PositionOf(slices.Index(l.ids, id), len(l.ids))
						}
						place := ui.NewMemo(func() int { return listing.Get().places[id] })
						r.taskRow(k, id, position, place.Get, arrives(id)).Style(s.Margin(0, 16, 2, 16))
					}).Style(s.Grow(1)).MoveAnimation(pages.RowGlide(k))
				}
			})
		})
	})
}

// newcomers tells of the row of a task, as it is made, whether the task was queued after the list was shown: it is not among those that the list was made with.
// The rows of a virtual list are made as they come into view, so a task that was there, and is scrolled to, is not a newcomer.
func newcomers(ids func() []int) func(id int) bool {
	known := map[int]bool{}
	for _, id := range ids() {
		known[id] = true
	}
	var shown bool
	ui.OnFrame(func(ui.Frame) bool {
		shown = true
		return false
	})
	return func(id int) bool {
		if !shown || known[id] {
			return false
		}
		known[id] = true
		return true
	}
}

// announceTasks shows a snack bar for each task that succeeded, failed or was
// cancelled since the last call, and for each that the list has for the first time and
// has ended already (see taskWatch). The first call for a computer only records the
// statuses. sync calls it each time the window comes up to the service, so the message
// of a task that ends is shown once, on whatever page is shown. The list of the tasks
// and its pages say a success themselves, and a page whose dock shows a failure says
// that one; a failure stays until it is dismissed. Each goes with the computer of its task, as its View shows the tasks of
// the one that the phone has (followComputer). It also says what a plan that the phone applied did once its tasks have
// ended (announcePlans). It does nothing until the tasks of every environment of the computer have loaded.
func (r *Root) announceTasks() {
	st := r.tasks.Peek()
	if !st.Loaded {
		return
	}
	watch := &r.watch
	watch.follow(st.Computer)
	watch.place = r.taskPlace
	page, onPage := r.app.Top()
	onTasks := onPage && showsTasks(page.Kind)
	for _, ended := range watch.observe(st.Tasks) {
		failed := ended.task.Status == remote.TaskFailed
		if failed && r.dockSays(ended.task) || ended.task.Status == remote.TaskSucceeded && onTasks {
			continue
		}
		snack := kit.Snack{Text: ended.text, Action: once("taskView"), OnAction: r.openTasks, Kind: computerKind(st.Computer)}
		if failed {
			snack.Persist, snack.Closable, snack.CloseLabel = true, true, once("actionClose")
		}
		// A computer that lists only its own environment names none in the message, over which the phone may show another one later:
		// it is named before the words then, as what offers to undo something is.
		if r.taskPlace(ended.task) == "" {
			r.offer(app.Place{Computer: st.Computer, Environment: taskEnvironment(ended.task)}, snack)
			continue
		}
		r.env.ShowSnackbar(snack)
	}
	r.announcePlans(st)
}

// taskClearButton forgets the finished tasks of the computer; it is out of use while there is none.
func (r *Root) taskClearButton(k kit.Ctx) {
	// The inventory says whether the computer can take a clearing back, so it is read
	// while the page shows.
	r.src.inventory.use(k, one{})
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID: "clear", Kind: kit.TextButton, Icon: "succeeded", Label: tr("tasksClearFinished"),
			Disabled: finishedTasks(r.tasks.Get().Tasks) == 0,
			OnClick:  r.taskClearFinished,
		}
	})
}

// finishedTasks counts the tasks that have ended, which clearing forgets: one that was cancelled while it ran has once vfox
// has too, which the computer says with its finish.
func finishedTasks(tasks []remote.Task) int {
	n := 0
	for _, task := range tasks {
		if !taskActive(task.Status) && (task.Status != remote.TaskCancelled || task.FinishedAt != "") {
			n++
		}
	}
	return n
}
