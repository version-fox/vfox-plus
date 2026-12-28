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
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/core/update"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

func updateServer(t *testing.T, version string, check func(context.Context) (update.Release, error)) (*pair.Server, string) {
	t.Helper()
	model := testModel(t, testsupport.FixtureRunner())
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace(), Version: version, CheckRelease: check})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, webSession(t, server)
}

// clockedUpdateServer is updateServer (of the version 0.1.0) with a clock that the test moves, which the times of what is read and of
// what failed go by.
func clockedUpdateServer(t *testing.T, check func(context.Context) (update.Release, error)) (*pair.Server, string, *sleepingClock) {
	t.Helper()
	model := testModel(t, testsupport.FixtureRunner())
	clock := &sleepingClock{}
	server, err := pair.NewServer(pair.WithClock(pair.Options{Workspace: model.Workspace(), Version: "0.1.0", CheckRelease: check}, clock.now))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, webSession(t, server), clock
}

// unkeptUpdateServer is updateServer (of the version 0.1.0) that keeps nothing of what GitHub answered (Options.CheckReleaseEveryTime),
// as the end-to-end build has it. It has no clock to move: nothing that it does goes by time.
func unkeptUpdateServer(t *testing.T, check func(context.Context) (update.Release, error)) (*pair.Server, string) {
	t.Helper()
	model := testModel(t, testsupport.FixtureRunner())
	server, err := pair.NewServer(pair.Options{Workspace: model.Workspace(), Version: "0.1.0", CheckRelease: check, CheckReleaseEveryTime: true})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = server.Close() })
	return server, webSession(t, server)
}

// updateVersion is the version that /api/update says is the newest, and the status that it answered.
func updateVersion(t *testing.T, server *pair.Server, session, query string) (int, string) {
	t.Helper()
	status, body := webGet(t, server.BaseURL()+"/api/update"+query, session)
	var dto pair.UpdateDTO
	decodeJSON(t, body, &dto)
	return status, dto.Version
}

// fetchBody is a GET of the device of session, whose failure is returned: for a goroutine of a test, which may not stop the test.
func fetchBody(ctx context.Context, url, session string) (int, string, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return 0, "", err
	}
	request.AddCookie(&http.Cookie{Name: "vfox-plus-session", Value: session, Secure: true, HttpOnly: true, SameSite: http.SameSiteLaxMode})
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return 0, "", err
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	return response.StatusCode, string(body), err
}

// until waits for condition for as long as a test may wait for something that is done by another goroutine.
func until(t *testing.T, what string, condition func() bool) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for !condition() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestTheNewestReleaseAndItsNotesAreSaidAsText(t *testing.T) {
	var asked atomic.Int32
	server, session, clock := clockedUpdateServer(t, func(context.Context) (update.Release, error) {
		asked.Add(1)
		return update.Release{
			Tag: "v0.2.0", Page: "https://github.com/version-fox/vfox-plus/releases/tag/v0.2.0",
			Body: "## New\r\n<!-- hidden -->\r\n- <img src=x onerror=alert(1)>\r\n",
		}, nil
	})
	status, body := webGet(t, server.BaseURL()+"/api/update", session)
	if status != http.StatusOK {
		t.Fatalf("%d %s", status, body)
	}
	var dto pair.UpdateDTO
	decodeJSON(t, body, &dto)
	if dto.Current != "0.1.0" || dto.Version != "0.2.0" || !dto.Newer || dto.Page == "" {
		t.Errorf("%+v", dto)
	}
	if len(dto.Notes) != 3 || dto.Notes[0] != "## New" || strings.Contains(body, "hidden") {
		t.Errorf("the notes are the lines that the desktop shows: %q", dto.Notes)
	}
	// What was read lately is not asked for again, unless the page asks for it, which it may once in a minute.
	webGet(t, server.BaseURL()+"/api/update", session)
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	webGet(t, server.BaseURL()+"/api/update?refresh=1", session)
	if asked.Load() != 1 {
		t.Errorf("a refresh within a minute of the look is answered from what was read: %d", asked.Load())
	}
	clock.sleep(time.Minute + time.Second)
	webGet(t, server.BaseURL()+"/api/update?refresh=1", session)
	if asked.Load() != 2 {
		t.Errorf("a refresh asks again after a minute: %d", asked.Load())
	}
	if status, _ := webGet(t, server.BaseURL()+"/api/update", ""); status != http.StatusUnauthorized {
		t.Errorf("without a session: %d", status)
	}
	if status, _ := webPost(t, server, session, "/api/update", "{}", ""); status != http.StatusMethodNotAllowed {
		t.Errorf("only a GET: %d", status)
	}
}

func TestAReleasePageThatIsNoWebAddressIsLeftOut(t *testing.T) {
	server, session := updateServer(t, "0.3.0", func(context.Context) (update.Release, error) {
		return update.Release{Tag: "v0.2.0", Page: "javascript:alert(1)"}, nil
	})
	_, body := webGet(t, server.BaseURL()+"/api/update", session)
	var dto pair.UpdateDTO
	decodeJSON(t, body, &dto)
	if dto.Page != "" || dto.Newer || dto.Notes == nil {
		t.Errorf("%+v", dto)
	}
}

func TestALookForTheReleaseThatFailsAnswersWithNoVersion(t *testing.T) {
	server, session := updateServer(t, "0.1.0", func(context.Context) (update.Release, error) { return update.Release{}, errors.New("offline") })
	status, body := webGet(t, server.BaseURL()+"/api/update", session)
	var dto pair.UpdateDTO
	decodeJSON(t, body, &dto)
	if status != http.StatusOK || dto.Version != "" || dto.Newer || dto.Current != "0.1.0" || dto.Notes == nil {
		t.Errorf("%d %s", status, body)
	}
}

// A page may have GitHub asked again, and GitHub answers a computer that sends no token sixty times in an hour, for the pages of every
// paired device: the first look in a minute is asked for, and the others are answered with what was read.
func TestARefreshAsksGitHubAtMostOnceAMinute(t *testing.T) {
	var asked atomic.Int32
	server, session, clock := clockedUpdateServer(t, func(context.Context) (update.Release, error) {
		return update.Release{Tag: fmt.Sprintf("v0.2.%d", asked.Add(1))}, nil
	})
	expect := func(query, version string, times int32) {
		t.Helper()
		if status, got := updateVersion(t, server, session, query); status != http.StatusOK || got != version || asked.Load() != times {
			t.Errorf("%q: %d, version %q after %d looks; want %q after %d", query, status, got, asked.Load(), version, times)
		}
	}
	expect("", "0.2.1", 1)
	for i := 0; i < 50; i++ {
		expect("?refresh=1", "0.2.1", 1)
	}
	// A few seconds short of the minute, so that the time that the test itself takes cannot make it one.
	clock.sleep(55 * time.Second)
	expect("?refresh=1", "0.2.1", 1)
	clock.sleep(10 * time.Second)
	expect("?refresh=1", "0.2.2", 2)
	expect("?refresh=1", "0.2.2", 2)
	// Without a refresh the page is answered with what was read until it is old.
	clock.sleep(9 * time.Minute)
	expect("", "0.2.2", 2)
	clock.sleep(2 * time.Minute)
	expect("", "0.2.3", 3)
}

// A computer that cannot reach GitHub is not asked again by each page that is opened, each of which waited as long as a look may take.
// A failed look is kept for a minute, and a refresh does not ask before that either.
func TestALookForTheReleaseThatFailedIsNotMadeAgainForAMinute(t *testing.T) {
	var asked atomic.Int32
	var reachable atomic.Bool
	server, session, clock := clockedUpdateServer(t, func(context.Context) (update.Release, error) {
		asked.Add(1)
		if !reachable.Load() {
			return update.Release{}, errors.New("offline")
		}
		return update.Release{Tag: "v0.2.0"}, nil
	})
	expect := func(query, version string, times int32) {
		t.Helper()
		if status, got := updateVersion(t, server, session, query); status != http.StatusOK || got != version || asked.Load() != times {
			t.Errorf("%q: %d, version %q after %d looks; want %q after %d", query, status, got, asked.Load(), version, times)
		}
	}
	for i := 0; i < 10; i++ {
		expect("", "", 1)
	}
	expect("?refresh=1", "", 1)
	clock.sleep(55 * time.Second)
	expect("", "", 1)
	// The look is made again once the minute is over, and what it finds is kept as what is read.
	reachable.Store(true)
	clock.sleep(10 * time.Second)
	expect("", "0.2.0", 2)
	expect("", "0.2.0", 2)
}

// The requests that come while GitHub is asked wait for that look, and do not ask again: a host that does not answer made each of them
// ask in its turn, and wait for it as long as the first did.
func TestTheRequestsThatComeWhileGitHubIsAskedWaitForOneLook(t *testing.T) {
	var asked atomic.Int32
	answer := make(chan struct{})
	server, session, _ := clockedUpdateServer(t, func(context.Context) (update.Release, error) {
		asked.Add(1)
		<-answer
		return update.Release{}, errors.New("offline")
	})
	const pages = 6
	type result struct {
		status  int
		version string
		err     error
	}
	results := make(chan result, pages)
	for i := 0; i < pages; i++ {
		go func() {
			status, body, err := fetchBody(context.Background(), server.BaseURL()+"/api/update", session)
			var dto pair.UpdateDTO
			if err == nil {
				err = json.Unmarshal([]byte(body), &dto)
			}
			results <- result{status, dto.Version, err}
		}()
	}
	until(t, "the look to begin", func() bool { return asked.Load() >= 1 })
	// The other pages come while it is under way, and the look is not answered until every one of them waits for it: a page that came
	// after it was answered would find that it failed, which is kept, and would not have waited for anything.
	until(t, "every page to wait for the look", func() bool { return pair.WaitingForTheRelease(server) == pages })
	close(answer)
	for i := 0; i < pages; i++ {
		if one := <-results; one.err != nil || one.status != http.StatusOK || one.version != "" {
			t.Errorf("a page got %d %q %v", one.status, one.version, one.err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("GitHub was asked %d times by %d pages, want once", asked.Load(), pages)
	}
}

// A page that gives up does not end the look that the others wait for, nor does it end it as a failure that is kept for them.
func TestAPageThatGivesUpDoesNotEndTheLookForTheOthers(t *testing.T) {
	var asked atomic.Int32
	answer := make(chan struct{})
	server, session, _ := clockedUpdateServer(t, func(ctx context.Context) (update.Release, error) {
		asked.Add(1)
		select {
		case <-answer:
			return update.Release{Tag: "v0.2.0"}, nil
		case <-ctx.Done():
			return update.Release{}, ctx.Err()
		}
	})
	// The first page gives up once it waits for the look, and the server has seen it go: the look that it began is then under way with
	// no request that is its own.
	first, cancel := context.WithCancel(context.Background())
	defer cancel()
	gaveUp := make(chan error, 1)
	go func() {
		_, _, err := fetchBody(first, server.BaseURL()+"/api/update", session)
		gaveUp <- err
	}()
	until(t, "the first page to wait for the look", func() bool { return pair.WaitingForTheRelease(server) == 1 })
	cancel()
	until(t, "the first page to be gone from the wait", func() bool { return pair.WaitingForTheRelease(server) == 0 })
	if err := <-gaveUp; err == nil {
		t.Fatal("the page that gives up is answered")
	}
	type result struct {
		status int
		body   string
		err    error
	}
	second := make(chan result, 1)
	go func() {
		status, body, err := fetchBody(context.Background(), server.BaseURL()+"/api/update", session)
		second <- result{status, body, err}
	}()
	// The look is not answered until the other page waits for it: one that came after would read what the look kept, and would not
	// have shared it.
	until(t, "the other page to wait for the look", func() bool { return pair.WaitingForTheRelease(server) == 1 })
	close(answer)
	one := <-second
	var dto pair.UpdateDTO
	if one.err != nil || one.status != http.StatusOK || json.Unmarshal([]byte(one.body), &dto) != nil || dto.Version != "0.2.0" {
		t.Errorf("the other page got %d %s %v", one.status, one.body, one.err)
	}
	if asked.Load() != 1 {
		t.Errorf("GitHub was asked %d times", asked.Load())
	}
}

// A build whose scenarios serve a release of their own and change it between two questions has GitHub asked for every request: what a
// look found is kept for no page that comes after it, a failure no more than a release, and a page may ask again as often as it likes.
// The other builds answer all of that from what was kept, for ten minutes, for a minute, and once a minute (the tests above).
func TestAServerThatKeepsNothingOfTheReleaseAsksGitHubForEveryRequest(t *testing.T) {
	var asked atomic.Int32
	var serving atomic.Pointer[update.Release] // nil while GitHub cannot be reached.
	server, session := unkeptUpdateServer(t, func(context.Context) (update.Release, error) {
		asked.Add(1)
		if release := serving.Load(); release != nil {
			return *release, nil
		}
		return update.Release{}, errors.New("offline")
	})
	expect := func(query, version string, times int32) {
		t.Helper()
		if status, got := updateVersion(t, server, session, query); status != http.StatusOK || got != version || asked.Load() != times {
			t.Errorf("%q: %d, version %q after %d looks; want %q after %d", query, status, got, asked.Load(), version, times)
		}
	}
	publish := func(tag string) { serving.Store(&update.Release{Tag: tag}) }
	// GitHub cannot be reached: the page that comes after is not told of the failure that the one before met.
	expect("", "", 1)
	expect("", "", 2)
	// A release comes out, and the next page has it without a minute that has to go by for the failure to be old.
	publish("v0.2.0")
	expect("", "0.2.0", 3)
	expect("", "0.2.0", 4)
	// A newer one comes out, and the next page has that one and not the one that was read.
	publish("v0.3.0")
	expect("", "0.3.0", 5)
	// A refresh is asked for as often as a page likes: none is turned into what was kept for being too soon after the last.
	for i := int32(0); i < 20; i++ {
		expect("?refresh=1", "0.3.0", 6+i)
	}
	// GitHub cannot be reached again: the release that was read is not what the page after is told of.
	serving.Store(nil)
	expect("", "", 26)
	expect("?refresh=1", "", 27)
}

// A server that keeps nothing still shares the look that is under way, as every server does: the requests that come while GitHub is
// asked wait for that one look, and the first one that comes once it is over asks again, as nothing of what it found is kept.
func TestAServerThatKeepsNothingOfTheReleaseStillSharesTheLookThatIsUnderWay(t *testing.T) {
	var asked atomic.Int32
	answer := make(chan struct{})
	server, session := unkeptUpdateServer(t, func(context.Context) (update.Release, error) {
		if asked.Add(1) == 1 {
			<-answer
		}
		return update.Release{Tag: "v0.2.0"}, nil
	})
	const pages = 6
	type result struct {
		status  int
		version string
		err     error
	}
	results := make(chan result, pages)
	for i := 0; i < pages; i++ {
		go func() {
			status, body, err := fetchBody(context.Background(), server.BaseURL()+"/api/update", session)
			var dto pair.UpdateDTO
			if err == nil {
				err = json.Unmarshal([]byte(body), &dto)
			}
			results <- result{status, dto.Version, err}
		}()
	}
	until(t, "the look to begin", func() bool { return asked.Load() >= 1 })
	// The look is not answered until every page waits for it: a page that came after it was over would have asked again.
	until(t, "every page to wait for the look", func() bool { return pair.WaitingForTheRelease(server) == pages })
	close(answer)
	for i := 0; i < pages; i++ {
		if one := <-results; one.err != nil || one.status != http.StatusOK || one.version != "0.2.0" {
			t.Errorf("a page got %d %q %v", one.status, one.version, one.err)
		}
	}
	if asked.Load() != 1 {
		t.Errorf("GitHub was asked %d times by %d pages that came while it was asked, want once", asked.Load(), pages)
	}
	if status, version := updateVersion(t, server, session, ""); status != http.StatusOK || version != "0.2.0" || asked.Load() != 2 {
		t.Errorf("the page that came after the look: %d, version %q after %d looks, want 0.2.0 after 2", status, version, asked.Load())
	}
}

// The server for other devices, whose pages a gateway shows, is the one that the host tells how to ask for the newest release: it keeps
// what GitHub answered as every server does unless the host says that nothing is to be kept, and then asks for every request.
func TestTheServerForOtherDevicesKeepsWhatGitHubAnsweredUnlessTheHostIsToldNotTo(t *testing.T) {
	for _, test := range []struct {
		name         string
		keepsNothing bool
		want         []string // the versions that two requests are told.
		looks        int32    // how many times GitHub is asked for them.
	}{
		{"a host that is told nothing", false, []string{"0.2.1", "0.2.1"}, 1},
		{"a host that is told to keep nothing", true, []string{"0.2.1", "0.2.2"}, 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			var asked atomic.Int32
			f := newHostWith(t, pair.HostOptions{
				Addresses: func() []string { return []string{"192.0.2.17"} },
				Version:   "0.1.0",
				CheckRelease: func(context.Context) (update.Release, error) {
					return update.Release{Tag: fmt.Sprintf("v0.2.%d", asked.Add(1))}, nil
				},
				CheckReleaseEveryTime: test.keepsNothing,
			})
			port := testsupport.FreePort(t)
			f.set(func(s *settings.AppSettings) { s.WebRemote, s.WebPort = true, port })
			f.host.Start()
			session := deviceOf(t, f, port)
			var got []string
			for range test.want {
				status, body := tlsRequest(t, http.MethodGet, loopback(port)+"/api/update", session, "")
				var dto pair.UpdateDTO
				decodeJSON(t, body, &dto)
				if status != http.StatusOK {
					t.Fatalf("got %d: %s", status, body)
				}
				got = append(got, dto.Version)
			}
			if strings.Join(got, " ") != strings.Join(test.want, " ") || asked.Load() != test.looks {
				t.Errorf("the versions that two requests were told are %v after %d looks, want %v after %d", got, asked.Load(), test.want, test.looks)
			}
		})
	}
}
