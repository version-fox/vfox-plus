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
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pluginsOpenAdd opens the dialog that adds a plugin, as the web interface does: from the
// address of its source, with an optional alias, or from a file that the user chooses with
// the picker of the system (a .zip archive or a .lua script), under "Upload & add", with the
// alias that was typed. The address is checked for being empty only, as the web checks it;
// the computer checks the rest. The dialog stays until the computer takes the plugin, and
// says why where it does not.
func (r *Root) pluginsOpenAdd(env *kit.Env) {
	r.showDialog(env, "pluginAdd", func(c kit.Ctx, close func()) kit.DialogSpec {
		// The address of the source, and the alias that names the plugin, which is optional.
		source, alias := ui.NewSignal(""), ui.NewSignal("")
		call := newDialogCall()
		call.close = close
		submit := func() {
			source := strings.TrimSpace(source.Peek())
			if source == "" {
				return
			}
			alias := strings.TrimSpace(alias.Peek())
			r.submit(call, func(ctx context.Context) error {
				_, err := r.Service().AddPlugin(ctx, source, alias)
				return err
			})
		}
		choose := func() { r.pluginsUploadFile(call, strings.TrimSpace(alias.Peek())) }
		return kit.DialogSpec{
			Icon:      "add",
			TitleFunc: msg("phoneAddPluginTitle"),
			OnClose:   call.leave,
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:          "source",
							Label:       tr("phoneSourceUrl"),
							Hint:        addressHint,
							Text:        source,
							Error:       call.problem.Get(),
							LeadingIcon: "link",
							AutoFocus:   true,
							Keyboard:    ui.KeyboardURL,
							OnChange:    func(string) { call.edited() },
							OnSubmit:    func(string) { submit() },
						}
					})
					kit.TextField(c, func() kit.TextFieldSpec {
						return kit.TextFieldSpec{
							ID:       "alias",
							Label:    tr("phoneAliasLabel"),
							Text:     alias,
							OnChange: func(string) { call.edited() },
							OnSubmit: func(string) { submit() },
						}
					})
					kit.Label(c, msg("phoneUploadAdd"), kit.Type(kit.LabelLarge), c.Colors().OnSurfaceVariant)
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:       "chooseFile",
							Kind:     kit.TonalButton,
							Label:    tr("phoneChooseFile"),
							Icon:     "folder",
							Disabled: call.busy.Get(),
							OnClick:  choose,
						}
					})
					// A file may take a while to send.
					ui.Show(call.busy, func() {
						kit.WavyProgress(c, func() kit.WavySpec { return kit.WavySpec{ID: "adding", Indeterminate: true, Label: tr("loading")} })
					})
				})
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:       "add",
							Kind:     kit.FilledButton,
							Label:    tr("pluginsCustomConfirm"),
							Icon:     "add",
							Disabled: strings.TrimSpace(source.Get()) == "" || call.busy.Get(),
							OnClick:  submit,
						}
					})
				},
			},
		}
	})
}

// pluginsUploadFile has the user choose a plugin file, in the background, and adds the
// plugin from it, as the web does when a file is chosen, with the dialog of the call
// open: it closes once the computer has the file, and says why where the file is not
// taken. A user who goes back from the picker chooses nothing, and nothing happens. The
// copy that the picker made is removed when the upload ends, whatever its outcome.
func (r *Root) pluginsUploadFile(call *dialogCall, alias string) {
	at := r.service.Place()
	r.submit(call, func(ctx context.Context) error {
		path, err := r.pickFile(ctx)
		switch {
		case err != nil:
			return err
		case path == "":
			return errNothingDone
		}
		defer forgetPicked(path)
		// The dialog was of what the phone showed when it was opened.
		if r.service.Place() != at {
			return errNothingDone
		}
		// The picker is another activity, which suspends the app: the calls made before
		// it are ended then, and the upload is one of its own.
		_, err = r.Service().UploadPlugin(context.WithoutCancel(ctx), path, alias)
		return err
	})
}

// pickPluginFile shows the picker of the system, off the thread of the screens, and returns the path of the file that the
// user chose, or "" when the user chose nothing. On a phone the picker gives a copy of the
// file in the cache of the app. No filter is set: the picker of Android filters by the type of
// a file and not by its extension, and it knows no type for a .lua script, so the filter of
// .zip and .lua would hide the scripts. The service checks the name of the file instead.
func pickPluginFile(context.Context) (string, error) {
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Title: once("phoneChooseFile")})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// forgetPicked removes the copy that the picker of the system made of a file, in the cache
// of the app, where each pick has a directory of its own. It removes nothing else: on a
// computer the picker names the file of the user, which stays where it is.
func forgetPicked(path string) {
	if cache, err := os.UserCacheDir(); err == nil {
		forgetPickedIn(cache, path)
	}
}

// forgetPickedIn removes the directory of the pick of path, when path is the file of one
// pick in the directory picked of cache: picked/<number>/<name>.
func forgetPickedIn(cache, path string) {
	picked := filepath.Join(cache, "picked")
	rel, err := filepath.Rel(picked, filepath.Clean(path))
	if err != nil {
		return
	}
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) != 2 || parts[0] == "" || strings.Trim(parts[0], "0123456789") != "" || parts[1] == "" || parts[1] == ".." {
		return
	}
	_ = os.RemoveAll(filepath.Join(picked, parts[0]))
}
