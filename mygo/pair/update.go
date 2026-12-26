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

// The newest release of the application and what it says of itself (see docs/en/dev/remote-protocol.md#updates).

package pair

import (
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/update"
)

// updateTTL is how long the newest release that was read is kept, so that a page that is opened again does not ask GitHub again.
const updateTTL = 10 * time.Minute

// updateFailureTTL is how long a look that failed is kept. A computer that cannot reach GitHub waits as long as a look may take
// for it to fail, which every page that is opened would otherwise wait for in its turn.
const updateFailureTTL = time.Minute

// updateRefreshEvery is how often a page may have GitHub asked again (?refresh=1). GitHub answers a computer that sends no token
// sixty times in an hour, which the pages of every device that is paired share: one that asks over and over would use them all.
const updateRefreshEvery = time.Minute

// updateLookTimeout is how long a look at GitHub may take. It is no request's: a look is shared by the requests that come while
// it is under way, and one of them that goes away does not end it for the others.
const updateLookTimeout = 30 * time.Second

// UpdateDTO is the newest release of the application.
type UpdateDTO struct {
	// Current is the version that this computer runs, empty where it is not known.
	Current string `json:"current"`
	// Version is the version of the newest release, empty where the computer could not look for it.
	Version string `json:"version"`
	// Newer says that the release is newer than the one that runs.
	Newer bool `json:"newer"`
	// Page is the page of the release, left out unless it is a web address.
	Page string `json:"page,omitempty"`
	// Notes are the lines of what the release says of itself: markdown that GitHub holds, as lines of text. They are the words
	// of someone else: a client shows them as text and never as markup.
	Notes []string `json:"notes"`
	// Truncated says that the page has more notes than the lines.
	Truncated bool `json:"truncated,omitempty"`
}

// updateInfo is what /api/update asks and keeps.
type updateInfo struct {
	version string
	check   func(ctx context.Context) (update.Release, error)
	// now is the time that what is kept goes by, time.Now where it is nil (see Options.now).
	now func() time.Time
	// everyTime has every request that comes while no look is under way ask GitHub, as a refresh that is honoured does, and answers
	// none from what an earlier look found (see Options.CheckReleaseEveryTime). It is set when the server is made and never
	// changed, so mu does not guard it.
	everyTime bool

	// mu guards what follows, and is held for no longer than it takes to read or to write it: never while GitHub is asked.
	mu sync.Mutex
	// release is the newest release that a look found, and at when it did, which is zero before one did.
	release update.Release
	at      time.Time
	// failure is why the last look failed, and failedAt when, which is zero where the last look found a release or none was made.
	failure  error
	failedAt time.Time
	// askedAt is when the last look began, which is zero before the first: a page asks again no sooner than updateRefreshEvery
	// after it.
	askedAt time.Time
	// look is the look that is under way, or nil: the callers that come meanwhile wait for it, and no other is made.
	look *updateLook
	// waiting is how many callers wait for a look at this moment, the one that began it among them. Nothing of the program reads it:
	// the tests of the package do, to know that the requests that they sent are in the wait that they mean to test (they have no
	// other way to see a request that is held in a handler, and a pause is no way to wait for one).
	waiting atomic.Int32
}

// updateLook is a look at GitHub, which ends by closing done, once release and err say what it found.
type updateLook struct {
	done    chan struct{}
	release update.Release
	err     error
}

// clock is the time of what is kept: the wall clock, which goes on while the computer sleeps, as the times of the devices do.
func (u *updateInfo) clock() time.Time {
	if u.now != nil {
		return u.now().Round(0)
	}
	return time.Now().Round(0)
}

// latest is the newest release: the one that was read lately, or the one that is read now. GitHub is asked by one look at a time,
// which the callers that come while it is under way wait for, each for as long as its own request has time, and which goes on
// when one of them gives up. A look that failed is kept for updateFailureTTL, as one that found a release is for updateTTL. A
// refresh, which a page asks for to have GitHub asked again, is honoured once in updateRefreshEvery, and answered from what is
// kept otherwise. Where everyTime is set none of that applies: each request that comes while no look is under way is a refresh that
// is honoured, with no time that a release or a failure is kept for and no minute between two; the requests that come while a
// look is under way still wait for it, as they do everywhere.
func (u *updateInfo) latest(ctx context.Context, refresh bool) (update.Release, error) {
	u.mu.Lock()
	look := u.look
	if look == nil {
		now := u.clock()
		if u.everyTime {
			refresh = true
		} else if refresh && !u.askedAt.IsZero() && now.Sub(u.askedAt) < updateRefreshEvery {
			refresh = false
		}
		switch {
		case !refresh && !u.at.IsZero() && now.Sub(u.at) < updateTTL:
			release := u.release
			u.mu.Unlock()
			return release, nil
		case !refresh && !u.failedAt.IsZero() && now.Sub(u.failedAt) < updateFailureTTL:
			failure := u.failure
			u.mu.Unlock()
			return update.Release{}, failure
		}
		look = u.begin(now)
	}
	u.mu.Unlock()
	u.waiting.Add(1)
	defer u.waiting.Add(-1)
	if !await(ctx, look.done) {
		return update.Release{}, ctx.Err()
	}
	return look.release, look.err
}

// begin starts a look that no request owns, at the time now, and returns it; u.mu is held.
func (u *updateInfo) begin(now time.Time) *updateLook {
	look := &updateLook{done: make(chan struct{})}
	u.look, u.askedAt = look, now
	check := u.check
	if check == nil {
		check = func(ctx context.Context) (update.Release, error) { return update.Check(ctx, nil, "") }
	}
	go u.finish(look, check)
	return look
}

// finish asks GitHub for look, keeps what it says or that it said nothing, and lets go of the callers that wait for it.
func (u *updateInfo) finish(look *updateLook, check func(context.Context) (update.Release, error)) {
	ctx, cancel := context.WithTimeout(context.Background(), updateLookTimeout)
	defer cancel()
	release, err := func() (release update.Release, err error) {
		// Nothing of a request is here to recover it: a goroutine that panics ends the program.
		defer func() {
			if recovered := recover(); recovered != nil {
				log.Printf("pair: looking for the newest release panicked: %v", recovered)
				err = fmt.Errorf("looking for the newest release failed: %v", recovered)
			}
		}()
		return check(ctx)
	}()
	u.mu.Lock()
	now := u.clock()
	if err == nil {
		u.release, u.at, u.failure, u.failedAt = release, now, nil, time.Time{}
	} else {
		release = update.Release{}
		u.failure, u.failedAt = err, now
	}
	u.look = nil
	u.mu.Unlock()
	look.release, look.err = release, err
	close(look.done)
}

func updateDTO(release update.Release, current string) UpdateDTO {
	notes, truncated := release.Notes()
	dto := UpdateDTO{Current: current, Version: release.Version(), Newer: current != "" && release.NewerThan(current), Notes: notes, Truncated: truncated}
	if dto.Notes == nil {
		dto.Notes = []string{}
	}
	if address, err := url.Parse(release.Page); err == nil && address.Scheme == "https" && address.Hostname() != "" && !strings.ContainsAny(release.Page, " \t\r\n") {
		dto.Page = release.Page
	}
	return dto
}

// serveUpdate says the newest release of the application and its notes (GET; ?refresh=1 asks GitHub again, once in a minute at
// most: it is answered from what was read otherwise).
func (s *Server) serveUpdate(writer http.ResponseWriter, request *http.Request) {
	if !s.requireSession(writer, request) {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	ctx, cancel := patience(request)
	defer cancel()
	var release update.Release
	var err error
	// A look that ends with the time of the request is a request that took longer than it may, whichever of them within sees first.
	if !within(ctx, func() { release, err = s.updates.latest(ctx, request.URL.Query().Get("refresh") == "1") }) || endedWithTheDeadline(ctx, err) {
		refuseTimeout(writer, "Looking for the newest release timed out.")
		return
	}
	if err != nil {
		// A computer that cannot reach GitHub is not an error of the page: it says which version it runs and that it knows of
		// no other (an empty version), so that the browser logs no failed request for what is a normal state offline.
		writeJSON(writer, UpdateDTO{Current: s.updates.version, Notes: []string{}})
		return
	}
	writeJSON(writer, updateDTO(release, s.updates.version))
}
