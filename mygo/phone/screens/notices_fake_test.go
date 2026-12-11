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

// The notices of the fake computers of the tests. The computer decides them from what the pages of its environment loaded: the
// projects that miss versions, the SDKs of the system that vfox could link, and the findings of the health check (state.Notices). The
// fakes do the same with what they answer of those, so that a test that gives its computer a health report, SDKs of the system or a
// project that misses versions gets the notices that the real computer would make of them, kept, ordered and marked by the journal of the
// computer itself (package core/notice), and told in an event, as soon as the phone has asked for the source.

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
)

// noticeSources is what the sources of a fake computer say now, which its notices are made of: nil for one that says nothing.
type noticeSources struct {
	doctor    *remote.DoctorReport
	system    *remote.System
	projects  *remote.Projects
	inventory *remote.Inventory
}

// noticeDesk is the notices of a fake computer.
type noticeDesk struct {
	// sources say what the sources of the fake answer now, and told that the notices changed, to the phones that listen.
	sources func() noticeSources
	told    func()
	clock   func() time.Time

	mu      sync.Mutex
	journal *notice.Journal
	// asked are the sources that the phone has asked for, "doctor", "system", "projects" and "inventory": the notices say nothing
	// of a source that no page loaded.
	asked map[string]bool
	// marks are the bodies of the requests that marked notices, as "action all ids", in the order in which they came.
	marks []string
	// older makes the computer one that has no route of the notices, and failing, when it is not zero, one that answers every request
	// with that status.
	older   bool
	failing int
	// held, when set, keeps the answers to the requests that mark notices until it is closed, and readHeld those to the requests
	// that read them.
	held, readHeld chan struct{}
}

// newNoticeDesk makes the notices of a fake that answers sources.
func newNoticeDesk(sources func() noticeSources, told func()) *noticeDesk {
	return &noticeDesk{sources: sources, told: told, clock: time.Now, journal: notice.NewJournal(nil), asked: map[string]bool{}}
}

// ask tells that the phone asked for a source, as the pages of an environment load them, which the notices then say of: they are made
// again, and the phones that listen are told when they changed.
func (n *noticeDesk) ask(source string) {
	n.mu.Lock()
	n.asked[source] = true
	changed := n.refreshLocked()
	n.mu.Unlock()
	if changed && n.told != nil {
		n.told()
	}
}

// refreshLocked tells the journal what the sources that were asked for say, as the computer does when they change, and reports whether
// that changed what it shows.
func (n *noticeDesk) refreshLocked() bool {
	src := n.sources()
	var items []notice.Item
	projectsKnown := n.asked["projects"] && src.projects != nil
	if projectsKnown {
		for _, project := range src.projects.Projects {
			if project.Loading || project.Error != "" {
				continue
			}
			var missing []notice.Missing
			for _, tool := range project.Tools {
				if tool.Missing() {
					missing = append(missing, notice.Missing{Sdk: tool.Sdk, Required: tool.Required})
				}
			}
			if len(missing) > 0 {
				items = append(items, notice.ProjectItem(project.Path, project.Name, missing))
			}
		}
	}
	inventoryKnown := n.asked["inventory"] && src.inventory != nil
	if inventoryKnown {
		var missing []notice.Missing
		for _, sdk := range src.inventory.Installed.Value {
			if sdk.Missing != "" {
				missing = append(missing, notice.Missing{Sdk: sdk.Name, Required: sdk.Missing})
			}
		}
		if len(missing) > 0 {
			items = append(items, notice.MissingItem(missing))
		}
	}
	systemKnown := n.asked["system"] && src.system != nil && !src.system.Scanning && src.system.Error == ""
	if systemKnown {
		if found := unmanaged(*src.system); found > 0 {
			items = append(items, notice.SystemItem(found))
		}
	}
	doctorKnown := n.asked["doctor"] && src.doctor != nil
	if doctorKnown {
		for _, finding := range src.doctor.Findings {
			if !finding.Ignored {
				items = append(items, notice.FindingItem(vfox.DoctorFinding{
					ID: finding.ID, Severity: finding.Severity, Sdk: finding.Sdk, Version: finding.Version, Message: finding.Message,
					Detail: finding.Detail, Hints: finding.Hints, Fix: finding.Fix,
				}))
			}
		}
	}
	changes := n.journal.Observe(n.clock(), items, func(e notice.Entry) bool {
		switch e.Kind {
		case notice.KindProject:
			return !projectsKnown
		case notice.KindSystem:
			return !systemKnown
		case notice.KindMissing:
			return !inventoryKnown
		}
		return !doctorKnown
	})
	return changes.Shown
}

// setOlder makes the computer one that has no route of the notices.
func (n *noticeDesk) setOlder() {
	n.mu.Lock()
	n.older = true
	n.mu.Unlock()
}

// fail makes the computer answer every request about the notices with status, or answer them again when it is zero.
func (n *noticeDesk) fail(status int) {
	n.mu.Lock()
	n.failing = status
	n.mu.Unlock()
}

// holdReads keeps the answers to the requests that read the notices until the function that it returns is called.
func (n *noticeDesk) holdReads() (release func()) {
	hold := make(chan struct{})
	n.mu.Lock()
	n.readHeld = hold
	n.mu.Unlock()
	var once sync.Once
	return func() { once.Do(func() { close(hold) }) }
}

// marked returns the requests that marked notices, in the order in which they came.
func (n *noticeDesk) marked() []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	return append([]string(nil), n.marks...)
}

// snapshot is the notices as the computer says them now.
func (n *noticeDesk) snapshot() notice.Snapshot {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.refreshLocked()
	return n.journal.Snapshot()
}

// serve answers the route of the notices: the notices as they stand after the computer looked at its sources again (GET), and the
// notices after a mark, with the IDs that it changed (POST), which is told to the phones that listen.
func (n *noticeDesk) serve(w http.ResponseWriter, r *http.Request) {
	n.mu.Lock()
	older, failing, held, readHeld := n.older, n.failing, n.held, n.readHeld
	n.mu.Unlock()
	switch {
	case older:
		http.NotFound(w, r)
		return
	case failing != 0:
		http.Error(w, "vfox did not answer", failing)
		return
	}
	answer := struct {
		notice.Snapshot
		Changed []string `json:"changed"`
	}{Changed: []string{}}
	if r.Method == http.MethodGet {
		if readHeld != nil {
			select {
			case <-readHeld:
			case <-r.Context().Done():
				return
			}
		}
		answer.Snapshot = n.snapshot()
		pairWriteJSONValue(w, answer)
		return
	}
	var request struct {
		Action string   `json:"action"`
		IDs    []string `json:"ids"`
		All    bool     `json:"all"`
	}
	if err := json.NewDecoder(r.Body).Decode(&request); err != nil || r.Method != http.MethodPost {
		http.Error(w, "a notices request needs an action and the notices that it marks", http.StatusBadRequest)
		return
	}
	n.mu.Lock()
	n.marks = append(n.marks, request.Action+" "+strconv.FormatBool(request.All)+" "+strings.Join(request.IDs, ","))
	n.mu.Unlock()
	if held != nil {
		select {
		case <-held:
		case <-r.Context().Done():
			return
		}
	}
	n.mu.Lock()
	switch {
	case request.Action == "unread":
		answer.Changed = append(answer.Changed, n.journal.Unread(request.IDs...)...)
	case request.All:
		answer.Changed = append(answer.Changed, n.journal.ReadAll(n.clock())...)
	default:
		answer.Changed = append(answer.Changed, n.journal.Read(n.clock(), request.IDs...)...)
	}
	answer.Snapshot = n.journal.Snapshot()
	n.mu.Unlock()
	pairWriteJSONValue(w, answer)
	if len(answer.Changed) > 0 && n.told != nil {
		n.told()
	}
}

// pairWriteJSONValue answers value as JSON.
func pairWriteJSONValue(w http.ResponseWriter, value any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(value)
}
