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

// What links the installs besides those of vfox, for the page of the SDKs of the
// system and for the page of an SDK: a link for each of an added plugin, one task
// that adds a plugin that is not added and links its installs, the question before
// the selected installs are linked, and the dialog that links by hand where the
// computer refuses a link.

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
	"github.com/version-fox/vfox-plus/mygo/ui/pages"
)

// sourcePlugin is the source of an install that only its plugin found
// (remote.InstallSource), which vfox+ names "system" in the version names that it
// proposes.
const sourcePlugin = "vfox"

// systemPick is an install besides those of vfox that is to be linked, of a plugin
// that is added or not.
type systemPick struct {
	plugin  string
	added   bool
	install remote.OutsideInstall
}

// key tells the install apart from the others.
func (p systemPick) key() systemKey { return systemKey{plugin: p.plugin, path: p.install.Path} }

// linkRefusal is a link that the computer refused, with why, which the person is
// asked to make by hand: in the place, the computer and its environment, that
// refused it.
type linkRefusal struct {
	place  app.Place
	pick   systemPick
	reason string
}

// linkPicks has the computer link the installs of picks, in the background: those of
// added plugins with a link each, and those of each plugin that is not added with one
// task that adds the plugin and then links them. A link that the computer refuses
// opens the dialog that links by hand, with the reason. Once the links are queued, it
// says done, a key of the i18n catalogs, unless done is ""; it always says which
// plugins it adds. Where the person leaves the environment half way, the rest is not
// sent, and one snack bar says so with what was done and refused before.
func (r *Root) linkPicks(picks []systemPick, done string) {
	place := r.service.Place()
	var links []systemPick
	var adding []string
	adds := map[string][]remote.LinkedInstall{}
	for _, pick := range picks {
		switch {
		case pick.added && pick.install.Name == "":
			// The computer found no name that is free: the person chooses one.
			r.refuse(linkRefusal{place: place, pick: pick})
		case pick.added:
			links = append(links, pick)
		default:
			if !slices.Contains(adding, pick.plugin) {
				adding = append(adding, pick.plugin)
			}
			adds[pick.plugin] = append(adds[pick.plugin], remote.LinkedInstall{
				Version: cmp.Or(pick.install.Name, pick.install.Version, "system"), Path: pick.install.Path,
			})
		}
	}
	if len(links) == 0 && len(adding) == 0 {
		return
	}
	r.Do(func(ctx context.Context) error {
		queued := 0
		var added, refusals []string
		var refused []linkRefusal
		// Each call goes where the links were chosen, also where the person switches to another
		// environment while they wait: the rest is then left undone, and says so.
		err := func() error {
			for _, pick := range links {
				_, err := r.service.StartTaskAt(ctx, place, remote.TaskRequest{
					Operation: remote.RequestLink, Sdk: pick.plugin, Version: pick.install.Name, Path: pick.install.Path,
				})
				if reason, ok := refusalOf(err); ok {
					refused = append(refused, linkRefusal{place: place, pick: pick, reason: reason})
					continue
				}
				if err != nil {
					return err
				}
				queued++
			}
			for _, plugin := range adding {
				_, err := r.service.AddAndLinkAt(ctx, place, plugin, adds[plugin])
				if reason, ok := refusalOf(err); ok {
					refusals = append(refusals, reason)
					continue
				}
				if err != nil {
					return err
				}
				added = append(added, plugin)
			}
			return nil
		}()
		left := errors.Is(err, app.ErrPlaceChanged)
		// The links that were refused are not asked about where the phone shows their place no longer, as where it left the rest
		// undone: the one snack bar says why with the rest, as a second one would take its place.
		away := left || len(refused) > 0 && r.service.Place() != place
		if away {
			var reasons []string
			for _, one := range refused {
				reasons = append(reasons, one.reason)
			}
			refusals = append(reasons, refusals...)
			refused = nil
		}
		if left {
			err = nil
		}
		keep := away
		// What failed is said in that bar too where it says something else, which would take the place of the failure's own.
		if err != nil && (queued > 0 || len(added) > 0 || len(refused)+len(refusals) > 0) {
			if failed := failureText(app.Notice{Kind: app.KindOf(err), Err: err}); failed != "" {
				refusals, keep, err = append(refusals, failed), true, nil
			}
		}
		r.sayLinked(place, done, queued, added, refusals, left, keep)
		for _, one := range refused {
			r.refuse(one)
		}
		return err
	}, "")
}

// sayLinked says in one snack bar, as another would take its place, what linkPicks did at place: the plugins added, or done
// for the links queued, unless it is "", and why the computer refused some or a request failed (problems). Where the person may
// still need it (keep), as where the rest was not sent, or links were refused that are not asked about, it says how many links
// were queued and stays; left has it say that the rest was left undone, as the phone left place. What says more than that
// something was asked for is named after the environment of place while the phone shows another one.
func (r *Root) sayLinked(place app.Place, done string, queued int, added, problems []string, left, keep bool) {
	var said []string
	if keep && queued > 0 {
		said = append(said, once("systemLinked", "count", queued))
	}
	switch {
	case len(added) > 0:
		said = append(said, once("systemAdding", "name", strings.Join(added, ", ")))
	case !keep && queued > 0 && done != "":
		said = append(said, once(done))
	}
	said = append(said, problems...)
	var at app.Place
	if left || len(problems) > 0 {
		at = place
	}
	if left {
		said = append(said, once("phoneErrPlaceChanged"))
	}
	switch text := sdkJoin(" · ", said...); {
	case text == "":
	case at == (app.Place{}):
		r.confirm(place, text)
	default:
		r.tell(saying{text: text, at: at, keep: keep})
	}
}

// refusalOf says why the computer refused a request, which it answers with 400, and
// false for any other error, or for none.
func refusalOf(err error) (string, bool) {
	var api *remote.APIError
	if errors.As(err, &api) && api.Status == http.StatusBadRequest {
		return sdkErrorTextBy(once, err), true
	}
	return "", false
}

// handName is the version name that the dialog that links by hand proposes for an
// install that the computer would not link under its own: that name with the first of
// what installed it, "system" for what only its plugin found.
func handName(install remote.OutsideInstall) string {
	source := "system"
	if len(install.Sources) > 0 && install.Sources[0].ID != "" && install.Sources[0].ID != sourcePlugin {
		source = install.Sources[0].ID
	}
	if name := cmp.Or(install.Name, install.Version); name != "" {
		return name + "-" + source
	}
	return source
}

// askRefused opens the dialog that links by hand for the oldest link that the
// computer refused, once no dialog is open, so that the person is asked about one at
// a time. The links of another environment or computer than the one shown, which the
// dialog would link in, are not asked about: one snack bar for each place says why the
// computer refused them, and, where some waited for the person to choose a name, that
// the rest was left undone. It runs on the main thread: as the window syncs, and as its
// last dialog closes.
func (r *Root) askRefused(env *kit.Env) {
	if env.HasDialog() {
		return
	}
	shown := r.service.Place()
	var refusal linkRefusal
	var waiting bool
	var elsewhere []linkRefusal
	r.mu.Lock()
	r.refused = slices.DeleteFunc(r.refused, func(one linkRefusal) bool {
		switch {
		case one.place != shown:
			elsewhere = append(elsewhere, one)
		case !waiting:
			refusal, waiting = one, true
		default:
			return false
		}
		return true
	})
	r.mu.Unlock()
	for len(elsewhere) > 0 {
		place := elsewhere[0].place
		var said []string
		unnamed := false
		elsewhere = slices.DeleteFunc(elsewhere, func(one linkRefusal) bool {
			if one.place != place {
				return false
			}
			if one.reason == "" {
				unnamed = true
			} else {
				said = append(said, one.reason)
			}
			return true
		})
		if unnamed {
			// Those that waited for a name were not sent: the person left their place, or its computer let the phone go.
			said = append(said, noticeTextBy(once, app.KindOf(r.service.Unsent(place))))
		}
		env.ShowSnackbar(kit.Snack{Text: sdkJoin(" · ", said...), Keep: true, Where: r.elsewhereAt(place)})
	}
	if !waiting {
		return
	}
	pick := refusal.pick
	r.availOpenLinkForm(env, "availLink/"+pick.plugin+"/"+pick.install.Path, pick.plugin, &availLinkForm{
		version: handName(pick.install), folder: pick.install.Path, problem: refusal.reason,
	})
}

// refuse keeps a link that the computer refused, which askRefused asks about. It is
// safe from any goroutine.
func (r *Root) refuse(refusal linkRefusal) {
	r.mu.Lock()
	r.refused = append(r.refused, refusal)
	r.mu.Unlock()
	r.notify()
}

// saying is a text that a call says (see say), of what was done at at, whose environment is "" for what was done in none; keep
// has its snack bar stay as one that the person may still need (kit.Snack.Keep), and confirms marks one that says no more than
// that what was asked was done (see confirm).
type saying struct {
	text     string
	at       app.Place
	keep     bool
	confirms bool
}

// say shows text, which is in the words of the application, as a snack bar, from any
// goroutine (see sync).
func (r *Root) say(text string) { r.sayAt(app.Place{}, text) }

// sayAt is say of what was done at at, whose environment the snack bar names while the phone shows another one.
func (r *Root) sayAt(at app.Place, text string) { r.tell(saying{text: text, at: at}) }

// confirm is say of a text that says that what was asked at at was done: the snack bar names the computer of at, and the
// environment, only once the phone has left that computer (onceLeft).
func (r *Root) confirm(at app.Place, text string) { r.tell(saying{text: text, at: at, confirms: true}) }

// tell is sayAt of said.
func (r *Root) tell(said saying) {
	r.mu.Lock()
	r.said = append(r.said, said)
	r.mu.Unlock()
	r.notify()
}

// confirmLinkSelected asks whether the installs selected are to be linked, listing
// each with its folder, and the plugins that are added first, and then links them;
// agreed runs once the person agreed.
func (r *Root) confirmLinkSelected(env *kit.Env, picks []systemPick, agreed func()) {
	// What the question says, and which plugins are added first, are what the desktop says and does (pages.PlanLinks).
	linking := make([]pages.LinkPick, len(picks))
	for i, pick := range picks {
		linking[i] = pages.LinkPick{
			Plugin: pick.plugin, Added: pick.added, Name: pick.install.Name, Version: pick.install.Version, Path: pick.install.Path,
		}
	}
	plan := pages.PlanLinks(linking)
	lines := plan.Lines()
	r.showDialog(env, "systemLinkSelected", func(c kit.Ctx, close func()) kit.DialogSpec {
		cs := c.Colors()
		return kit.DialogSpec{
			Icon: "link", TitleFunc: func() string { return plan.Title(tr) },
			Content: func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					kit.Label(c, msg("systemLinkBody"), kit.Type(kit.BodyMedium), cs.OnSurfaceVariant, kit.Breakable())
					if len(plan.Adding) > 0 {
						kit.Label(c, func() string { return plan.Adds(tr) }, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Breakable())
					}
					for i, line := range lines {
						kit.Label(c, line, kit.Type(kit.BodyMedium), cs.OnSurface, kit.Monospace(), kit.Breakable()).
							Key("line" + strconv.Itoa(i))
					}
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
						return kit.ButtonSpec{ID: "confirm", Kind: kit.FilledButton, Label: tr("linkConfirm"), OnClick: func() {
							close()
							agreed()
							r.linkPicks(picks, "phoneStatusQueued")
						}}
					})
				},
			},
		}
	})
}
