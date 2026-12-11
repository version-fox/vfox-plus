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

package app

// The notices of the fake computer: the journal of the computer itself (package core/notice), which keeps them, orders them and
// says which a mark changed as the real one does, behind the routes of the notices (mygo/pair/notices.go).

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
)

// journalLocked is the journal of the environment, which is made when it is first asked for. The caller holds d.mu.
func (d *desktop) journalLocked(environment string) *notice.Journal {
	if d.journals[environment] == nil {
		d.journals[environment] = notice.NewJournal(nil)
	}
	return d.journals[environment]
}

// observeNotices tells the journal of the environment what needs attention now, as the sources of the computer do, and says
// that the notices changed, to the phones that listen. The notices that it does not list are resolved.
func (d *desktop) observeNotices(environment string, items ...notice.Item) {
	d.mu.Lock()
	d.journalLocked(environment).Observe(time.Now(), items, nil)
	d.mu.Unlock()
	d.emitFor("notices", environment)
}

// noticesOf is the notices of the environment as the computer says them now.
func (d *desktop) noticesOf(environment string) notice.Snapshot {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.journalLocked(environment).Snapshot()
}

// markedNotices returns the bodies of the requests that marked notices, in the order in which they arrived.
func (d *desktop) markedNotices() []string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([]string(nil), d.marks...)
}

// serveNotices answers the notices of the environment (GET), and marks them (POST), as the computer does: the answer is the
// notices as they stand, with the IDs that a mark changed, and a mark is told to the phones that listen.
func (d *desktop) serveNotices(w http.ResponseWriter, r *http.Request, environment string) {
	d.mu.Lock()
	journal := d.journalLocked(environment)
	d.mu.Unlock()
	if r.Method == http.MethodGet {
		d.mu.Lock()
		defer d.mu.Unlock()
		writeJSON(w, http.StatusOK, noticesAnswer{Snapshot: journal.Snapshot(), Changed: []string{}})
		return
	}
	var request struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
		All    bool     `json:"all"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	d.mu.Lock()
	d.marks = append(d.marks, request.Action+" "+strconv.FormatBool(request.All)+" "+strings.Join(request.IDs, ","))
	var changed []string
	switch {
	case request.Action == "unread":
		changed = journal.Unread(request.IDs...)
	case request.All:
		changed = journal.ReadAll(time.Now())
	default:
		changed = journal.Read(time.Now(), request.IDs...)
	}
	answer := noticesAnswer{Snapshot: journal.Snapshot(), Changed: append([]string{}, changed...)}
	d.mu.Unlock()
	writeJSON(w, http.StatusOK, answer)
	if len(changed) > 0 {
		d.emitFor("notices", environment)
	}
}

// noticesAnswer is what the routes of the notices answer.
type noticesAnswer struct {
	notice.Snapshot
	Changed []string `json:"changed"`
}

// A project that misses versions, as the notices of the computer have it.
func projectNotice(path string, missing ...notice.Missing) notice.Item {
	name := path[strings.LastIndex(path, "/")+1:]
	return notice.ProjectItem(path, name, missing)
}
