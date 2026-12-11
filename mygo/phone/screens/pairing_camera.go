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
	"os"
	"path/filepath"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/plugins/imagepicker"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairCamera is the camera that takes the photo of a pairing code, while its preview
// shows.
type pairCamera interface {
	// preview makes the preview in the box that it is made in, which it fills.
	preview()
	// TakePhoto takes a photo and returns the path of the file that holds it.
	TakePhoto(ctx context.Context) (string, error)
	// Destroy stops the camera and takes its preview away.
	Destroy()
}

// systemCamera is the camera of the phone, which mygo's plugin shows.
type systemCamera struct{ *camera.Camera }

func (s systemCamera) preview() {
	ui.WebView(s.Camera).Style(style.Width(style.Fill), style.Height(style.Fill))
}

// pairReading is what a pairing page keeps for reading a pairing code from a photo or
// from a picture, for as long as the page lasts. The reads run in the background, and
// what they end with is posted to the main thread, where all of it is read and
// written.
type pairReading struct {
	// busy is a read in progress: the page starts no other.
	busy *ui.Signal[bool]
	// note is the key of the message about the last read, shown under the field, or "".
	note *ui.Signal[string]
	// camOn says that the camera is wanted; camera is it while it is open, and shown
	// says that it is, which the preview follows.
	camOn  *ui.Signal[bool]
	camera pairCamera
	shown  *ui.Signal[bool]
}

// idleReading returns the reads of a page that reads nothing yet.
func idleReading() *pairReading {
	return &pairReading{busy: ui.NewSignal(false), note: ui.NewSignal(""), camOn: ui.NewSignal(false), shown: ui.NewSignal(false)}
}

// release turns the camera off, and destroys it.
func (p *pairReading) release() {
	p.camOn.Set(false)
	if p.camera != nil {
		p.camera.Destroy()
		p.camera = nil
	}
	p.shown.Set(false)
}

// Close releases the camera of a page that goes: the camera of Android stays bound
// until it is destroyed.
func (p *pairReading) Close() error {
	p.release()
	return nil
}

// newPairReading returns the reads of the pairing page of k, which open the camera
// as it is wanted, and release it as the page goes, or hides under another one, or
// another page opens its own: one camera is open at a time.
func (r *Root) newPairReading(k kit.Ctx) *pairReading {
	p := idleReading()
	ui.Watch(p.camOn.Get, func(on, _ bool) {
		switch {
		case !on:
			p.release()
		case p.camera == nil:
			cam := r.pairOpenCamera(p)
			if cam == nil {
				p.camOn.Set(false)
				return
			}
			if r.camera != nil && r.camera != p {
				r.camera.release()
			}
			p.camera, r.camera = cam, p
			p.shown.Set(true)
		}
	})
	// A page that another covers, or that was gone back from, stays, hidden: the camera
	// would stay bound, and lit. The pairing screen is not a page of the router, and goes
	// as the phone pairs.
	if page, ok := k.Scope.(*pageScope); ok && page != nil {
		ui.Watch(func() bool { return r.router.Path() == page.path }, func(shows, _ bool) {
			if !shows {
				p.release()
			}
		})
	}
	ui.OnCleanup(func() {
		_ = p.Close()
		if r.camera == p {
			r.camera = nil
		}
	})
	return p
}

// start marks a read as running. It reports false, and changes nothing, when a read is
// running already.
func (p *pairReading) start() bool {
	if p.busy.Peek() {
		return false
	}
	p.busy.Set(true)
	p.note.Set("")
	return true
}

// finish ends a read with the link it found, which turns the camera off and is put in
// the field, or with the key of the message that says why it found none.
func (r *Root) pairFinish(p *pairReading, link, note string) {
	p.busy.Set(false)
	if link == "" {
		p.note.Set(note)
		return
	}
	p.note.Set("")
	p.camOn.Set(false)
	r.pairConnectText(link)
}

// pairAnswer takes the answer to the request for the camera. A failed request is a
// note, and any other answer lets the camera be opened: the camera asks for itself
// when the system must.
func (r *Root) pairAnswer(p *pairReading, status permissionflow.Status, err error) {
	switch {
	case err != nil:
		p.note.Set("phonePairCameraUnavailable")
	case status == permissionflow.Denied:
		r.pairCameraDenied()
	default:
		p.camOn.Set(true)
	}
}

// pairStartCamera asks for the camera and opens its preview, when the system lets the
// phone use it. The request waits for the user, so it runs in the background, and the
// answer comes back to the main thread. It runs on the main thread.
func (r *Root) pairStartCamera(p *pairReading) {
	status, err := permissionflow.Check(permissionflow.Camera)
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		// The system keeps no permission for apps on this system, as on a desktop.
		p.camOn.Set(true)
	case err != nil:
		p.note.Set("phonePairCameraUnavailable")
	case status == permissionflow.Granted:
		p.camOn.Set(true)
	case status == permissionflow.Denied:
		r.pairCameraDenied()
	default:
		// The system has not asked yet, or cannot tell: the request asks it.
		r.Do(func(ctx context.Context) error {
			status, err := permissionflow.Request(ctx, permissionflow.Camera)
			r.later(func() { r.pairAnswer(p, status, err) })
			return nil
		}, "")
	}
}

// pairCameraPage shows the preview of the camera while it is open, and its shutter.
func (r *Root) pairCameraPage(k kit.Ctx, p *pairReading) {
	ui.Show(p.shown.Get, func() {
		cam := p.camera
		ui.Box().Style(style.Height(240), style.NoShrink(true), style.Width(style.Fill)).Children(func() {
			if cam != nil {
				cam.preview()
			}
			ui.Row().Style(style.Position(style.Absolute), style.Left(8), style.Right(8), style.Bottom(8), style.Gap(8)).Children(func() {
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:       "shoot",
						Kind:     kit.FilledButton,
						Label:    tr("phonePairShoot"),
						Icon:     "qrCode",
						Disabled: p.busy.Get(),
						OnClick:  func() { r.pairTakePhoto(p) },
					}
				}).Style(style.Grow(1))
				kit.Button(k, func() kit.ButtonSpec {
					return kit.ButtonSpec{
						ID:      "stopCamera",
						Kind:    kit.TextButton,
						Label:   tr("actionCancel"),
						OnClick: func() { p.camOn.Set(false) },
					}
				})
			})
		})
	})
}

// pairOpenCamera makes the camera of a pairing page. It returns nil, and says so in
// the note, when the phone has no camera to use.
func (r *Root) pairOpenCamera(p *pairReading) pairCamera {
	cam, err := r.openCamera()
	if err != nil {
		p.note.Set("phonePairCameraUnavailable")
		return nil
	}
	return cam
}

// errNoWindow is an app that has no window to show a camera in.
var errNoWindow = errors.New("the app has no window")

// openSystemCamera makes the preview of the camera in the window of the app.
func openSystemCamera() (pairCamera, error) {
	windows := mygo.Windows()
	if len(windows) == 0 {
		return nil, errNoWindow
	}
	cam, err := camera.New(windows[0], camera.Options{})
	if err != nil {
		return nil, err
	}
	return systemCamera{cam}, nil
}

// pairTakePhoto takes a photo with the camera, and reads the pairing code of it, in the
// background. It runs on the main thread.
func (r *Root) pairTakePhoto(p *pairReading) {
	cam := p.camera
	if cam == nil || !p.start() {
		return
	}
	r.Do(func(ctx context.Context) error {
		path, err := cam.TakePhoto(ctx)
		var link, note string
		if err != nil {
			note = "phonePairPhotoFailed"
		} else {
			link, note = pairReadCode(path)
		}
		r.later(func() { r.pairFinish(p, link, note) })
		return nil
	}, "")
}

// pairPickPicture chooses a picture from the library of the phone, and reads the
// pairing code of it, in the background. It runs on the main thread.
func (r *Root) pairPickPicture(p *pairReading) {
	if !p.start() {
		return
	}
	r.Do(func(ctx context.Context) error {
		// The picker may be another activity, which suspends the app and ends the calls:
		// the choice is waited for all the same.
		paths, err := imagepicker.Pick(context.WithoutCancel(ctx), imagepicker.Options{Kind: imagepicker.Images, Limit: 1})
		var link, note string
		switch {
		case err != nil:
			note = "phonePairPickFailed"
		case len(paths) == 0:
			// The user went back, and chose nothing.
		default:
			link, note = pairReadCode(paths[0])
		}
		r.later(func() { r.pairFinish(p, link, note) })
		return nil
	}, "")
}

// pairReadCode returns the pairing link of the picture at path, and removes the copy of
// the picture: the camera and the picker keep their copies in the app's temporary
// directory. When there is no link, it returns the key of the message that says why.
func pairReadCode(path string) (string, string) {
	defer func() { _ = os.Remove(path) }()
	// The path is a copy that the camera or the picker wrote in the app's temporary
	// directory, not text that the user typed. Clean only normalises its spelling.
	data, err := os.ReadFile(filepath.Clean(path))
	if err != nil {
		return "", "phonePairPhotoFailed"
	}
	text, err := pairing.DecodeQR(data)
	switch {
	case err == nil:
		return text, ""
	case errors.Is(err, pairing.ErrNotPicture):
		return "", "phonePairNotPicture"
	case errors.Is(err, pairing.ErrPictureTooLarge):
		return "", "phonePairPictureTooLarge"
	}
	return "", "phonePairNoQRCode"
}

// pairCameraDenied asks the user to allow the camera in the system's settings, or to
// choose a picture of the code instead. The dialog opens the settings page of the
// system; it does not wait for the user to come back.
func (r *Root) pairCameraDenied() {
	r.env.ShowDialog("pairCameraDenied", func(c kit.Ctx, close func()) kit.DialogSpec {
		return kit.DialogSpec{
			Icon:      "warning",
			IconError: true,
			TitleFunc: msg("phonePairCameraTitle"),
			Content: func() {
				kit.Label(c, msg("phonePairCameraBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant)
			},
			Actions: []func(){
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{ID: "cameraCancel", Kind: kit.TextButton, Label: tr("actionCancel"), OnClick: close}
					})
				},
				func() {
					kit.Button(c, func() kit.ButtonSpec {
						return kit.ButtonSpec{
							ID:    "cameraSettings",
							Kind:  kit.FilledButton,
							Label: tr("phoneOpenSettings"),
							Icon:  "settings",
							OnClick: func() {
								_ = permissionflow.OpenSettings(permissionflow.Camera)
								close()
							},
						}
					})
				},
			},
		}
	})
}
