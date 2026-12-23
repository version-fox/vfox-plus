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

package pair

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/version-fox/vfox-plus/mygo/state"
)

// Routes served by Server. The page of the interface is not one of them: the
// gateway serves it, and makes these calls, which are of the machine of the
// application:
//
//	/api/inventory            installed SDKs, registry plugins and vfox config
//	/api/sdks/<name>/info     plugin metadata
//	/api/sdks/<name>/versions installable versions
//	/api/sdks/<name>/aliases  version aliases
//	/api/doctor               health of vfox and the installed SDKs
//	/api/system               the SDKs that vfox did not install (GET)
//	/api/shells               the shells and where vfox is activated (GET)
//	/api/vfox/installer       install vfox: what would be installed (GET), install it (POST)
//	/api/projects             the projects (GET), add a suggested one (POST), forget one (DELETE)
//	/api/projects/install     install the missing versions of a project (POST)
//	/api/plan                 what a set of plugins and versions would do, which runs nothing (POST)
//	/api/plan/apply           queue it as one run (POST); /api/plan/cancel and /api/plan/undo take {id} (POST)
//	/api/scene                the conveyor of the installations and the map
//	/api/theme                the colour scheme of the application, light and dark
//	/api/tasks                list tasks (GET) and start one (POST)
//	/api/tasks/finished       forget finished tasks (DELETE)
//	/api/tasks/<id>           one task with its log tail (GET)
//	/api/tasks/<id>/log       the retained full log of a failed task (GET)
//	/api/tasks/<id>/cancel    cancel a task (POST)
//	/api/tasks/<id>/retry     run a task again (POST)
//	/api/plugins              add a plugin from a URL or an upload (POST)
//	/api/settings             the GUI settings (GET and PUT)
//	/api/web                  how other devices connect, and the lightweight mode (GET and PUT)
//	/api/web/pairing          a pairing link and code for another device (POST)
//	/api/quit                 end the application (POST)
//	/api/events               server-sent events: task, inventory, vfox, projects, system,
//	                          shells, installer, environments and web
//	/api/token                a pairing link for another device (GET)
//	/api/session/renew        replace the session with a new one of the same device (POST)
//	/api/devices              the paired devices (GET)
//	/api/devices/<id>         revoke a device and those that it invited (DELETE)
//	/api/environments         the environments that vfox runs in (GET)
//	/api/environments/refresh        look for them again (POST)
//	/api/environments/<id>/start     start one that does not run (POST)
//	/api/environments/<id>/...       inventory, sdks, doctor, tasks, plugins, projects,
//	                                 system, scene, settings and config of that environment
//
// requireSession rejects unpaired browsers. Every route of the API needs a paired
// session, except the pairing links. State-changing routes additionally refuse
// the cross-origin requests of browsers (see requireSameOrigin), so that a
// foreign page cannot drive a paired browser. Requests that no browser sent, like
// curl, are allowed through: the session cookie is the credential.
func (s *Server) requireSession(writer http.ResponseWriter, request *http.Request) bool {
	_, ok := s.pairedSession(writer, request)
	return ok
}

// pairedSession is requireSession for a route that asks about the session.
func (s *Server) pairedSession(writer http.ResponseWriter, request *http.Request) (session, bool) {
	paired, ok := s.authenticate(request)
	if !ok {
		refuse(writer, http.StatusUnauthorized, CodeNotPaired, notPaired)
	}
	return paired, ok
}

// notPaired is why a request without a session that lasts is refused.
const notPaired = "Not paired. Open a pairing link first."

// requireSameOrigin rejects the cross-origin requests of browsers that change
// state, with the cross-origin protection of net/http: a request is refused when
// the browser says it comes from another site (Sec-Fetch-Site), or, from a
// browser that does not say, when the host of its Origin is not the one asked.
// Requests with neither header are not from a browser and pass.
func (s *Server) requireSameOrigin(writer http.ResponseWriter, request *http.Request) bool {
	if err := s.crossOrigin.Check(request); err != nil {
		refuse(writer, http.StatusForbidden, CodeCrossSite, "Cross-site requests are not allowed.")
		return false
	}
	return true
}

// writeJSON answers with value.
func writeJSON(writer http.ResponseWriter, value interface{}) {
	writeJSONStatus(writer, http.StatusOK, value)
}

// writeJSONStatus answers status with value. The headers go before the status, which is what sends them.
func writeJSONStatus(writer http.ResponseWriter, status int, value interface{}) {
	writer.Header().Set("Content-Type", "application/json; charset=utf-8")
	writer.WriteHeader(status)
	_ = json.NewEncoder(writer).Encode(value)
}

// answerThen answers status with value, whole and flushed, and closes the connection with the answer; after runs once
// the answer has had time to arrive. It is for what ends the connection that it answers, such as quitting.
func answerThen(writer http.ResponseWriter, status int, value interface{}, after func()) {
	body, err := json.Marshal(value)
	if err != nil {
		body = []byte("{}")
	}
	body = append(body, '\n')
	header := writer.Header()
	header.Set("Content-Type", "application/json; charset=utf-8")
	header.Set("Content-Length", strconv.Itoa(len(body)))
	header.Set("Connection", "close")
	writer.WriteHeader(status)
	// A client that left hears nothing, and after happens all the same: it was asked for.
	_, _ = writer.Write(body)
	_ = http.NewResponseController(writer).Flush()
	go func() {
		time.Sleep(answerDelay)
		after()
	}()
}

// answerDelay is how long after() waits once an answer was flushed, so that the answer reaches the client.
const answerDelay = 300 * time.Millisecond

// event is a change that the events tell: its kind, and the environment that it
// is of, empty for the machine of the application and for what concerns none.
type event struct{ kind, environment string }

// data is the data of the message of the event.
func (e event) data() []byte {
	if e.environment != "" {
		if data, err := json.Marshal(map[string]string{"environment": e.environment}); err == nil {
			return data
		}
	}
	return []byte("{}")
}

// heartbeat is how often a stream of events says that it is there, which keeps proxies from closing a connection that is
// quiet, and lets a client tell a computer that is gone.
var heartbeat = 25 * time.Second

// serveEvents streams task, inventory, vfox, projects, system, notices, environments and
// web changes to the web interface. Each message is `event: <kind>\ndata:
// {…}\n\n`; the data names the environment of an inventory, vfox, projects,
// system or notices event of another one than the machine of the application, and the
// browser refetches what changed. A heartbeat comment keeps proxies from closing
// idle connections. The stream ends when the session that opened it ends: when it
// expires, even where it was renewed meanwhile, and when its device is revoked.
//
// The timer of the expiry goes by the monotonic clock, which stops while the computer sleeps, and the session by the wall
// clock (see Registry.now): every heartbeat looks at the session too, so that a stream that the computer slept through
// the end of ends within a heartbeat of its waking.
func (s *Server) serveEvents(writer http.ResponseWriter, request *http.Request) {
	paired, ok := s.pairedSession(writer, request)
	if !ok {
		return
	}
	if request.Method != http.MethodGet {
		refuseMethod(writer)
		return
	}
	flusher, ok := writer.(http.Flusher)
	if !ok {
		refuse(writer, http.StatusInternalServerError, CodeServerFailed, "Streaming is not supported.")
		return
	}
	var expired <-chan time.Time
	if !paired.expires.IsZero() {
		timer := time.NewTimer(paired.left())
		defer timer.Stop()
		expired = timer.C
	}
	writer.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	writer.Header().Set("Cache-Control", "no-store")
	writer.Header().Set("Connection", "keep-alive")
	writer.Header().Set("X-Accel-Buffering", "no")

	changes := newChanges()
	defer changes.stop()
	s.listen(changes)
	var taskStops []state.Unsubscribe
	cleanupTasks := func() {
		for _, stop := range taskStops {
			stop()
		}
		taskStops = nil
	}
	defer cleanupTasks()
	watchTasks := func() {
		cleanupTasks()
		for _, task := range s.workspace.Tasks.Tasks() {
			taskStops = append(taskStops, task.AddListener(func() { changes.add(event{kind: "task"}) }))
		}
	}
	// Rebuild the per-task listeners whenever anything changed, so that new
	// tasks are watched and finished ones are released.
	watchTasks()

	send := func(e event) bool {
		if paired.over() {
			return false
		}
		_, err := fmt.Fprintf(writer, "event: %s\ndata: %s\n\n", e.kind, e.data())
		if err != nil {
			return false
		}
		flusher.Flush()
		return true
	}
	if !send(event{kind: "hello"}) {
		return
	}
	beat := time.NewTicker(heartbeat)
	defer beat.Stop()
	for {
		select {
		case <-request.Context().Done():
			return
		case <-paired.revoked:
			return
		case <-expired:
			return
		case <-changes.wake:
			// Bursts, like download progress lines, drain into one update each.
			for _, e := range changes.take() {
				if e.kind == "task" {
					watchTasks()
				}
				if !send(e) {
					return
				}
			}
		case <-beat.C:
			if paired.over() {
				return
			}
			if _, err := fmt.Fprintf(writer, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
			s.seen(paired.device)
		}
	}
}

// listen records every change of the workspace and of its environments in
// changes.
func (s *Server) listen(changes *changes) {
	var mu sync.Mutex
	listened := map[*state.EnvModel]bool{}
	listenTo := func(model *state.EnvModel) {
		mu.Lock()
		defer mu.Unlock()
		if listened[model] {
			return
		}
		listened[model] = true
		environment := ""
		if !model.Local() {
			environment = model.ID()
		}
		inventory := func() { changes.add(event{"inventory", environment}) }
		changes.stopWith(
			model.Installed.AddListener(inventory),
			model.Registry.AddListener(inventory),
			model.VfoxConfig.AddListener(inventory),
			model.Vfox.AddListener(func() { changes.add(event{"vfox", environment}) }),
			model.Projects.AddListener(func() { changes.add(event{"projects", environment}) }),
			model.System.AddListener(func() { changes.add(event{"system", environment}) }),
			model.Notices.AddListener(func() { changes.add(event{"notices", environment}) }),
			model.Shells.AddListener(func() { changes.add(event{"shells", environment}) }),
			model.Installer.AddListener(func() { changes.add(event{"installer", environment}) }),
		)
	}
	changes.stopWith(
		s.workspace.OnModel(listenTo),
		s.workspace.AddListener(func() { changes.add(event{kind: "environments"}) }),
		s.workspace.Tasks.AddListener(func() { changes.add(event{kind: "task"}) }),
		// The settings of the application, which other devices show, change on the
		// computer or on one of them.
		s.workspace.Settings.AddListener(func() { changes.add(event{kind: "settings"}) }),
	)
	for _, model := range s.workspace.Models() {
		listenTo(model)
	}
	web := func() { changes.add(event{kind: "web"}) }
	changes.stopWith(s.AddDevicesListener(web))
	if s.control != nil {
		changes.stopWith(s.control.AddListener(web))
	}
}

// changes are the events that wait to be sent to one stream: listeners record
// what changed and wake the stream, which may be busy, so that none is lost.
type changes struct {
	wake chan struct{}

	mu      sync.Mutex
	pending map[event]bool
	stops   []state.Unsubscribe
}

func newChanges() *changes {
	return &changes{wake: make(chan struct{}, 1), pending: map[event]bool{}}
}

func (c *changes) add(e event) {
	c.mu.Lock()
	c.pending[e] = true
	c.mu.Unlock()
	select {
	case c.wake <- struct{}{}:
	default:
	}
}

// take returns the changes since the last take, each once, in a stable order.
func (c *changes) take() []event {
	c.mu.Lock()
	pending := c.pending
	c.pending = map[event]bool{}
	c.mu.Unlock()
	return slices.SortedFunc(maps.Keys(pending), func(a, b event) int {
		return cmp.Or(strings.Compare(a.kind, b.kind), strings.Compare(a.environment, b.environment))
	})
}

// stopWith keeps stops to be called when the stream ends.
func (c *changes) stopWith(stops ...state.Unsubscribe) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.stops = append(c.stops, stops...)
}

func (c *changes) stop() {
	c.mu.Lock()
	stops := c.stops
	c.stops = nil
	c.mu.Unlock()
	for _, stop := range stops {
		stop()
	}
}
