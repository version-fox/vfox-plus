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
	"sync"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/plugins/camera"
	"github.com/egoist/mygo/plugins/imagepicker"
	"github.com/egoist/mygo/plugins/permissionflow"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/pairing"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// pairCamera is the camera that takes the photo of a pairing code, while its preview
// shows.
type pairCamera interface {
	// preview builds the preview in the box that it is built in, which it fills.
	preview(c *ui.Context)
	// TakePhoto takes a photo and returns the path of the file that holds it.
	TakePhoto(ctx context.Context) (string, error)
	// Destroy stops the camera and takes its preview away.
	Destroy()
}

// systemCamera is the camera of the phone, which mygo's plugin shows.
type systemCamera struct{ *camera.Camera }

func (s systemCamera) preview(c *ui.Context) { ui.WebView(c, s.Camera).Fill() }

// pairReading is what the pairing page keeps for reading a pairing code from a photo
// or from a picture. The page keeps it with ui.Local, so it lasts as long as the page,
// and its Close releases the camera. The goroutines of the reads set its results under
// mu, and the page takes them on the main thread at its next frame. The camera and its
// preview belong to the main thread alone.
type pairReading struct {
	mu sync.Mutex
	// busy is a read in progress: the page starts no other.
	busy bool
	// note is the key of the message about the last read, shown under the field, or "".
	note string
	// permission is the answer to the request for the camera, which the page takes
	// once: pairPermissionGranted or pairPermissionDenied.
	permission int
	// link is the pairing link that a read found, which the page takes once.
	link string

	// camOn says that the camera is shown; camera is its preview while it is, and nil
	// otherwise. built is the build of the view that last showed the page with the
	// camera (see Root.releaseHiddenCamera). They are main-thread state.
	camOn  bool
	camera pairCamera
	built  uint64
}

// release turns the camera off, and destroys it. It is for the main thread.
func (p *pairReading) release() {
	p.camOn = false
	if p.camera != nil {
		p.camera.Destroy()
		p.camera = nil
	}
}

// Close releases the camera of a page that goes: mygo only hides a view that is no
// longer drawn, and the camera of Android stays bound until it is destroyed. mygo
// closes the values of ui.Local that are an io.Closer, on the main thread.
func (p *pairReading) Close() error {
	p.release()
	return nil
}

// The answers to the request for the camera.
const (
	pairPermissionNone = iota
	pairPermissionGranted
	pairPermissionDenied
)

// pairReadingOf returns the reads of the page that element draws, which the page keeps.
func pairReadingOf(element ui.Element) *pairReading {
	return *ui.Local(element, "pairReading", func() *pairReading { return &pairReading{} })
}

// start marks a read as running. It reports false, and changes nothing, when a read is
// running already.
func (p *pairReading) start() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.busy {
		return false
	}
	p.busy, p.note = true, ""
	return true
}

// finish ends a read with the link it found, or with the key of the message that says
// why it found none. The link, when there is one, is the note's reason to be empty.
func (p *pairReading) finish(link, note string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.busy = false
	if link != "" {
		p.link, p.note = link, ""
		return
	}
	p.note = note
}

// answer records the answer to the request for the camera. A failed request is a
// note, and any other answer lets the camera be opened: the camera asks for itself
// when the system must.
func (p *pairReading) answer(status permissionflow.Status, err error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	switch {
	case err != nil:
		p.note = "phonePairCameraUnavailable"
	case status == permissionflow.Denied:
		p.permission = pairPermissionDenied
	default:
		p.permission = pairPermissionGranted
	}
}

// take returns the answer to the request for the camera and the link that a read
// found, and forgets them: each reaches the page once.
func (p *pairReading) take() (int, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	permission, link := p.permission, p.link
	p.permission, p.link = pairPermissionNone, ""
	return permission, link
}

// current returns whether a read is running, and the key of the note under the field.
func (p *pairReading) current() (bool, string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.busy, p.note
}

// setNote shows the message of key under the field. It is for the main thread.
func (p *pairReading) setNote(key string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.note = key
}

// pairStartCamera asks for the camera and opens its preview, when the system lets the
// phone use it. The request waits for the user, so it runs in the background; the
// preview is opened by the page at its next frame. It runs on the main thread.
func (r *Root) pairStartCamera(p *pairReading) {
	status, err := permissionflow.Check(permissionflow.Camera)
	switch {
	case errors.Is(err, errors.ErrUnsupported):
		// The system keeps no permission for apps on this system, as on a desktop.
		p.camOn = true
	case err != nil:
		p.setNote("phonePairCameraUnavailable")
	case status == permissionflow.Granted:
		p.camOn = true
	case status == permissionflow.Denied:
		r.pairCameraDenied()
	default:
		// The system has not asked yet, or cannot tell: the request asks it.
		r.Do(func(ctx context.Context) error {
			status, err := permissionflow.Request(ctx, permissionflow.Camera)
			p.answer(status, err)
			r.invalidate()
			return nil
		}, "")
	}
}

// pairCameraPage applies what the reads found since the last frame, shows the preview
// of the camera while it is on, and draws its shutter. It runs on the main thread,
// every frame.
func (r *Root) pairCameraPage(k kit.Ctx, p *pairReading) {
	permission, link := p.take()
	switch permission {
	case pairPermissionGranted:
		p.camOn = true
	case pairPermissionDenied:
		r.pairCameraDenied()
	}
	if link != "" {
		p.camOn = false
		r.pairConnectText(link)
	}
	if p.camOn && p.camera == nil {
		p.camera = r.pairOpenCamera(p)
		p.camOn = p.camera != nil
	}
	if !p.camOn {
		p.release()
	}
	if p.camera == nil {
		return
	}
	// One camera is open at a time: that of a page that another covers is released.
	if r.camera != nil && r.camera != p {
		r.camera.release()
	}
	r.camera, p.built = p, k.Env.Frame()
	busy, _ := p.current()
	cam := p.camera
	ui.Box(k.Context).Height(240).Shrink(0).FillWidth().Children(func() {
		cam.preview(k.Context)
		ui.Row(k.Context).Absolute().Left(8).Right(8).Bottom(8).Gap(8).Children(func() {
			kit.Button(k, kit.ButtonSpec{
				ID:       "shoot",
				Kind:     kit.FilledButton,
				Label:    i18n.Text("phonePairShoot"),
				Icon:     "qrCode",
				Disabled: busy,
				OnClick:  func() { r.pairTakePhoto(p) },
			}).Grow(1)
			kit.Button(k, kit.ButtonSpec{
				ID:      "stopCamera",
				Kind:    kit.TextButton,
				Label:   i18n.Text("actionCancel"),
				OnClick: func() { p.camOn = false },
			})
		})
	})
}

// releaseHiddenCamera releases the camera where the build of the view that ends did
// not show its page. A page that another covers, or that was gone back from, keeps
// its state, which Close waits for, and only hides its views: the camera would stay
// bound, and lit.
func (r *Root) releaseHiddenCamera() {
	if p := r.camera; p != nil && p.built != r.env.Frame() {
		p.release()
		r.camera = nil
	}
}

// pairOpenCamera makes the camera of a pairing page. It returns nil, and says so in
// the note, when the phone has no camera to use.
func (r *Root) pairOpenCamera(p *pairReading) pairCamera {
	cam, err := r.openCamera()
	if err != nil {
		p.setNote("phonePairCameraUnavailable")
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
		p.finish(link, note)
		r.invalidate()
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
		p.finish(link, note)
		r.invalidate()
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
			Title:     i18n.Text("phonePairCameraTitle"),
			Content: func() {
				kit.Label(c, i18n.Text("phonePairCameraBody"), kit.Type(kit.BodyMedium), c.Colors().OnSurfaceVariant)
			},
			Actions: []func(){
				func() {
					kit.Button(c, kit.ButtonSpec{ID: "cameraCancel", Kind: kit.TextButton, Label: i18n.Text("actionCancel"), OnClick: close})
				},
				func() {
					kit.Button(c, kit.ButtonSpec{
						ID:    "cameraSettings",
						Kind:  kit.FilledButton,
						Label: i18n.Text("phoneOpenSettings"),
						Icon:  "settings",
						OnClick: func() {
							_ = permissionflow.OpenSettings(permissionflow.Camera)
							close()
						},
					})
				},
			},
		}
	})
}
