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

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// A sync passes by what only hidden pages read, and a view that comes for it then, as
// a dialog that a page opens, has the window sync again: it shows the resource as the
// service has it, and not as a sync last read it for the hidden pages.
func TestAViewThatComesReadsWhatHiddenPagesKeptAgain(t *testing.T) {
	value := 1
	src := newSource(func(one) app.Resource[int] {
		var res app.Resource[int]
		res.Succeed(value)
		return res
	})
	hidden := &pageScope{path: "/hidden"}
	src.shows = func(scope any) bool { return scope != hidden }
	asked := 0
	src.stale = func() { asked++ }
	opened := ui.NewSignal(false)
	var dialog *ui.Store[app.Resource[int]]
	tt := ui.NewTester(func() {
		src.use(kit.Ctx{Scope: hidden}, one{})
		ui.Show(opened.Get, func() { dialog = src.use(kit.Ctx{}, one{}) })
	}, 100, 100)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})

	value = 2
	src.sync()
	if got, _ := src.entries[one{}].store.Peek().Value(); got != 1 || asked != 0 {
		t.Fatalf("a sync read %d of what only a hidden page reads, and asked for %d syncs", got, asked)
	}
	opened.Set(true)
	tt.Frame()
	if asked != 1 {
		t.Fatalf("the view that came asked for %d syncs, want one", asked)
	}
	src.sync()
	if got, _ := dialog.Peek().Value(); got != 2 {
		t.Errorf("the view that came shows %d, want the service's 2", got)
	}
	// A view that comes for what is as the service has it asks for nothing.
	opened.Set(false)
	tt.Frame()
	opened.Set(true)
	tt.Frame()
	if asked != 1 {
		t.Errorf("a view that came for what is up to date asked for %d syncs", asked)
	}
}

// A sync brings the copy of what only hidden pages read up to the service for as long as the resource loads, and passes it by after.
// The copy that was made as the resource began to load says that it loads for as long as the pages stay hidden, which the end of the
// load does not change: the page that it is of is not read again, and what a load makes move goes on moving in a window in which
// nothing else does, asking for a frame in each of its turns and painting nothing (the indicator of a pull of a tab, which spins
// while what the tab shows loads). A read of a resource that loads starts no load, and the sync reads none that has loaded, so that
// the pages that are hidden ask the computer for nothing still.
func TestTheCopyOfAHiddenPageThatSaysThatTheResourceLoadsEndsWithTheLoad(t *testing.T) {
	var service app.Resource[int]
	service.Begin()
	reads := 0
	src := newSource(func(one) app.Resource[int] {
		reads++
		return service
	})
	hidden := &pageScope{path: "/hidden"}
	src.shows = func(scope any) bool { return scope != hidden }
	tt := ui.NewTester(func() { src.use(kit.Ctx{Scope: hidden}, one{}) }, 100, 100)
	t.Cleanup(func() {
		checkReactive(t, tt)
		tt.Close()
	})
	copyOf := func() app.Resource[int] { return src.entries[one{}].store.Peek() }

	src.sync()
	if !copyOf().Loading() {
		t.Fatal("the copy of the page that is hidden does not say that the resource loads, as the service does")
	}
	service.Succeed(1)
	src.sync()
	if got, loaded := copyOf().Value(); copyOf().Loading() || !loaded || got != 1 {
		t.Fatalf("the load ended, and the copy of the page that is hidden says loading %v, loaded %v and %d, want not loading, loaded and 1", copyOf().Loading(), loaded, got)
	}

	// What has loaded is the service's, and the page that is hidden is not read for it.
	service.Succeed(2)
	reads = 0
	src.sync()
	if got, _ := copyOf().Value(); got != 1 || reads != 0 {
		t.Errorf("a sync read what had loaded %d times, and the copy of the page that is hidden holds %d, want none and 1", reads, got)
	}
}
