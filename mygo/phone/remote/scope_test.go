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
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// The routes that each environment of a computer has (mygo/pair/environments.go) are those that a client for an environment asks of
// that environment, as the web interface does (web/src/scope.test.ts): one that is left out asks the computer about its own, so that
// what was to be done elsewhere is done there.
func TestAClientOfAnEnvironmentAsksEveryRouteOfItThere(t *testing.T) {
	source, err := os.ReadFile(filepath.Join("..", "..", "pair", "environments.go"))
	if err != nil {
		t.Fatal(err)
	}
	routes := regexp.MustCompile(`environment\.HandleFunc\("(/api/[^"]*)"`).FindAllStringSubmatch(string(source), -1)
	if len(routes) < 20 {
		t.Fatalf("read %d routes of an environment, which are more", len(routes))
	}
	for _, match := range routes {
		route := match[1]
		switch {
		case route == "/api/" || route == "/api/tasks/":
			// The first answers what there is no route for. A task is asked for by its number, which the computer gives once.
			continue
		case strings.HasSuffix(route, "/"):
			route += "nodejs/versions"
		}
		if got, want := environmentPath("wsl:Ubuntu", route), "/api/environments/wsl:Ubuntu"+strings.TrimPrefix(route, "/api"); got != want {
			t.Errorf("%s is asked at %s, want %s", route, got, want)
		}
	}
}
