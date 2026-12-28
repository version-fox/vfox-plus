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

// The time that a request has (see docs/en/dev/remote-protocol.md#timeouts): one deadline for all that it waits for,
// after which it answers 504, or what it has where its route answers a part.

package pair

import (
	"context"
	"errors"
	"log"
	"net/http"
	"time"
)

// loadTimeout bounds how long the web API waits for vfox, however many things a request waits for. The desktop
// interface waits indefinitely; a browser fetch must not hang forever when vfox or the network stalls.
var loadTimeout = 2 * time.Minute

// startMargin is what starting an environment has on top of loadTimeout: connecting to an SSH host waits for the person
// to answer a question of it for loadTimeout by itself, and says why it failed then.
var startMargin = 15 * time.Second

// patience is the deadline of a request, from the time that its handler has read it, for all that it waits for. The
// caller cancels it once it has answered.
func patience(request *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(request.Context(), loadTimeout)
}

// regardless is patience for what is done whether the client waits for the answer or not, as an undo is: the same deadline, which
// a client that goes away (a phone that goes to the background, a page that is reloaded) does not bring forward.
func regardless(request *http.Request) (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.WithoutCancel(request.Context()), loadTimeout)
}

// await waits for done until ctx is done, and reports whether done was closed: also when both are.
func await(ctx context.Context, done <-chan struct{}) bool {
	select {
	case <-done:
		return true
	case <-ctx.Done():
	}
	select {
	case <-done:
		return true
	default:
		return false
	}
}

// awaiting is how within waits for its work: await, which a test replaces to have the end of the work seen before the deadline,
// as it is where the work ends at the instant of the deadline.
var awaiting = await

// endedWithTheDeadline reports whether err is how a wait for ctx ended: work that waits with ctx returns that error at the instant
// at which within sees the deadline come, and within reports either that work ended (with that error) or that it did not, as
// whichever of them is seen first. Both are a request that took longer than it may.
func endedWithTheDeadline(ctx context.Context, err error) bool {
	return err != nil && ctx.Err() != nil && errors.Is(err, ctx.Err())
}

// within runs work, which may wait for vfox for as long as it takes, and waits for it until ctx is done: work goes on
// after that, and the caller must not read what it writes then. It reports whether work ended in time.
func within(ctx context.Context, work func()) bool {
	var panicked any
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if panicked = recover(); panicked != nil {
				log.Printf("pair: a request panicked: %v", panicked)
			}
		}()
		work()
	}()
	if !awaiting(ctx, done) {
		return false
	}
	// The server of HTTP recovers the panic of a handler, and not that of a goroutine of it.
	if panicked != nil {
		panic(panicked)
	}
	return true
}
