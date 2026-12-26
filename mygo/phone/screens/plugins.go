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

// The plugin registry, a page above the tabs that the toolchain tab opens: the
// plugins that vfox can add, with the search and the filter over them, the actions
// that add them, and the dialog that adds a plugin from its source. The registry's
// list is in plugins_list.go; the dialog is in plugins_add.go; the rules are in
// plugins_rules.go.

import (
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pluginsState is what the registry keeps while its page shows: the search, the
// filter that is on and how many plugins the list shows.
type pluginsState struct {
	query  *ui.Signal[string]
	filter *ui.Signal[string]
	limit  *ui.Signal[int]
}

// pluginsPage is the page of the plugin registry, which opens searched for the search of the page, if it has one.
func (r *Root) pluginsPage(k kit.Ctx, page app.Page) {
	st := &pluginsState{query: ui.NewSignal(page.Search), filter: ui.NewSignal(pluginFilterAll), limit: ui.NewSignal(availPageSize)}
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		r.pluginsBody(k, st)
	})
}

// pluginsActions returns the actions of the bar of the registry: refreshing it, and
// adding a plugin from its source.
func (r *Root) pluginsActions(k kit.Ctx) []func() {
	env := k.Env
	readOnly := r.readOnly(k)
	return []func(){
		func() {
			kit.IconButton(k, func() kit.IconButtonSpec {
				return kit.IconButtonSpec{
					ID:      "refresh",
					Icon:    "refresh",
					Tooltip: tr("actionRefresh"),
					OnClick: r.service.RefreshRegistry,
				}
			})
		},
		func() {
			// The number of the plugins that are picked rolls as one is picked or put back; with none the label says no number, and is a
			// plain label (kit.ButtonSpec.Count).
			picked := func() int { return len(strings.Fields(r.planPicked.Get())) }
			kit.Button(k, func() kit.ButtonSpec {
				label := tr("planOpen")
				if n := picked(); n > 0 {
					label = tr("planOpenPicked", "count", n)
				}
				return kit.ButtonSpec{
					ID: "plan", Kind: kit.TonalButton, Label: label, Count: picked, Icon: "plan",
					OnClick: func() { r.openPlan(strings.Fields(r.planPicked.Peek())) },
				}
			})
		},
		func() {
			ui.Show(func() bool { return !readOnly() }, func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:    "addFromSource",
						Kind:  kit.TonalButton,
						Label: tr("phoneAddFromSource"),
						Icon:  "add",
						OnClick: func() {
							r.pluginsOpenAdd(env)
						},
					}
				})
			})
		},
	}
}
