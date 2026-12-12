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

package state

import (
	"context"
	"sync"
	"time"
)

// AsyncResource is a value that is loaded asynchronously and can be reloaded.
//
// While a reload is in flight the previous Value stays available, so the
// user interface can keep showing stale data with a progress indicator
// instead of flashing an empty state. When loads overlap, only the latest
// one wins, and the context of a loader that takes one is done once its load is
// replaced or dropped (see NewAsyncResourceContext).
type AsyncResource[T any] struct {
	Notifier
	mu         sync.Mutex
	loader     func(ctx context.Context) (T, error)
	value      T
	loaded     bool
	err        error
	failed     time.Time
	settled    time.Time
	loading    bool
	generation uint64
	// answered is closed once the load in flight, or what takes its place, has an
	// answer; nil while none is in flight.
	answered chan struct{}
	// cancel ends the context of the load in flight, nil without one.
	cancel context.CancelFunc
}

// NewAsyncResource creates a resource that loads with loader.
func NewAsyncResource[T any](loader func() (T, error)) *AsyncResource[T] {
	return NewAsyncResourceContext(func(context.Context) (T, error) { return loader() })
}

// NewAsyncResourceContext creates a resource that loads with loader, whose
// context is done once nobody waits for what it loads: when a newer load replaces
// it, and when SetValue, Reset or Dispose drop it. A loader that asks vfox ends
// its query then (see vfox.Client.WithContext), instead of running beside the
// load that replaced it.
func NewAsyncResourceContext[T any](loader func(ctx context.Context) (T, error)) *AsyncResource[T] {
	return &AsyncResource[T]{loader: loader}
}

// Value returns the last successfully loaded value.
func (r *AsyncResource[T]) Value() (T, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.value, r.loaded
}

// HasValue reports whether a value was loaded at least once.
func (r *AsyncResource[T]) HasValue() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loaded
}

// Error returns the error of the last load, or nil if it succeeded.
func (r *AsyncResource[T]) Error() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.err
}

// Settled is when the latest load that counts ended, with a value or with an
// error, and false before one did.
func (r *AsyncResource[T]) Settled() (time.Time, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.settled, !r.settled.IsZero()
}

// failedWithin reports whether the latest load failed less than since ago.
func (r *AsyncResource[T]) failedWithin(since time.Duration) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return !r.loading && r.err != nil && time.Since(r.failed) < since
}

// IsLoading reports whether a load is in progress.
func (r *AsyncResource[T]) IsLoading() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.loading
}

// Load loads the value, replacing any load that is still in progress, whose
// context it ends and whose result counts for nothing. It returns a channel that
// is closed once there is an answer: when this load settles, or, where a newer
// one replaces it, when that one does, so that what is read then is never the
// value of the load before. A load that is dropped (SetValue, Reset, Dispose)
// with none after it settles once its loader returns.
func (r *AsyncResource[T]) Load() <-chan struct{} {
	ctx, cancel := context.WithCancel(context.Background())
	r.mu.Lock()
	r.generation++
	generation := r.generation
	r.loading = true
	if r.answered == nil {
		r.answered = make(chan struct{})
	}
	done := r.answered
	replaced := r.cancel
	r.cancel = cancel
	r.mu.Unlock()
	if replaced != nil {
		replaced()
	}
	r.NotifyListeners()
	go r.run(ctx, cancel, generation)
	return done
}

// drop forgets the load in flight, whose result then counts for nothing, and
// ends its context. The caller holds r.mu; drop returns what ends the context,
// to be called once it is released.
func (r *AsyncResource[T]) drop() context.CancelFunc {
	r.generation++
	cancel := r.cancel
	r.cancel = nil
	if cancel == nil {
		return func() {}
	}
	return cancel
}

// EnsureLoaded loads the value unless it is already loaded or loading.
func (r *AsyncResource[T]) EnsureLoaded() <-chan struct{} {
	r.mu.Lock()
	answered := r.answered
	loaded := r.loaded
	loading := r.loading
	r.mu.Unlock()
	if loading && answered != nil {
		return answered
	}
	if loaded {
		done := make(chan struct{})
		close(done)
		return done
	}
	return r.Load()
}

// EnsureLoadedUnlessFailed is EnsureLoaded, but a load that failed less than
// since ago is not tried again. It is for what reads a resource again on every
// change that it is told of: a load tells of changes, so that one that fails
// would be run without end.
func (r *AsyncResource[T]) EnsureLoadedUnlessFailed(since time.Duration) <-chan struct{} {
	if r.failedWithin(since) {
		done := make(chan struct{})
		close(done)
		return done
	}
	return r.EnsureLoaded()
}

// SetValue replaces the value without loading, for example after an
// optimistic update. A load in flight counts for nothing, and its context ends.
func (r *AsyncResource[T]) SetValue(value T) {
	r.mu.Lock()
	end := r.drop()
	r.value = value
	r.loaded = true
	r.err = nil
	r.loading = false
	r.settled = time.Now()
	r.mu.Unlock()
	end()
	r.NotifyListeners()
}

// Reset forgets the value and the error, and drops the load that is in
// progress, whose context ends, for a resource whose value no longer answers the question that is
// asked of it, such as the list of another distribution. Unlike Load it keeps
// nothing on show while the next load runs.
func (r *AsyncResource[T]) Reset() {
	var zero T
	r.mu.Lock()
	end := r.drop()
	r.value = zero
	r.loaded = false
	r.err = nil
	r.loading = false
	r.settled = time.Time{}
	r.mu.Unlock()
	end()
	r.NotifyListeners()
}

// Dispose ends the load in flight and releases the listeners (see
// Notifier.Dispose); the resource must not be used afterwards.
func (r *AsyncResource[T]) Dispose() {
	r.mu.Lock()
	end := r.drop()
	r.loading = false
	r.mu.Unlock()
	end()
	r.Notifier.Dispose()
}

func (r *AsyncResource[T]) run(ctx context.Context, cancel context.CancelFunc, generation uint64) {
	// The context of a load that settled has nothing more to end.
	defer cancel()
	value, err := r.loader(ctx)
	r.mu.Lock()
	if generation != r.generation {
		// A newer load answers those who wait. Where this one was dropped and none
		// followed, there is nothing more to wait for.
		var done chan struct{}
		if !r.loading {
			done, r.answered = r.answered, nil
		}
		r.mu.Unlock()
		if done != nil {
			close(done)
		}
		return
	}
	done := r.answered
	r.cancel, r.answered = nil, nil
	if err != nil {
		r.err, r.failed = err, time.Now()
	} else {
		r.value = value
		r.loaded = true
		r.err = nil
	}
	r.loading = false
	r.settled = time.Now()
	r.mu.Unlock()
	r.NotifyListeners()
	close(done)
}
