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

// The helpers that the toolchain tab and the pages of the plugins share, and that
// the other screens use as well: the states of the inventory, the requests that
// change the computer, and the texts of the plugins and of their errors.

import (
	"context"
	"errors"
	"net/url"
	"reflect"
	"slices"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// sdkPageSize is how many rows of a long list the screen builds at first: the
// plugins, the versions, the variables and the aliases. The rest come with a button
// that shows more, so that the screen holds no more than a page of them.
const sdkPageSize = 50

// sdkChinese reports whether the interface is in Chinese, which picks the texts of
// the plugins (remote.Text) in the language of the interface, and follows the language
// (speaking).
func sdkChinese() bool {
	return speaking() == i18n.Chinese
}

// sdkText is the text of a plugin's message in the language of the interface.
func sdkText(text remote.Text) string {
	return text.In(sdkChinese())
}

// sdkJoin joins the texts that are not empty with sep, as the web interface does
// for its lines of details.
func sdkJoin(sep string, texts ...string) string {
	kept := make([]string, 0, len(texts))
	for _, text := range texts {
		if text != "" {
			kept = append(kept, text)
		}
	}
	return strings.Join(kept, sep)
}

// sdkFindInstalled returns the plugin called name among the installed ones, and
// false when there is none.
func sdkFindInstalled(installed []remote.InstalledSdk, name string) (remote.InstalledSdk, bool) {
	for _, sdk := range installed {
		if sdk.Name == name {
			return sdk, true
		}
	}
	return remote.InstalledSdk{}, false
}

// sdkConfigValue returns the value of a key of the vfox configuration, or "" when
// the key is not set, or when the configuration has not loaded.
func sdkConfigValue(inv remote.Inventory, key string) string {
	for _, entry := range inv.Config.Value {
		if entry.Key == key {
			return entry.Value
		}
	}
	return ""
}

// sdkPartsLine is the line that tells where an installed version comes from: the
// name of its source, then its flavours, separated as the web interface writes them.
func sdkPartsLine(parts remote.VersionParts, chinese bool) string {
	var names []string
	if parts.Source != nil {
		names = append(names, parts.Source.Name.In(chinese))
	}
	names = append(names, parts.Flavors...)
	return sdkJoin(" · ", names...)
}

// sdkAliasesOf names the aliases that stand for a version of the plugin name, each
// once: those of the version's marks, and those of the plugin's aliases whose target
// is name@version, which vfox writes, or the version itself.
func sdkAliasesOf(marks remote.VersionMarks, aliases []remote.VersionAlias, name, version string) []string {
	named := slices.Clone(marks.Aliases)
	for _, alias := range aliases {
		if alias.Sdk == name && (alias.Target == name+"@"+version || alias.Target == version) && !slices.Contains(named, alias.Alias) {
			named = append(named, alias.Alias)
		}
	}
	return named
}

// sdkWebAddress returns the address when it is an absolute http or https address,
// and false for anything else. A plugin names its homepage and its documents in its
// own metadata, so an address of another scheme, such as file: or javascript:, must
// not open (the web interface checks the same, in links.ts).
func sdkWebAddress(raw string) (string, bool) {
	address, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (address.Scheme != "http" && address.Scheme != "https") || address.Host == "" {
		return "", false
	}
	return address.String(), true
}

// sdkErrorText says why a load or a change failed: the answer of the computer when
// it gave one, and otherwise what kind of failure it was, in the words of the app. A
// refusal with a code that the app has words for is said in the language of the app,
// with the values that the computer names; any other answer is said with the message
// that the computer wrote, in English, as the answer of an older or a newer computer is.
func sdkErrorText(err error) string { return sdkErrorTextBy(tr, err) }

// sdkErrorTextBy is sdkErrorText said with say.
func sdkErrorTextBy(say sayer, err error) string {
	var api *remote.APIError
	if errors.As(err, &api) {
		if key, args, said := i18n.RefusalMessage(api.Code, api.Params); said {
			return say(key, args...)
		}
		if api.Message != "" {
			return api.Message
		}
	}
	if text := noticeTextBy(say, app.KindOf(err)); text != "" {
		return text
	}
	return say("phoneErrOther")
}

// The states of the inventory as a tab of an SDK screen shows it.
const (
	inventoryReady = iota
	inventoryFailed
	inventoryLoading
	inventoryBroken
)

// inventoryState is what a tab shows of the inventory (see sdkInventory).
func inventoryState(res app.Resource[remote.Inventory]) int {
	inv, loaded := res.Value()
	switch {
	case !loaded && res.Err() != nil:
		return inventoryFailed
	case !loaded:
		return inventoryLoading
	case len(inv.Installed.Value) == 0 && inv.Installed.Loading:
		return inventoryLoading
	case len(inv.Installed.Value) == 0 && inv.Installed.Error != "":
		return inventoryBroken
	}
	return inventoryReady
}

// sdkInventory makes what a tab of an SDK screen shows of the inventory, which res
// gives, and calls build with a function that gives the inventory, once it has
// something to show. Until the computer has answered, the tab shows a spinner; when the
// computer could not answer, it shows why, with a button that asks again. The installed
// plugins are a section of the inventory that loads on its own, and it is shown the same
// way while it loads or fails and has no plugin yet. What build makes, it binds.
func (r *Root) sdkInventory(k kit.Ctx, res func() app.Resource[remote.Inventory], build func(inv func() remote.Inventory)) {
	inventory := ui.NewMemoFunc(func() remote.Inventory {
		inv, _ := res().Value()
		return inv
	}, func(a, b remote.Inventory) bool { return reflect.DeepEqual(a, b) })
	ui.DynamicOn(func() int { return inventoryState(res()) }, func(state int) {
		switch state {
		case inventoryFailed:
			r.sdkFailed(k, func() string { return sdkErrorText(res().Err()) })
		case inventoryLoading:
			sdkLoading(k)
		case inventoryBroken:
			r.sdkFailed(k, func() string { return inventory.Get().Installed.Error })
		default:
			build(inventory.Get)
		}
	})
}

// sdkLoading is the spinner of a tab whose data is on its way.
func sdkLoading(k kit.Ctx) {
	kit.LoadingMessage(k, msg("loading"), msg("loading"))
}

// sdkFailed is the failure of a tab: the reason, which it follows, and a button that
// asks the computer again, which marks every resource out of date.
func (r *Root) sdkFailed(k kit.Ctx, reason func() string) {
	kit.StatusMessage(k, func() kit.StatusSpec {
		return kit.StatusSpec{
			Icon:    "error",
			IsError: true,
			Title:   tr("phoneFailed"),
			Body:    reason(),
			Actions: []func(){func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:      "sdkRetry",
						Kind:    kit.TonalButton,
						Label:   tr("actionRetry"),
						OnClick: r.service.Refresh,
					}
				})
			}},
		}
	})
}

// sdkShowMore is the button that shows the next rows of a long list: at most
// sdkPageSize of the remaining ones, which it names. limit is how many rows the list
// shows; the caller shows the button only while some rows are left, which remaining
// counts. id identifies the button among the others of its parent.
func sdkShowMore(k kit.Ctx, id string, remaining func() int, limit *ui.Signal[int]) {
	// The number rolls as the list is shown further, or the search or the filter changes what it lists.
	next := func() int { return min(remaining(), sdkPageSize) }
	kit.Button(k, func() kit.ButtonSpec {
		return kit.ButtonSpec{
			ID:      id,
			Kind:    kit.TextButton,
			Label:   tr("phoneShowMore", "count", next()),
			Count:   next,
			OnClick: func() { limit.Set(limit.Peek() + sdkPageSize) },
		}
	})
}

// runTask queues a task on the computer, in the background. The dock at the bottom of
// the page shows how it goes.
func (r *Root) runTask(request remote.TaskRequest) {
	r.startTask(request, "")
}

// queueTask is runTask for a page without the dock, which says that the task waits
// for its turn.
func (r *Root) queueTask(request remote.TaskRequest) {
	r.startTask(request, "phoneStatusQueued")
}

// startTask queues a task on the computer, in the background, and says done when it
// is queued, unless done is "". A task that the computer refuses says why. It goes to the
// environment that the phone shows when it is started, which is where the person
// pressed the button, and not to one that the person switched to while the call waited
// for its turn: that makes no request, and says so.
func (r *Root) startTask(request remote.TaskRequest, done string) {
	place := r.service.Place()
	r.Do(func(ctx context.Context) error {
		_, err := r.service.StartTaskAt(ctx, place, request)
		if err == nil && done != "" {
			r.confirm(place, once(done))
		}
		return r.sayRefusal(err)
	}, "")
}

// activeTaskOf is the task of the environment shown that runs or waits for one of operations on the plugin sdk, or on any
// plugin where sdk is "", and false where there is none. A binding that calls it follows the tasks.
func (r *Root) activeTaskOf(sdk string, operations ...string) (remote.Task, bool) {
	environment := r.place.Get().Environment
	tasks := r.tasks.Get().Tasks
	i := slices.IndexFunc(tasks, func(task remote.Task) bool {
		return taskActive(task.Status) && taskEnvironment(task) == environment && slices.Contains(operations, task.Operation) &&
			(sdk == "" || task.Sdk == sdk)
	})
	if i < 0 {
		return remote.Task{}, false
	}
	return tasks[i], true
}

// whileTask shows, in place of what idle builds, a spinner for as long as the task that find gives runs or waits.
func whileTask(k kit.Ctx, id string, find func() (remote.Task, bool), idle func()) {
	ui.DynamicOn(func() bool { _, busy := find(); return busy }, func(busy bool) {
		if !busy {
			idle()
			return
		}
		kit.LoadingIndicator(k, func() kit.LoadingSpec {
			task, _ := find()
			return kit.LoadingSpec{ID: id, Size: 40, Label: taskTitle(task) + ", " + taskStateText(task)}
		})
	})
}

// supports returns whether the computer has feature (remote.Inventory.Supports), which a binding follows.
func (r *Root) supports(k kit.Ctx, feature string) func() bool {
	inventory := r.src.inventory.use(k, one{})
	return func() bool {
		inv, _ := inventory.Get().Value()
		return inv.Supports(feature)
	}
}

// queueUndoable queues request in the background, and once the computer has taken it, says done with an Undo, which queues
// undo, in the place that request was made for: an action that is easy to take back is done at once, and offered back
// rather than asked about first. still says whether what request wrote is there still, which the Undo asks before it
// writes (undoTask). done is said already (once), and item names what request takes away, for what is said where the Undo
// leaves it. thing names what request changes, such as an alias of a plugin: the Undo of the next change of it takes the
// place of this one (see undoGroup).
func (r *Root) queueUndoable(request, undo remote.TaskRequest, still unchanged, done, item string, thing ...string) {
	subject := r.subjectOf(item)
	place := subject.place
	r.Do(func(ctx context.Context) error {
		task, err := r.service.StartTaskAt(ctx, place, request)
		if err != nil {
			return r.sayRefusal(err)
		}
		r.later(func() {
			r.offer(place, kit.Snack{Text: done, Action: once("actionUndo"), Group: undoGroup(place, thing...), OnAction: func() {
				r.service.DoUndo(func(ctx context.Context) error { return r.undoTask(ctx, subject, task.ID, undo, still) })
			}})
		})
		return nil
	}, "")
}

// sayRefusal says why the computer refused a request, which it answers with 400, in
// its words, which the words of the app's notices would not say, and returns nil; it
// returns any other error as it is.
func (r *Root) sayRefusal(err error) error {
	if reason, refused := refusalOf(err); refused {
		r.sayAt(r.placeOf(err), reason)
		return nil
	}
	return err
}

// sdkPutConfig sets a key of the vfox configuration. The inventory that shows the
// configuration is marked out of date by the change itself, so nothing else is shown.
func (r *Root) sdkPutConfig(key, value string) {
	r.Do(func(ctx context.Context) error {
		return r.service.PutConfig(ctx, key, value)
	}, "")
}

// sdkDefaultVersion is the version that a new alias names: the version in use, or
// else the first installed one, as the web interface chooses it. It is empty when no
// version is installed.
func (r *Root) sdkDefaultVersion(name string) string {
	inv, _ := r.service.Inventory().Value()
	sdk, ok := sdkFindInstalled(inv.Installed.Value, name)
	switch {
	case ok && sdk.HasCurrent:
		return sdk.Current
	case ok && len(sdk.Versions) > 0:
		return sdk.Versions[0]
	}
	return ""
}

// sdkOpenLink opens a link that a plugin names, in the browser, with the context of
// the window. A link that is not http or https is refused with a notice, as on the
// web. It is called from a click.
func (r *Root) sdkOpenLink(c *ui.Context, raw string) {
	address, ok := sdkWebAddress(raw)
	if !ok {
		r.env.ShowSnackbar(kit.Snack{Text: once("openLinkRefused")})
		return
	}
	c.OpenURL(address)
}
