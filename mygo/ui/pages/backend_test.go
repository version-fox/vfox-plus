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

package pages

import (
	"context"
	"errors"
	"slices"
	"testing"
)

// fakeBackend shows here, and keeps the calls that it is asked for, each as "where:
// what".
type fakeBackend struct {
	here  Place
	calls []string
	err   error
}

func (b *fakeBackend) Here() Place { return b.here }

func (b *fakeBackend) Install(_ context.Context, at Place, sdk, version string) error {
	b.calls = append(b.calls, at.Environment+": install "+sdk+"@"+version)
	return b.err
}

func (b *fakeBackend) InstallMissing(_ context.Context, at Place, folder string) error {
	b.calls = append(b.calls, at.Environment+": install what "+folder+" misses")
	return b.err
}

// An action goes where the person started it: the pages may show another environment, or
// another computer, by the time that its calls run.
func TestAnActionGoesWhereItWasStarted(t *testing.T) {
	backend := &fakeBackend{here: Place{Computer: 1, Environment: "wsl:Ubuntu"}}
	action := Begin(backend)
	backend.here = Place{Computer: 1, Environment: "local"}
	project := Project{Path: "/work/app", Tools: []Tool{{Sdk: "nodejs", Required: "22.21.0", Plugin: true}}}
	if err := action.InstallTool(t.Context(), project.Tools[0]); err != nil {
		t.Fatal(err)
	}
	backend.here = Place{Computer: 2, Environment: "wsl:Ubuntu"}
	if err := action.InstallMissing(t.Context(), project); err != nil {
		t.Fatal(err)
	}
	want := []string{"wsl:Ubuntu: install nodejs@22.21.0", "wsl:Ubuntu: install what /work/app misses"}
	if !slices.Equal(backend.calls, want) {
		t.Errorf("the calls are %q, want %q", backend.calls, want)
	}
	if got := action.Place(); got != (Place{Computer: 1, Environment: "wsl:Ubuntu"}) {
		t.Errorf("the action is of %+v", got)
	}
	// What the backend answers is the answer of the action.
	backend.err = errors.New("vfox is only read")
	if err := Begin(backend).InstallTool(t.Context(), project.Tools[0]); !errors.Is(err, backend.err) {
		t.Errorf("the action failed with %v, want the error of the backend", err)
	}
}

// A version that is a path is never sent, whatever a page offers: the action asks for no
// tool that installing does not put right, and for nothing that a project misses where the
// computer would install such a version itself.
func TestAnActionSendsNothingThatThePagesRefuse(t *testing.T) {
	backend := &fakeBackend{here: Place{Environment: "local"}}
	action := Begin(backend)
	for name, tool := range map[string]Tool{
		"a version that is a path":         {Sdk: "gradle", Required: "x?/../../../../Documents", Plugin: true},
		"a plugin that is a path":          {Sdk: "../x", Required: "1.0.0"},
		"a name that the computer refuses": {Sdk: "nodejs", Required: "-x", Refused: RefusedName},
		"a version that one stands for":    {Sdk: "java", Required: "21", Plugin: true, Candidates: []string{"21.0.8-tem"}},
		"a version in effect":              {Sdk: "nodejs", Required: "22", Current: "22.21.0"},
	} {
		if err := action.InstallTool(t.Context(), tool); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: installing it ends with %v, want ErrRefused", name, err)
		}
	}
	path := Tool{Sdk: "gradle", Required: "x?/../../../../Documents", Plugin: true}
	fine := Tool{Sdk: "nodejs", Required: "22.21.0", Plugin: true}
	for name, tools := range map[string][]Tool{
		"a path that the computer does not refuse": {fine, path},
		"nothing to install":                       {{Sdk: "nodejs", Required: "22", Current: "22.21.0"}},
		"no tool":                                  nil,
	} {
		if err := action.InstallMissing(t.Context(), Project{Path: "/work/app", Tools: tools}); !errors.Is(err, ErrRefused) {
			t.Errorf("%s: installing what the project misses ends with %v, want ErrRefused", name, err)
		}
	}
	if len(backend.calls) != 0 {
		t.Errorf("the pages sent %q", backend.calls)
	}
	// A path that the computer refuses itself does not keep the others from being installed.
	path.Refused = RefusedPath
	if err := action.InstallMissing(t.Context(), Project{Path: "/work/app", Tools: []Tool{fine, path}}); err != nil {
		t.Fatal(err)
	}
	if want := []string{"local: install what /work/app misses"}; !slices.Equal(backend.calls, want) {
		t.Errorf("the calls are %q, want %q", backend.calls, want)
	}
}
