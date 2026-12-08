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

import (
	"context"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// formField is the text field named name of the frame.
func formField(t *testing.T, root *Root, tt *ui.Tester, name string) textField {
	t.Helper()
	for _, n := range nodes(root, tt) {
		if n.Role == kit.RoleTextField && n.Name == name {
			return textField{t: t, tt: tt, node: n}
		}
	}
	t.Fatalf("no field %q: %q", name, shownTexts(root, tt))
	return textField{}
}

// refuse makes the computer refuse the requests of route with why, or accept them
// again where why is "".
func (f *sdkFake) refuse(route, why string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if why == "" {
		delete(f.Fail, route)
		return
	}
	f.Fail[route] = sdkFailure{Status: http.StatusBadRequest, Message: why}
}

// refuseWith is refuse as a computer of this version does: with the code of the refusal, and the values
// that its message names, besides the message, which is in English.
func (f *sdkFake) refuseWith(route, why, code string, params map[string]string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Fail[route] = sdkFailure{Status: http.StatusBadRequest, Message: why, Code: code, Params: params}
}

// Each dialog that sends what a person typed stays until the computer accepts it: where
// the computer refuses, the dialog says why, in the computer's words, and keeps what was
// typed.
func TestADialogStaysUntilTheComputerAcceptsWhatItSends(t *testing.T) {
	const reason = "go already has a version 1.22.0 installed: uninstall it first, or choose another name."
	english := func(key string) string { return i18n.TextIn(i18n.English, key) }
	forms := map[string]struct {
		route  string
		open   func(r *Root)
		fields map[string]string
		send   string
	}{
		"install by name": {
			"POST /api/tasks", func(r *Root) { r.availOpenInstallName(r.env, "go", nil, "") },
			map[string]string{english("installNameField"): "1.22.0"}, "versionInstall",
		},
		"link": {
			"POST /api/tasks", func(r *Root) { r.availOpenLink(r.env, "go") },
			map[string]string{english("linkVersionField"): "1.22.0", english("linkPathField"): "/usr/local/go"}, "linkConfirm",
		},
		"alias": {
			"POST /api/tasks", func(r *Root) { r.sdkOpenAlias("go", "1.22.0") },
			map[string]string{english("aliasField"): "latest"}, "aliasConfirm",
		},
		"plugin source": {
			"POST /api/plugins", func(r *Root) { r.pluginsOpenAdd(r.env) },
			map[string]string{english("phoneSourceUrl"): "https://example.com/x.zip", english("phoneAliasLabel"): "x"}, "pluginsCustomConfirm",
		},
		"vfox config": {
			"PUT /api/config", func(r *Root) { r.settingsEditConfig(kit.Ctx{Env: r.env}, "proxy.url", "") },
			map[string]string{"proxy.url": "http://proxy:3128"}, "actionSave",
		},
		"add a tool": {
			"POST /api/tasks", func(r *Root) { r.openAddTool("/work/app") }, nil, "projectsAddTool",
		},
	}
	for _, name := range slices.Sorted(maps.Keys(forms)) {
		form := forms[name]
		t.Run(name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.Projects = &remote.Projects{Projects: []remote.Project{{Path: "/work/app", Name: "app", File: true}}}
			fake.refuse(form.route, reason)
			root := sdkRoot(t, fake)
			tt := sdkWindow(t, root)
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})
			form.open(root)
			sdkSettle(tt)
			for field, text := range form.fields {
				formField(t, root, tt, field).Fill(text, false)
				sdkSettle(tt)
			}
			press(t, root, tt, "", english(form.send))
			sdkWait(t, tt, "the dialog does not say why the computer refused", func() bool { return sdkHasText(tt, reason) })
			if !root.env.HasDialog() {
				t.Fatalf("the dialog closed: %q", tt.Texts())
			}
			for field, text := range form.fields {
				if got := formField(t, root, tt, field).Value(); got != text {
					t.Errorf("the field %q holds %q after the refusal, want %q", field, got, text)
				}
			}
			sdkShot(t, tt, "refused-"+strings.ReplaceAll(name, " ", "-"))
			fake.refuse(form.route, "")
			press(t, root, tt, "", english(form.send))
			sdkWait(t, tt, "the dialog does not close once the computer accepts", func() bool { return !root.env.HasDialog() })
			method, path, _ := strings.Cut(form.route, " ")
			if sent := fake.Requests(method, path); len(sent) != 2 {
				t.Errorf("the computer received %d requests, want 2: %v", len(sent), sent)
			}
		})
	}
}

// A plugin file that the computer refuses keeps the dialog, with why and the alias that
// was typed.
func TestARefusedPluginFileSaysWhyInItsDialog(t *testing.T) {
	fake := sdkDetailFake(t)
	const reason = "the archive holds no plugin"
	fake.refuse("POST /api/plugins", reason)
	root := sdkRoot(t, fake)
	root.pickFile = func(context.Context) (string, error) { return pluginFile(t, "demo.zip", "PK"), nil }
	tt := sdkWindow(t, root)
	root.pluginsOpenAdd(root.env)
	sdkSettle(tt)
	formField(t, root, tt, i18n.TextIn(i18n.English, "phoneAliasLabel")).Fill("demo", false)
	sdkSettle(tt)
	press(t, root, tt, "", i18n.TextIn(i18n.English, "phoneChooseFile"))
	sdkWait(t, tt, "the dialog does not say why the file was refused", func() bool { return sdkHasText(tt, reason) })
	if got := formField(t, root, tt, i18n.TextIn(i18n.English, "phoneAliasLabel")).Value(); !root.env.HasDialog() || got != "demo" {
		t.Errorf("the dialog holds the alias %q (open %v), want demo", got, root.env.HasDialog())
	}
}

// A task that a page queues without a dialog, and that the computer refuses, says why
// in the computer's words.
func TestARefusedTaskSaysWhy(t *testing.T) {
	fake := sdkDetailFake(t)
	const reason = "go@1.21.0 is used by the project /work/app"
	fake.refuse("POST /api/tasks", reason)
	root := sdkRoot(t, fake)
	tt := sdkWindow(t, root)
	root.sdkConfirmUninstall("go", "1.21.0")
	sdkSettle(tt)
	press(t, root, tt, "", i18n.TextIn(i18n.English, "versionUninstall"))
	sdkWaitText(t, tt, reason)
	if sdkHasText(tt, i18n.TextIn(i18n.English, "phoneErrRejected")) {
		t.Errorf("the refusal is said twice: %q", tt.Texts())
	}
}

// dialogCallState is what the call of a dialog says once it ended: whether it runs, why
// it did not do what was asked, and whether it closed its dialog, as accepted or as
// dismissed with the connection.
type dialogCallState struct {
	busy            bool
	problem         string
	done, dismissed bool
	closed          bool
}

// What becomes of the call of a dialog, by the error that it ended with.
func TestACallOfADialog(t *testing.T) {
	refusal := &remote.APIError{Status: http.StatusBadRequest, Message: "no"}
	end := func(gone bool, err error) (dialogCallState, string, error) {
		form := newDialogCall()
		closed := false
		form.close = func() { closed = true }
		if !form.begin() || form.begin() {
			t.Fatal("a call that runs is not the only one")
		}
		if gone {
			form.leave()
		}
		said, notice := form.end(err)
		state := dialogCallState{
			busy: form.busy.Peek(), problem: form.problem.Peek(), done: form.done, dismissed: form.dismissed, closed: closed,
		}
		if closed != (state.done || state.dismissed) {
			t.Errorf("a call that ended with %v closed its dialog: %v", err, closed)
		}
		return state, said, notice
	}
	if state, said, notice := end(false, nil); !state.done || notice != nil || said != "" {
		t.Errorf("accepted: %+v %v %q", state, notice, said)
	}
	if state, said, notice := end(false, refusal); state.problem != "no" || state.done || notice != nil || said != "" {
		t.Errorf("refused: %+v %v %q", state, notice, said)
	}
	if state, said, notice := end(true, refusal); state.problem != "" || notice != nil || said != "no" {
		t.Errorf("refused once the dialog is gone: %+v %v %q", state, notice, said)
	}
	for _, err := range []error{context.Canceled, errNothingDone} {
		if state, said, notice := end(false, err); state.busy || state.done || state.problem != "" || notice != nil || said != "" {
			t.Errorf("%v: %+v %v %q", err, state, notice, said)
		}
	}
	if state, _, notice := end(false, remote.ErrUnpaired); !state.dismissed || !errors.Is(notice, remote.ErrUnpaired) {
		t.Errorf("unpaired: %+v %v", state, notice)
	}
	form := newDialogCall()
	form.problem.Set("no")
	form.edited()
	if form.problem.Peek() != "" {
		t.Error("what is typed does not take the reason away")
	}
}

// A version that is a path is not asked of the computer: the dialog that installs by a name says why,
// in the words of the desktop and in either language, keeps what was typed and the dialog open, and
// sends nothing; a name that is not a path goes at once.
func TestTheInstallByNameDialogRefusesAVersionThatIsAPath(t *testing.T) {
	for _, language := range []i18n.Language{i18n.English, i18n.Chinese} {
		t.Run(string(language), func(t *testing.T) {
			fake := sdkDetailFake(t)
			root := sdkRoot(t, fake)
			i18n.SetLanguage(language)
			tt := sdkWindow(t, root)
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})
			root.availOpenInstallName(root.env, "go", nil, "")
			sdkSettle(tt)
			message := i18n.TextIn(language, "installNameInvalid")
			field, install := i18n.TextIn(language, "installNameField"), i18n.TextIn(language, "versionInstall")
			for _, name := range []string{"/", "\\", ".", "..", "  ..  ", "../x", "a/b", "a\\b", "x/../../../../Documents"} {
				formField(t, root, tt, field).Fill(name, false)
				sdkSettle(tt)
				if sdkHasText(tt, message) {
					t.Errorf("the dialog refuses %q before it is sent: %q", name, tt.Texts())
				}
				press(t, root, tt, "", install)
				sdkWait(t, tt, "the dialog does not refuse "+name, func() bool { return sdkHasText(tt, message) })
				if !root.env.HasDialog() {
					t.Fatalf("the dialog closed on %q: %q", name, tt.Texts())
				}
				if got := formField(t, root, tt, field).Value(); got != name {
					t.Errorf("the field holds %q after the refusal of %q", got, name)
				}
			}
			sdkSettle(tt)
			if sent := fake.Requests("POST", "/api/tasks"); len(sent) != 0 {
				t.Fatalf("the computer received %d requests for names that are paths: %v", len(sent), sent)
			}
			sdkShot(t, tt, "install-by-name-refused-"+string(language))

			formField(t, root, tt, field).Fill("1.22.0", false)
			sdkSettle(tt)
			press(t, root, tt, "", install)
			sdkWait(t, tt, "the dialog does not close once a name that is not a path is sent", func() bool { return !root.env.HasDialog() })
			sent := fake.Requests("POST", "/api/tasks")
			if len(sent) != 1 || !strings.Contains(sent[0].Body, `"1.22.0"`) {
				t.Errorf("the computer received %v, want the install of 1.22.0 and nothing else", sent)
			}
		})
	}
}

// The refusal of a name that is a path is within the budgets of the census in the windows of the
// phones, with large text and in Chinese: it says more than the refusal that it replaced.
func TestTheRefusalOfAVersionNameIsWithinTheBudgetsOfTheCensus(t *testing.T) {
	for _, window := range censusWindows(phoneWindows...) {
		t.Run(window.String(), func(t *testing.T) {
			fake := sdkDetailFake(t)
			root := sdkRoot(t, fake)
			i18n.SetLanguage(window.language)
			root.env.Reg.CollectText = true
			tt := newTesterWith(t, root, float32(window.width), float32(window.height), ui.TesterOptions{
				Preferences: ui.Preferences{TextScale: window.scale, ReduceMotion: true}, Dark: window.dark,
			})
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})
			root.availOpenInstallName(root.env, "go", nil, "x/../../../../Documents")
			settle(tt)
			press(t, root, tt, "", i18n.Text("versionInstall"))
			sdkWait(t, tt, "the dialog does not refuse the name", func() bool { return sdkHasText(tt, i18n.Text("installNameInvalid")) })
			censusScrolled(t, root, tt, window, "install-by-name-refused")
		})
	}
}

// A computer that gives the code of a refusal, and the values of its message, is said in the language of the
// phone, in the dialog, in the snack bar of a task that a page queues and where the computer refuses a
// port; the message that it wrote, in English, is shown for a code that the phone has no words for and for an
// answer that has none, such as that of a computer from before the codes.
func TestARefusalIsSaidInTheLanguageOfThePhone(t *testing.T) {
	const english = "The computer's own words, in English."
	for _, tc := range []struct {
		name     string
		language i18n.Language
		code     string
		params   map[string]string
		want     string
	}{
		{"a code in English", i18n.English, "invalidVersion", map[string]string{"version": "x y"}, "vfox takes no version called x y."},
		{"a code in Chinese", i18n.Chinese, "invalidVersion", map[string]string{"version": "x y"}, "vfox 不接受名为 x y 的版本。"},
		{"a code that is new", i18n.Chinese, "somethingNew", map[string]string{"x": "y"}, english},
		{"no code", i18n.Chinese, "", nil, english},
		{"a value that is lacking", i18n.Chinese, "invalidVersion", nil, english},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := sdkDetailFake(t)
			fake.refuseWith("POST /api/tasks", english, tc.code, tc.params)
			root := sdkRoot(t, fake)
			i18n.SetLanguage(tc.language)
			tt := sdkWindow(t, root)
			sdkWait(t, tt, "the inventory is not read", func() bool {
				_, loaded := root.Service().Inventory().Value()
				return loaded
			})

			// In the dialog, under the first field.
			root.availOpenInstallName(root.env, "go", nil, "")
			sdkSettle(tt)
			formField(t, root, tt, i18n.TextIn(tc.language, "installNameField")).Fill("1.22.0", false)
			sdkSettle(tt)
			press(t, root, tt, "", i18n.TextIn(tc.language, "versionInstall"))
			sdkWait(t, tt, "the dialog does not say why the computer refused", func() bool { return sdkHasText(tt, tc.want) })
			if tc.want != english && sdkHasText(tt, english) {
				t.Errorf("the dialog shows the English of the computer as well: %q", tt.Texts())
			}
			sdkShot(t, tt, "refusal-"+strings.ReplaceAll(tc.name, " ", "-"))
			press(t, root, tt, "", i18n.TextIn(tc.language, "actionCancel"))
			sdkSettle(tt)

			// In the snack bar, where a task that a page queues is refused.
			root.sdkConfirmUninstall("go", "1.21.0")
			sdkSettle(tt)
			press(t, root, tt, "", i18n.TextIn(tc.language, "versionUninstall"))
			sdkWait(t, tt, "the snack bar does not say why the computer refused", func() bool { return sdkHasText(tt, tc.want) })
			if tc.want != english && sdkHasText(tt, english) {
				t.Errorf("the snack bar shows the English of the computer as well: %q", tt.Texts())
			}
		})
	}
}
