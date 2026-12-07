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
	"testing"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// countedCameras counts the cameras that the screens open and release, as a test has
// none.
type countedCameras struct{ opened, released int }

// countedCamera is one of them, whose preview says so.
type countedCamera struct{ of *countedCameras }

const countedPreview = "the preview of the camera"

func (c countedCamera) preview(ctx *ui.Context) { ui.Text(ctx, countedPreview) }

func (c countedCamera) TakePhoto(context.Context) (string, error) {
	return "", errors.New("a counted camera takes no photo")
}

func (c countedCamera) Destroy() { c.of.released++ }

// countCameras gives the window of root cameras that count what is done with them.
func countCameras(root *Root) *countedCameras {
	cameras := &countedCameras{}
	root.openCamera = func() (pairCamera, error) {
		cameras.opened++
		return countedCamera{cameras}, nil
	}
	return cameras
}

// check fails unless the cameras were opened and released as many times as said.
func (c *countedCameras) check(t *testing.T, tt *ui.Tester, when string, opened, released int) {
	t.Helper()
	if c.opened != opened || c.released != released {
		t.Fatalf("%s: %d cameras opened and %d released, want %d and %d; the frame shows %q",
			when, c.opened, c.released, opened, released, tt.Texts())
	}
}

// pairedWindow is the window of a paired phone, on the settings.
func pairedWindow(t *testing.T) (*Root, *ui.Tester) {
	t.Helper()
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	tt := ui.NewTester(root.View, 480, 900)
	pairWaitUntil(t, tt, "the connection", func() bool { return root.Service().Status().Session == app.Paired })
	root.App().SelectTab(app.TabSettings)
	settle(tt)
	return root, tt
}

// clickText clicks the element that shows text, and settles.
func clickText(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	if err := tt.Click(text); err != nil {
		t.Fatalf("Click(%q): %v; the frame shows %q", text, err, tt.Texts())
	}
	settle(tt)
}

// Going back from the page of a new link releases the camera, every time.
func TestLeavingThePageOfANewLinkReleasesTheCamera(t *testing.T) {
	root, tt := pairedWindow(t)
	cameras := countCameras(root)
	for round := 1; round <= 2; round++ {
		clickText(t, tt, i18n.TextIn(i18n.English, "phonePair"))
		clickText(t, tt, "Photo")
		cameras.check(t, tt, "the camera on", round, round-1)
		if !hasText(tt, countedPreview) {
			t.Fatalf("the camera shows no preview: %q", tt.Texts())
		}
		clickText(t, tt, "Back")
		cameras.check(t, tt, "back from the page", round, round)
	}
}

// A page that covers the pairing page releases its camera, and the pairing page does
// not open it again by itself when it comes back.
func TestACoveredPairingPageReleasesItsCamera(t *testing.T) {
	root, tt := pairedWindow(t)
	cameras := countCameras(root)
	root.App().Push(app.Page{Kind: app.PagePair})
	settle(tt)
	clickText(t, tt, "Photo")
	cameras.check(t, tt, "the camera on", 1, 0)
	root.App().Push(app.Page{Kind: app.PageTasks})
	settle(tt)
	cameras.check(t, tt, "covered by the tasks", 1, 1)
	clickText(t, tt, "Back")
	cameras.check(t, tt, "back on the pairing page", 1, 1)
	if hasText(tt, countedPreview) {
		t.Errorf("the pairing page shows a preview without a camera: %q", tt.Texts())
	}
	clickText(t, tt, "Photo")
	cameras.check(t, tt, "the camera on again", 2, 1)
}

// The first screen of a phone releases its camera once the phone shows the tabs.
func TestPairingFromTheFirstScreenReleasesTheCamera(t *testing.T) {
	root := newRoot(t)
	cameras := countCameras(root)
	tt := ui.NewTester(root.View, 480, 900)
	clickText(t, tt, "Photo")
	cameras.check(t, tt, "the camera on", 1, 0)
	root.App().SetSession(app.Paired)
	settle(tt)
	cameras.check(t, tt, "the tabs", 1, 1)
}

// The button that turns the camera off releases it, and so does the Close of the
// state of a page, which mygo calls as the state of the page goes, as with its window.
func TestTheCameraIsReleasedOnce(t *testing.T) {
	root := newRoot(t)
	cameras := countCameras(root)
	tt := ui.NewTester(root.View, 480, 900)
	clickText(t, tt, "Photo")
	clickText(t, tt, i18n.TextIn(i18n.English, "actionCancel"))
	cameras.check(t, tt, "cancelled", 1, 1)

	page := &pairReading{camOn: true, camera: countedCamera{cameras}}
	for range 2 {
		if err := page.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if cameras.released != 2 || page.camera != nil || page.camOn {
		t.Errorf("after Close: %d releases, camera %v, on %v", cameras.released, page.camera, page.camOn)
	}
}
