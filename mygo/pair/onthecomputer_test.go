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
	"encoding/json"
	"maps"
	"net/http"
	"net/url"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/core/env"
	"github.com/version-fox/vfox-plus/mygo/core/settings"
	"github.com/version-fox/vfox-plus/mygo/internal/testsupport"
	"github.com/version-fox/vfox-plus/mygo/pair"
)

// The vfox executable and the environment variables of an environment choose the program that its tasks start and
// what it runs with: another device does not change them, of the computer or of another environment, and a request that
// would change either changes nothing, the language and the mirror that it names neither. A device that sends back what
// it read changes the rest, and the variables of the profile of a plugin are still set from it. A paired device could
// set both, and every task afterwards started what it named.
func TestTheProgramThatRunsIsChangedOnTheComputerOnly(t *testing.T) {
	distribution := testsupport.NewFakeEnvironment(
		env.Info{ID: "wsl:Ubuntu", Kind: env.KindWSL, Name: "Ubuntu", Running: true}, testsupport.FixtureRunner(), t.TempDir())
	model := testModel(t, testsupport.FixtureRunner(), distribution)
	server := webServer(t, model)
	session := webSession(t, server)
	controller := model.Workspace().Settings
	// What the person at the computer chose in its settings: the vfox and a mirror of the computer, and those of the
	// distribution.
	computer := settings.EnvironmentSettings{
		VfoxExecutable: "/usr/bin/vfox", ExtraEnvironment: map[string]string{"VFOX_NODEJS_MIRROR": "https://npmmirror.com/mirrors/node"},
	}
	ubuntu := settings.EnvironmentSettings{
		VfoxExecutable: "/home/me/.local/bin/vfox", ExtraEnvironment: map[string]string{"GOPROXY": "https://goproxy.cn"},
	}
	controller.Update(func(current settings.AppSettings) settings.AppSettings {
		current.SetEnvironment(env.LocalID, computer)
		current.SetEnvironment("wsl:Ubuntu", ubuntu)
		return current
	})
	places := []struct{ name, path string }{
		{"the computer", "/api/settings"},
		{"another environment", "/api/environments/" + url.PathEscape("wsl:Ubuntu") + "/settings"},
	}
	chosen := controller.Settings()
	for _, place := range places {
		for name, body := range map[string]string{
			"another executable":              `{"vfoxExecutable":"/tmp/not-vfox"}`,
			"no executable, which detects it": `{"vfoxExecutable":""}`,
			"other variables":                 `{"extraEnvironment":{"LD_PRELOAD":"/tmp/not-a-library.so"}}`,
			"no variables":                    `{"extraEnvironment":{}}`,
			"the executable and the language": `{"vfoxExecutable":"/tmp/not-vfox","language":"simplifiedChinese"}`,
			"the variables and the mirror":    `{"extraEnvironment":{"GOPROXY":"https://proxy.example"},"updateMirror":"https://gh-proxy.org/"}`,
		} {
			answer := call(t, http.MethodPut, server.BaseURL()+place.path, session, body, nil)
			if answer.status != http.StatusForbidden || answer.refusal.Code != pair.CodeChangeOnComputer || answer.refusal.Error == "" {
				t.Errorf("%s, %s: got %d %s", place.name, name, answer.status, answer.body)
			}
			if now := controller.Settings(); !now.Equal(chosen) {
				t.Errorf("%s, %s: the settings changed to %+v", place.name, name, now)
			}
		}
	}

	// A client that sends back the executable and the variables that it read, as a form that holds every setting does,
	// changes the language.
	for i, place := range places {
		status, body := webGet(t, server.BaseURL()+place.path, session)
		var read map[string]any
		decodeJSON(t, body, &read)
		if status != http.StatusOK || read["vfoxExecutable"] == "" {
			t.Fatalf("%s: read %d %s", place.name, status, body)
		}
		language := []settings.LanguagePreference{settings.LanguageEnglish, settings.LanguageSimplifiedChinese}[i]
		read["language"] = string(language)
		read["vfoxExecutable"] = " " + read["vfoxExecutable"].(string) + " "
		sent, err := json.Marshal(read)
		if err != nil {
			t.Fatal(err)
		}
		if answer := call(t, http.MethodPut, server.BaseURL()+place.path, session, string(sent), nil); answer.status != http.StatusOK {
			t.Errorf("%s: sending back what was read: %d %s", place.name, answer.status, answer.body)
		}
		now := controller.Settings()
		if now.Language != language || !now.Environment(env.LocalID).Equal(computer) || !now.Environment("wsl:Ubuntu").Equal(ubuntu) {
			t.Errorf("%s: the settings are %+v", place.name, now)
		}
	}

	// The variable of the profile of a plugin, which the profile lists and checks, is set from another device: it joins
	// the variables of the computer.
	const mirror = "https://mirrors.example/node"
	if status, body := webRequest(t, http.MethodPut, server.BaseURL()+"/api/sdks/nodejs/variables", session,
		`{"key":"VFOX_NODEJS_MIRROR","value":"`+mirror+`"}`, ""); status != http.StatusOK {
		t.Fatalf("the variable of a profile: %d %s", status, body)
	}
	want := map[string]string{"VFOX_NODEJS_MIRROR": mirror}
	if got := model.Preference(); got.VfoxExecutable != computer.VfoxExecutable || !maps.Equal(got.ExtraEnvironment, want) {
		t.Errorf("the computer has %+v", got)
	}
}
