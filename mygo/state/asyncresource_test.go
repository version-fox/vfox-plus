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

package state_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// waiting is a loader whose first loads wait until their context is done, as a
// vfox that does not answer does, and whose later ones answer at once.
type waiting struct {
	waits   int32
	calls   atomic.Int32
	running atomic.Int32
	ended   atomic.Int32
	started chan struct{}
}

func newWaiting(waits int32) *waiting {
	return &waiting{waits: waits, started: make(chan struct{}, 16)}
}

func (w *waiting) load(ctx context.Context) (int32, error) {
	call := w.calls.Add(1)
	if call > w.waits {
		return call, nil
	}
	w.running.Add(1)
	defer w.running.Add(-1)
	w.started <- struct{}{}
	select {
	case <-ctx.Done():
		w.ended.Add(1)
		return 0, ctx.Err()
	case <-time.After(10 * time.Second):
		return 0, errors.New("the context was not ended")
	}
}

// start waits for a load to start.
func (w *waiting) start(t *testing.T) {
	t.Helper()
	select {
	case <-w.started:
	case <-time.After(5 * time.Second):
		t.Fatal("no load started")
	}
}

// A load that a newer one replaces has its context ended, and counts for
// nothing: only one waits at a time, however often the resource is loaded.
func TestALoadThatIsReplacedHasItsContextEnded(t *testing.T) {
	loader := newWaiting(3)
	resource := state.NewAsyncResourceContext(loader.load)
	t.Cleanup(resource.Dispose)
	resource.Load()
	loader.start(t)
	resource.Load()
	loader.start(t)
	waitFor(t, "the first load to end", func() bool { return loader.ended.Load() == 1 && loader.running.Load() == 1 })
	resource.Load()
	loader.start(t)
	waitFor(t, "the second load to end", func() bool { return loader.ended.Load() == 2 && loader.running.Load() == 1 })
	<-resource.Load()
	if value, ok := resource.Value(); !ok || value != 4 || resource.Error() != nil || resource.IsLoading() {
		t.Errorf("%d %t %v", value, ok, resource.Error())
	}
	waitFor(t, "every load to end", func() bool { return loader.ended.Load() == 3 && loader.running.Load() == 0 })
}

// Whatever drops a load ends its context: a value set, a reset and the end of the
// resource.
func TestALoadThatIsDroppedHasItsContextEnded(t *testing.T) {
	for name, drop := range map[string]func(*state.AsyncResource[int32]){
		"SetValue": func(r *state.AsyncResource[int32]) { r.SetValue(7) },
		"Reset":    func(r *state.AsyncResource[int32]) { r.Reset() },
		"Dispose":  func(r *state.AsyncResource[int32]) { r.Dispose() },
	} {
		t.Run(name, func(t *testing.T) {
			loader := newWaiting(1)
			resource := state.NewAsyncResourceContext(loader.load)
			done := resource.Load()
			loader.start(t)
			drop(resource)
			select {
			case <-done:
			case <-time.After(5 * time.Second):
				t.Fatal("the load did not end")
			}
			if loader.ended.Load() != 1 || resource.IsLoading() {
				t.Errorf("ended %d, loading %t", loader.ended.Load(), resource.IsLoading())
			}
			if value, _ := resource.Value(); name == "SetValue" && value != 7 {
				t.Errorf("%d", value)
			}
			resource.Dispose()
		})
	}
}

// A loader without a context loads as before.
func TestALoaderWithoutAContextLoads(t *testing.T) {
	calls := 0
	resource := state.NewAsyncResource(func() (int, error) { calls++; return calls, nil })
	t.Cleanup(resource.Dispose)
	<-resource.Load()
	<-resource.Load()
	if value, ok := resource.Value(); !ok || value != 2 {
		t.Errorf("%d %t", value, ok)
	}
}

// Who waits for a load that a newer one replaces waits for the newer one: the value that is read then is never that of
// the load before.
func TestALoadThatIsReplacedIsAnsweredByTheNewerOne(t *testing.T) {
	gates := [3]chan struct{}{make(chan struct{}), make(chan struct{}), make(chan struct{})}
	returned := make(chan struct{}, 3)
	var calls atomic.Int32
	resource := state.NewAsyncResource(func() (int32, error) {
		call := calls.Add(1)
		defer func() { returned <- struct{}{} }()
		<-gates[call-1]
		return call, nil
	})
	t.Cleanup(resource.Dispose)
	close(gates[0])
	<-resource.Load()
	<-returned
	replaced := resource.Load()
	waitFor(t, "the second load to start", func() bool { return calls.Load() == 2 })
	resource.Load()
	waitFor(t, "the third load to start", func() bool { return calls.Load() == 3 })
	close(gates[1])
	<-returned
	select {
	case <-replaced:
		value, _ := resource.Value()
		t.Fatalf("the replaced load is answered before the newer one is, with %d", value)
	case <-time.After(100 * time.Millisecond):
	}
	close(gates[2])
	select {
	case <-replaced:
	case <-time.After(5 * time.Second):
		t.Fatal("the replaced load is never answered")
	}
	if value, _ := resource.Value(); value != 3 {
		t.Errorf("got %d", value)
	}
}
