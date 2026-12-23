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
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/update"
)

// updateTTL is how long the newest release that was read is kept, so that a page that is opened again does not ask GitHub again.
const updateTTL = 10 * time.Minute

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

	mu      sync.Mutex
	release update.Release
	at      time.Time
}

// latest is the newest release: the one that was read lately, or the one that is read now.
func (u *updateInfo) latest(ctx context.Context, refresh bool) (update.Release, error) {
	u.mu.Lock()
	defer u.mu.Unlock()
	if !refresh && !u.at.IsZero() && time.Since(u.at) < updateTTL {
		return u.release, nil
	}
	check := u.check
	if check == nil {
		check = func(ctx context.Context) (update.Release, error) { return update.Check(ctx, nil, "") }
	}
	release, err := check(ctx)
	if err != nil {
		return update.Release{}, err
	}
	u.release, u.at = release, time.Now()
	return release, nil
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

// serveUpdate says the newest release of the application and its notes (GET; ?refresh=1 asks GitHub again).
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
	if !within(ctx, func() { release, err = s.updates.latest(ctx, request.URL.Query().Get("refresh") == "1") }) {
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
