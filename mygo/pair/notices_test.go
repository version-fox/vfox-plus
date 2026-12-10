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

package pair_test

import (
	"bufio"
	"context"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// noticesBody is what the route of the notices answers.
type noticesBody struct {
	notice.Snapshot
	Changed []string `json:"changed"`
}

// noticesOf reads the notices of the route as the device of session.
func noticesOf(t *testing.T, server *pair.Server, session, route string) noticesBody {
	t.Helper()
	status, body := webGet(t, server.BaseURL()+route, session)
	if status != http.StatusOK {
		t.Fatalf("%s: %d %s", route, status, body)
	}
	var got noticesBody
	decodeJSON(t, body, &got)
	return got
}

// markNotices sends a request that marks notices and reads the answer.
func markNotices(t *testing.T, server *pair.Server, session, route, request string) noticesBody {
	t.Helper()
	status, body := webPost(t, server, session, route, request, "")
	if status != http.StatusOK {
		t.Fatalf("%s %s: %d %s", route, request, status, body)
	}
	var got noticesBody
	decodeJSON(t, body, &got)
	return got
}

// The notices are what the health check of vfox finds, from the moment that a device asks for the report: those that the
// devices read are the same, and a notice that one marked as read is read for the others, which can undo it.
func TestWebNoticesAreTheFindingsOfTheHealthCheck(t *testing.T) {
	runner := testsupport.FixtureRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1))
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)

	if status, _ := webGet(t, server.BaseURL()+"/api/notices", ""); status != http.StatusUnauthorized {
		t.Errorf("unpaired: %d", status)
	}
	// No source has said anything yet: there is nothing that is known to need attention.
	if got := noticesOf(t, server, session, "/api/notices"); len(got.Notices) != 0 || got.Unread != 0 || got.Changed == nil || len(got.Changed) != 0 {
		t.Fatalf("before the report: %+v", got)
	}

	// The report that a device asks for is the report that the notices are made of.
	if status, body := webGet(t, server.BaseURL()+"/api/doctor", session); status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	got := noticesOf(t, server, session, "/api/notices")
	if len(got.Notices) != 4 || got.Unread != 4 {
		t.Fatalf("%+v", got)
	}
	var shown []string
	for _, n := range got.Notices {
		if n.Kind != notice.KindFinding || n.State != notice.StateNew || n.Finding == nil || n.First.IsZero() || !n.Read.IsZero() || !n.Resolved.IsZero() {
			t.Errorf("%+v", n)
		}
		shown = append(shown, n.Finding.ID+" "+string(n.Finding.Action))
	}
	// The worst first, and what can be done about each finding is the one that /api/doctor tells.
	if want := []string{"sdk.link-dangling unlink", "sdk.drift reinstall", "sdk.no-receipt adopt", "sdk.drift none"}; !slices.Equal(shown, want) {
		t.Errorf("got %q, want %q", shown, want)
	}

	// Marking a notice as read changes it for every device, and answers with what changed, which undoes it.
	first := got.Notices[0].ID
	marked := markNotices(t, server, session, "/api/notices", `{"action":"read","ids":["`+first+`","no-such-notice"]}`)
	// What was read goes after those that are new, however bad it is.
	if !slices.Equal(marked.Changed, []string{first}) || marked.Unread != 3 || marked.Notices[3].ID != first || marked.Notices[3].State != notice.StateRead {
		t.Fatalf("%+v", marked)
	}
	if again := markNotices(t, server, session, "/api/notices", `{"action":"read","ids":["`+first+`"]}`); len(again.Changed) != 0 || again.Unread != 3 {
		t.Errorf("a notice that was read is marked again: %+v", again)
	}
	if read := noticesOf(t, server, session, "/api/notices").Of(notice.StateRead); len(read) != 1 || read[0].ID != first || read[0].Read.IsZero() {
		t.Errorf("%+v", read)
	}
	// All the new ones, at once, and then put back by the IDs that the answer named.
	all := markNotices(t, server, session, "/api/notices", `{"action":"read","all":true}`)
	if len(all.Changed) != 3 || all.Unread != 0 || slices.Contains(all.Changed, first) {
		t.Fatalf("%+v", all)
	}
	undone := markNotices(t, server, session, "/api/notices", `{"action":"unread","ids":["`+strings.Join(all.Changed, `","`)+`"]}`)
	if len(undone.Changed) != 3 || undone.Unread != 3 {
		t.Fatalf("%+v", undone)
	}
	if one := markNotices(t, server, session, "/api/notices", `{"action":"unread","ids":["`+first+`"]}`); !slices.Equal(one.Changed, []string{first}) || one.Unread != 4 {
		t.Errorf("%+v", one)
	}
}

// The undo of all names every notice that all marked, and more than the journal keeps of those that need nothing are
// still all of them: it is taken.
func TestWebNoticesUndoTakesMoreIDsThanAMarkByID(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	ids := `["` + strings.Repeat(`x","`, notice.MaxEntries+50) + `x"]`
	answer := call(t, http.MethodPost, server.BaseURL()+"/api/notices", session, `{"action":"unread","ids":`+ids+`}`, nil)
	if answer.status != http.StatusOK {
		t.Errorf("%d %s", answer.status, answer.body)
	}
}

// A request that marks notices says what it marks and how, and comes from the application's own pages, which the browser
// of another site cannot pass for.
func TestWebNoticesRefuseWhatTheyCannotMark(t *testing.T) {
	model := testModel(t, testsupport.FixtureRunner())
	server := webServer(t, model)
	session := webSession(t, server)
	for name, c := range map[string]struct {
		body string
		code string
	}{
		"an action that is none":     {`{"action":"clear","ids":["system"]}`, pair.CodeInvalidRequest},
		"no action":                  {`{"ids":["system"]}`, pair.CodeInvalidRequest},
		"all of those to be new":     {`{"action":"unread","all":true}`, pair.CodeInvalidRequest},
		"no notices":                 {`{"action":"read","ids":[]}`, pair.CodeMissingFields},
		"notices that are not named": {`{"action":"read"}`, pair.CodeMissingFields},
		"too many notices":           {`{"action":"read","ids":["` + strings.Repeat(`x","`, notice.MaxEntries) + `x"]}`, pair.CodeInvalidRequest},
		"a body that is no JSON":     {`[`, pair.CodeMissingFields},
	} {
		answer := call(t, http.MethodPost, server.BaseURL()+"/api/notices", session, c.body, nil)
		if answer.status != http.StatusBadRequest || answer.refusal.Code != c.code {
			t.Errorf("%s: %d %s", name, answer.status, answer.body)
		}
	}
	if status, body := webPost(t, server, session, "/api/notices", `{"action":"read","all":true}`, "https://evil.example"); status != http.StatusForbidden {
		t.Errorf("a page of another site: %d %s", status, body)
	}
	if status, _ := webPost(t, server, "", "/api/notices", `{"action":"read","all":true}`, ""); status != http.StatusUnauthorized {
		t.Errorf("a device that is not paired: %d", status)
	}
	for _, method := range []string{http.MethodPut, http.MethodDelete, http.MethodPatch} {
		if answer := call(t, method, server.BaseURL()+"/api/notices", session, `{}`, nil); answer.status != http.StatusMethodNotAllowed {
			t.Errorf("%s: %d %s", method, answer.status, answer.body)
		}
	}
}

// What a report that a device asks for says is told to every device that listens, in the events of the notices.
func TestWebNoticesAreToldInTheEvents(t *testing.T) {
	runner := testsupport.FixtureRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1))
	model := testModel(t, runner)
	server := webServer(t, model)
	session := webSession(t, server)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, server.BaseURL()+"/api/events", nil)
	if err != nil {
		t.Fatal(err)
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = response.Body.Close() }()
	reader := bufio.NewReader(response.Body)
	await := func(kind string) {
		t.Helper()
		for {
			line, err := reader.ReadString('\n')
			if err != nil {
				t.Fatalf("waiting for %s: %v", kind, err)
			}
			if strings.TrimSpace(line) == "event: "+kind {
				return
			}
		}
	}
	await("hello")
	if status, body := webGet(t, server.BaseURL()+"/api/doctor", session); status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	await("notices")
	if got := noticesOf(t, server, session, "/api/notices"); got.Unread != 4 {
		t.Fatalf("%+v", got)
	}
	// What is marked is told too, so that another device that is open shows it.
	markNotices(t, server, session, "/api/notices", `{"action":"read","all":true}`)
	await("notices")
}

// Each environment has notices of its own, which its route and the route of the machine of the application do not mix.
func TestWebNoticesBelongToTheirEnvironment(t *testing.T) {
	inside := testsupport.FixtureRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1))
	container := testsupport.NewFakeEnvironment(
		env.Info{ID: "container:0123456789ab", Kind: env.KindContainer, Name: "box", Running: true}, inside, t.TempDir())
	model := testModel(t, testsupport.FixtureRunner(), container)
	server := webServer(t, model)
	session := webSession(t, server)
	route := "/api/environments/" + url.PathEscape("container:0123456789ab")

	if status, body := webGet(t, server.BaseURL()+route+"/doctor", session); status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	if got := noticesOf(t, server, session, route+"/notices"); len(got.Notices) != 4 || got.Unread != 4 {
		t.Fatalf("the container: %+v", got)
	}
	if got := noticesOf(t, server, session, "/api/notices"); len(got.Notices) != 0 {
		t.Fatalf("the machine of the application has the notices of the container: %+v", got)
	}
	if marked := markNotices(t, server, session, route+"/notices", `{"action":"read","all":true}`); len(marked.Changed) != 4 || marked.Unread != 0 {
		t.Fatalf("%+v", marked)
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/environments/"+url.PathEscape("container:none")+"/notices", session); status != http.StatusNotFound {
		t.Errorf("an environment that is none: %d", status)
	}
}
