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

// The pull to refresh of a list (docs/en/dev/design-system.md#phone-app): a finger pulls the content of a list past its top, which
// stretches on a spring and shows the indicator of the system, and a pull far enough lets the list refresh and springs back as the
// finger lifts, the indicator spinning until what it refreshes is done. mygo draws the stretch, the indicator and the return (they
// are the system's, and move only as the finger or the spring does: nothing is drawn at rest); the list gives it what it refreshes
// and when that is done. It works on the scroll container that holds the content, and on no box around it: mygo takes the pan of the
// innermost one.

import (
	"time"

	"github.com/egoist/mygo/ui"
)

// refreshHold is the least time that the indicator spins for, so that a refresh that is done at once does not take it away in the
// frame that it came in.
const refreshHold = 600 * time.Millisecond

// pull is the state of the pull to refresh of one list: whether the indicator spins, and what lets it go.
type pull struct {
	window *ui.Context
	// refreshing is the indicator, which mygo sets as a pull is far enough, and which goes once the refresh is done. held is false for
	// the moment that the indicator keeps after a pull, whatever busy says.
	refreshing, held *ui.Signal[bool]
	busy             func() bool
	refresh          func()
}

// newPull makes the state of the pull of a list whose contents refresh asks for, and busy says are being made: the indicator spins
// while they are, and for refreshHold at least. It is made as the view of the list is, and goes with it.
func newPull(busy func() bool, refresh func()) *pull {
	p := &pull{window: ui.Current(), refreshing: ui.NewSignal(false), held: ui.NewSignal(true), busy: busy, refresh: refresh}
	ui.Watch(func() bool { return p.refreshing.Get() && p.held.Get() && !p.busy() }, func(done, _ bool) {
		if done {
			p.refreshing.Set(false)
		}
	})
	return p
}

// pulled is what a pull that is far enough does, as mygo has set the indicator: the indicator keeps for a moment, and the list is
// asked to refresh, unless it is being refreshed.
func (p *pull) pulled() {
	p.held.Set(false)
	p.window.After(refreshHold, func() { p.held.Set(true) })
	if !ui.Untrack(p.busy) {
		p.refresh()
	}
}

// pullsMade is told of each pull as its list is made. A window of a test has no overscroll to pull a list with (refresh_test.go), so the
// tests of the tabs take the pulls that the tabs made from it, and have each do what a pull far enough does. It is nil in the application.
var pullsMade func(p *pull)

// refreshable lets a finger pull the scroll container down to refresh what it lists, and returns it. refresh asks for the new
// contents, which busy says are being made. The container takes the pull where its content fits too (ui.Element.AlwaysBounce).
func refreshable(scroll ui.Element, busy func() bool, refresh func()) ui.Element {
	p := newPull(busy, refresh)
	if pullsMade != nil {
		pullsMade(p)
	}
	return scroll.AlwaysBounce().PullToRefresh(p.refreshing, p.pulled)
}
