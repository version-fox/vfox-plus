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
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// The stretch of the list, the indicator and the way back are the system's: mygo draws them where the system has an overscroll
// (Android and iOS), and a window on any other system does not stretch, so that no test of the screens can pull. What a list gives
// the pull is its state: when the indicator spins and when it goes, which these tests step through as mygo does, setting the
// indicator and asking the list for its contents as a pull far enough has it do.

// pulling makes the state of the pull of a list in a window, whose refresh sets busy, as the computer being asked does.
func pulling(t *testing.T) (p *pull, tt *ui.Tester, busy *ui.Signal[bool], refreshes *int) {
	t.Helper()
	root := newRoot(t)
	busy, refreshes = ui.NewSignal(false), new(int)
	tt = newPartTester(t, root, func(kit.Ctx) {
		p = newPull(busy.Get, func() { *refreshes++; busy.Set(true) })
	})
	return p, tt, busy, refreshes
}

// pullFarEnough is what mygo does as a finger pulls the list far enough: in one handler, it sets the indicator, and runs what the
// list gave it. The frame that follows runs it.
func pullFarEnough(p *pull, tt *ui.Tester) {
	p.window.Post(func() {
		p.refreshing.Set(true)
		p.pulled()
	})
	tt.Frame()
}

// The indicator spins while the contents are made, and goes in the frame after they are.
func TestTheIndicatorOfAPullSpinsWhileTheContentsAreMade(t *testing.T) {
	p, tt, busy, refreshes := pulling(t)
	pullFarEnough(p, tt)
	if *refreshes != 1 {
		t.Fatalf("the list was asked %d times, want once", *refreshes)
	}
	tt.Advance(3 * refreshHold)
	if !p.refreshing.Peek() {
		t.Errorf("the indicator went while the contents were still being made")
	}
	busy.Set(false)
	tt.Frame()
	if p.refreshing.Peek() {
		t.Errorf("the indicator spins after the contents were made")
	}
}

// A refresh that is done at once keeps the indicator for a moment, so that it is seen, and no more.
func TestTheIndicatorOfAPullStaysForAMomentWhateverTheListSays(t *testing.T) {
	p, tt, busy, refreshes := pulling(t)
	pullFarEnough(p, tt)
	busy.Set(false)
	tt.Advance(refreshHold - 100*time.Millisecond)
	if !p.refreshing.Peek() {
		t.Errorf("the indicator went %v after the pull, before the moment that it keeps for (%v)", refreshHold-100*time.Millisecond, refreshHold)
	}
	tt.Advance(200 * time.Millisecond)
	if p.refreshing.Peek() {
		t.Errorf("the indicator still spins %v after the pull, once the contents were made", refreshHold+100*time.Millisecond)
	}
	if *refreshes != 1 {
		t.Errorf("the list was asked %d times, want once", *refreshes)
	}
	frames := tt.Stats().Frames
	tt.Advance(3 * time.Second)
	if got := tt.Stats().Frames - frames; got != 0 {
		t.Errorf("%d frames were drawn once the indicator was gone", got)
	}
}

// A pull while the list is being refreshed does not ask for another refresh, and keeps the indicator for the one that runs.
func TestAPullWhileTheListIsRefreshedAsksForNoOther(t *testing.T) {
	p, tt, busy, refreshes := pulling(t)
	busy.Set(true)
	pullFarEnough(p, tt)
	tt.Advance(refreshHold)
	if *refreshes != 0 {
		t.Errorf("the list was asked %d times while it was being refreshed", *refreshes)
	}
	busy.Set(false)
	tt.Advance(100 * time.Millisecond)
	if p.refreshing.Peek() {
		t.Errorf("the indicator spins after the contents were made")
	}
}
