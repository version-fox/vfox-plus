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

package remote

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/notice"
	"github.com/version-fox/vfox-plus/mygo/core/vfox"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// noticeIDs are the IDs of notices, in their order.
func noticeIDs(list []notice.Notice) []string {
	ids := make([]string, len(list))
	for i, n := range list {
		ids[i] = n.ID
	}
	return ids
}

// noticesUntil asks for the notices until ok says that they are those that the test waits for: the computer decides them
// from what its pages have loaded, which loads in the background.
func noticesUntil(t *testing.T, client *Client, what string, ok func(Notices) bool) Notices {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		got, err := client.Notices(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		if ok(got) {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("the notices never were %s: %+v", what, got)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// The notices are what the computer decides from what its pages have loaded: a project that misses versions, which is the
// worst, and the findings of the health check, each with what can be done about it. Marking them changes them for every
// device, and the answer names what it changed, which the opposite mark undoes.
func TestTheNoticesAreReadAndMarkedAsTheComputerSaysThem(t *testing.T) {
	folder := projectFolder(t)
	container := testsupport.NewFakeEnvironment(
		env.Info{ID: "container:aaaaaaaaaaaa", Kind: env.KindContainer, Name: "app", Project: folder, Running: true},
		testsupport.FixtureRunner(), t.TempDir())
	s := startServer(t, container)
	client, rec := s.paired(t)
	ctx := t.Context()

	// Nothing has asked for the health of vfox, or for a project: nothing is known to need attention.
	none, err := client.Notices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Notices](t, rec)
	if len(none.Notices) != 0 || none.Unread != 0 || none.Changed == nil || len(none.Changed) != 0 {
		t.Fatalf("the notices before the pages load: %+v", none)
	}

	// What the pages load is what the notices are made of.
	if _, err := client.Doctor(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := client.AddProject(ctx, folder); err != nil {
		t.Fatal(err)
	}
	listed := noticesUntil(t, client, "a project and two findings", func(n Notices) bool { return len(n.Notices) == 3 })
	strictly[Notices](t, rec)
	if listed.Unread != 3 || len(listed.Changed) != 0 {
		t.Fatalf("%+v", listed)
	}
	project, drift, alias := listed.Notices[0], listed.Notices[1], listed.Notices[2]
	if project.ID != "project:"+folder || project.Kind != notice.KindProject || project.Severity != notice.SeverityError || project.Name != "app" ||
		project.State != notice.StateNew || project.First.IsZero() || len(project.Missing) != 2 || project.Missing[0] != (notice.Missing{Sdk: "golang", Required: "1.27.0"}) {
		t.Errorf("the project: %+v", project)
	}
	if drift.Kind != notice.KindFinding || drift.Finding == nil || drift.Finding.ID != vfox.FindingDrift || drift.Finding.Action != vfox.ActionReinstall ||
		drift.Finding.Detail["head"] != "a -> b" || drift.State != notice.StateNew {
		t.Errorf("the finding that drifted: %+v", drift)
	}
	if alias.Finding == nil || alias.Finding.ID != vfox.FindingAliasDangling || alias.Finding.Action != vfox.ActionUnsetAlias || alias.Finding.Alias != "old" ||
		alias.ID != "finding:alias.dangling:nodejs@18.0.0:old" {
		t.Errorf("the finding of the alias: %+v", alias)
	}

	// A mark answers what it changed: a notice that is not there, or that is read already, is no change. What is read goes
	// after those that are new, however bad it is.
	marked, err := client.MarkNotices(ctx, MarkRead, []string{project.ID, "no-such-notice"}, false)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Notices](t, rec)
	if !slices.Equal(marked.Changed, []string{project.ID}) || marked.Unread != 2 || marked.Notices[2].ID != project.ID ||
		marked.Notices[2].State != notice.StateRead || marked.Notices[2].Read.IsZero() {
		t.Fatalf("after the project was read: %+v", marked)
	}
	again, err := client.MarkNotices(ctx, MarkRead, []string{project.ID}, false)
	if err != nil || len(again.Changed) != 0 || again.Unread != 2 {
		t.Errorf("a notice that was read is marked again: %+v, %v", again, err)
	}
	// Those that are new, at once, and put back by the IDs that the answer named.
	all, err := client.MarkNotices(ctx, MarkRead, nil, true)
	if err != nil {
		t.Fatal(err)
	}
	strictly[Notices](t, rec)
	if len(all.Changed) != 2 || all.Unread != 0 || slices.Contains(all.Changed, project.ID) {
		t.Fatalf("after all were read: %+v", all)
	}
	undone, err := client.MarkNotices(ctx, MarkUnread, all.Changed, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(undone.Changed) != 2 || undone.Unread != 2 {
		t.Fatalf("after the undo: %+v", undone)
	}
	one, err := client.MarkNotices(ctx, MarkUnread, []string{project.ID}, false)
	if err != nil || !slices.Equal(one.Changed, []string{project.ID}) || one.Unread != 3 || !slices.Equal(noticeIDs(one.Notices), noticeIDs(listed.Notices)) {
		t.Errorf("after the project is new again: %+v, %v", one, err)
	}
	// The marks are the computer's, not the phone's: a read of the notices says them as they stand there.
	if got, err := client.Notices(ctx); err != nil || got.Unread != 3 {
		t.Errorf("the notices that were marked and put back: %+v, %v", got, err)
	}
}

// The computer refuses a mark that says nothing it can do, with the codes that it gives its other refusals, and a phone that
// it does not know has no notices to see.
func TestTheComputerRefusesWhatItCannotMark(t *testing.T) {
	s := startServer(t)
	client, _ := s.paired(t)
	ctx := t.Context()
	for name, c := range map[string]struct {
		action string
		ids    []string
		all    bool
		code   string
	}{
		"an action that is none":     {"clear", []string{"system"}, false, pair.CodeInvalidRequest},
		"no action":                  {"", []string{"system"}, false, pair.CodeInvalidRequest},
		"all of those to be new":     {MarkUnread, nil, true, pair.CodeInvalidRequest},
		"no notices":                 {MarkRead, nil, false, pair.CodeMissingFields},
		"no notices that are listed": {MarkRead, []string{}, false, pair.CodeMissingFields},
	} {
		_, err := client.MarkNotices(ctx, c.action, c.ids, c.all)
		var refused *APIError
		if !errors.As(err, &refused) || refused.Status != http.StatusBadRequest || refused.Code != c.code || refused.Message == "" {
			t.Errorf("%s: %v, want a refusal 400 with the code %s", name, err, c.code)
		}
	}
	unpaired, _ := s.client(t, "")
	if _, err := unpaired.Notices(ctx); !errors.Is(err, ErrUnpaired) {
		t.Errorf("the notices of a phone that is not paired: %v", err)
	}
	if _, err := unpaired.MarkNotices(ctx, MarkRead, nil, true); !errors.Is(err, ErrUnpaired) {
		t.Errorf("the marks of a phone that is not paired: %v", err)
	}
}

// Each environment has notices of its own, which its route reaches, and the events say which of them changed: the machine of
// the computer has none to name, and the others name themselves. What a phone marks is told to every device that listens, the
// phone itself included.
func TestTheEventsTellOfTheNoticesOfEachEnvironment(t *testing.T) {
	inside := testsupport.FixtureRunner().On("doctor --json", testsupport.FixtureOutput("doctor-json-system-not-activated", 1))
	const id = "container:0123456789ab"
	container := testsupport.NewFakeEnvironment(env.Info{ID: id, Kind: env.KindContainer, Name: "box", Running: true}, inside, t.TempDir())
	s := startServer(t, container)
	client, _ := s.paired(t)
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	events := make(chan string, 64)
	go func() { _ = client.Events(ctx, func(kind, environment string) { events <- kind + " " + environment }) }()
	await := func(want string) {
		t.Helper()
		deadline := time.After(10 * time.Second)
		for {
			select {
			case got := <-events:
				if got == want {
					return
				}
			case <-deadline:
				t.Fatalf("no event %q", want)
			}
		}
	}
	await(EventHello + " ")

	scoped := client.In(id)
	if _, err := scoped.Doctor(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	await(EventNotices + " " + id)
	listed, err := scoped.Notices(ctx)
	if err != nil || len(listed.Notices) != 4 || listed.Unread != 4 {
		t.Fatalf("the notices of the container: %+v, %v", listed, err)
	}
	if machine, err := client.Notices(ctx); err != nil || len(machine.Notices) != 0 {
		t.Fatalf("the notices of the machine have those of the container: %+v, %v", machine, err)
	}
	marked, err := scoped.MarkNotices(ctx, MarkRead, nil, true)
	if err != nil || len(marked.Changed) != 4 || marked.Unread != 0 {
		t.Fatalf("all read in the container: %+v, %v", marked, err)
	}
	await(EventNotices + " " + id)

	// The machine reads its own.
	if _, err := client.Doctor(ctx, "", ""); err != nil {
		t.Fatal(err)
	}
	await(EventNotices + " ")
	if _, err := client.MarkNotices(ctx, MarkRead, nil, true); err != nil {
		t.Fatal(err)
	}
	await(EventNotices + " ")
	if got, err := scoped.Notices(ctx); err != nil || got.Unread != 0 {
		t.Errorf("the container after the machine was read: %+v, %v", got, err)
	}
	if _, err := client.In("container:none").Notices(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("the notices of an environment that is not listed: %v", err)
	}
}

// A computer with an older vfox+ has no such route and answers 404, which the phone says in its words and does not work out
// the notices for itself; the calls of an environment go to its route, and a mark says what it marks as the computer reads it.
func TestAComputerWithoutNoticesAnswersNotFound(t *testing.T) {
	type call struct{ method, path, body string }
	var (
		mu    sync.Mutex
		calls []call
	)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		body, _ := io.ReadAll(request.Body)
		mu.Lock()
		calls = append(calls, call{request.Method, request.URL.Path, string(body)})
		mu.Unlock()
		http.NotFound(writer, request)
	}))
	defer server.Close()
	base, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	client, err := New(base, nil, "pretend")
	if err != nil {
		t.Fatal(err)
	}
	ctx := t.Context()
	if _, err := client.Notices(ctx); !errors.Is(err, ErrNotFound) {
		t.Errorf("the notices of an older computer: %v, want ErrNotFound", err)
	}
	if _, err := client.In("wsl:Ubuntu").MarkNotices(ctx, MarkRead, nil, true); !errors.Is(err, ErrNotFound) {
		t.Errorf("a mark of an older computer: %v, want ErrNotFound", err)
	}
	if _, err := client.In(LocalEnvironment).MarkNotices(ctx, MarkUnread, []string{"system", "project:/p"}, false); !errors.Is(err, ErrNotFound) {
		t.Errorf("a mark of an older computer: %v, want ErrNotFound", err)
	}
	want := []call{
		{http.MethodGet, "/api/notices", ""},
		{http.MethodPost, "/api/environments/wsl:Ubuntu/notices", `{"action":"read","all":true}`},
		{http.MethodPost, "/api/notices", `{"action":"unread","ids":["system","project:/p"]}`},
	}
	mu.Lock()
	defer mu.Unlock()
	if len(calls) != len(want) {
		t.Fatalf("the calls are %+v, want %+v", calls, want)
	}
	for i, c := range calls {
		var got, wanted any
		if c.body != "" {
			if err := json.Unmarshal([]byte(c.body), &got); err != nil {
				t.Fatalf("the body of call %d is no JSON: %q", i, c.body)
			}
			_ = json.Unmarshal([]byte(want[i].body), &wanted)
		}
		if c.method != want[i].method || c.path != want[i].path || !equalJSON(got, wanted) {
			t.Errorf("call %d is %+v, want %+v", i, c, want[i])
		}
	}
}

// equalJSON reports whether two decoded JSON values are the same.
func equalJSON(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}
