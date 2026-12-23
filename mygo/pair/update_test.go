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
	"errors"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"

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

func TestTheNewestReleaseAndItsNotesAreSaidAsText(t *testing.T) {
	var asked atomic.Int32
	server, session := updateServer(t, "0.1.0", func(context.Context) (update.Release, error) {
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
	// What was read lately is not asked for again, unless the page asks for it.
	webGet(t, server.BaseURL()+"/api/update", session)
	if asked.Load() != 1 {
		t.Errorf("asked %d times", asked.Load())
	}
	webGet(t, server.BaseURL()+"/api/update?refresh=1", session)
	if asked.Load() != 2 {
		t.Errorf("a refresh asks again: %d", asked.Load())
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
