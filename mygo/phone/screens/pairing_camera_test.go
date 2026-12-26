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

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
)

// countedCameras counts the cameras that the screens open and release, as a test has
// none.
type countedCameras struct {
	opened, released int
	// onCode is what the last camera tells of the codes that it reads live, as mygo's plugin does on the main thread.
	onCode func(string)
	// shutter is the error that the camera's shutter answers, and nil takes no photo for another reason.
	shutter error
}

// countedCamera is one of them, whose preview says so.
type countedCamera struct{ of *countedCameras }

const countedPreview = "the preview of the camera"

func (c countedCamera) preview() { ui.Text(countedPreview) }

func (c countedCamera) TakePhoto(context.Context) (string, error) {
	if c.of.shutter != nil {
		return "", c.of.shutter
	}
	return "", errors.New("a counted camera takes no photo")
}

func (c countedCamera) Destroy() { c.of.released++ }

// countCameras gives the window of root cameras that count what is done with them.
func countCameras(root *Root) *countedCameras {
	cameras := &countedCameras{}
	root.openCamera = func(onCode func(string)) (pairCamera, error) {
		cameras.opened++
		cameras.onCode = onCode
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
	tt := newTester(t, root, 480, 900)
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
	tt := newTester(t, root, 480, 900)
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
	tt := newTester(t, root, 480, 900)
	clickText(t, tt, "Photo")
	clickText(t, tt, i18n.TextIn(i18n.English, "actionCancel"))
	cameras.check(t, tt, "cancelled", 1, 1)

	page := idleReading()
	page.camOn.Set(true)
	page.camera = countedCamera{cameras}
	for range 2 {
		if err := page.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if cameras.released != 2 || page.camera != nil || page.camOn.Peek() {
		t.Errorf("after Close: %d releases, camera %v, on %v", cameras.released, page.camera, page.camOn.Peek())
	}
}

// scan tells the screens that the camera read a code, on the main thread.
func (c *countedCameras) scan(t *testing.T, text string) {
	t.Helper()
	if c.onCode == nil {
		t.Fatal("no camera is open to read a code")
	}
	c.onCode(text)
}

// A pairing link that the camera reads live ends the scan as a photo does: the camera is released, the link is in the
// field, and the phone asks the user to confirm the computer, without pairing by itself.
func TestALivePairingCodeFillsTheFieldAndAsksForTheFingerprint(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTester(t, root, 480, 900)
	clickText(t, tt, "Photo")
	cameras.check(t, tt, "the camera on", 1, 0)
	if !hasText(tt, i18n.TextIn(i18n.English, "phonePairAim")) {
		t.Errorf("the preview does not say what to do: %q", tt.Texts())
	}
	cameras.scan(t, fd.server.URL+"/auth/connect/"+pairTestToken)
	pairWaitFor(t, tt, "Trust and pair")
	cameras.check(t, tt, "the code was read", 1, 1)
	if want := fd.server.URL + "/auth/connect/" + pairTestToken; root.linkText.Peek() != want {
		t.Errorf("the field holds %q, want %q", root.linkText.Peek(), want)
	}
	if session := root.Service().Status().Session; session != app.Unpaired {
		t.Errorf("the scan paired the phone: session %v", session)
	}
}

// A code that is no pairing link is said so over the preview and under the field, and the camera keeps reading: the next
// code that is a link is taken.
func TestALiveCodeThatIsNoLinkKeepsTheCameraReading(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTester(t, root, 480, 900)
	clickText(t, tt, "Photo")
	cameras.scan(t, "WIFI:S:home;T:WPA;P:secret;;")
	settle(tt)
	cameras.check(t, tt, "a foreign code", 1, 0)
	if !hasText(tt, i18n.TextIn(i18n.English, "phonePairNotLink")) {
		t.Errorf("the screen does not say that the code is no link: %q", tt.Texts())
	}
	if root.linkText.Peek() != "" {
		t.Errorf("a foreign code filled the field with %q", root.linkText.Peek())
	}
	cameras.scan(t, fd.server.URL+"/auth/connect/"+pairTestToken)
	pairWaitFor(t, tt, "Trust and pair")
	cameras.check(t, tt, "the link was read", 1, 1)
}

// A code that comes after the camera was turned off, or while a photo is read, is ignored.
func TestALiveCodeAfterTheCameraWentIsIgnored(t *testing.T) {
	fd := newPairDesktop(t)
	root := newRoot(t)
	cameras := countCameras(root)
	tt := newTester(t, root, 480, 900)
	clickText(t, tt, "Photo")
	onCode := cameras.onCode
	clickText(t, tt, i18n.TextIn(i18n.English, "actionCancel"))
	cameras.check(t, tt, "cancelled", 1, 1)
	onCode(fd.server.URL + "/auth/connect/" + pairTestToken)
	settle(tt)
	if root.linkText.Peek() != "" || hasText(tt, "Trust and pair") {
		t.Errorf("a code read after the camera went was taken: field %q, frame %q", root.linkText.Peek(), tt.Texts())
	}
}

// A phone whose camera could not start says so when the shutter is pressed, and turns the preview off: the picture of the
// code and the pasted link are what is left.
func TestACameraThatCouldNotStartIsSaidAndTurnedOff(t *testing.T) {
	root := newRoot(t)
	cameras := countCameras(root)
	cameras.shutter = &mygo.NativeError{Code: "NoCamera", Message: "the camera is not running"}
	tt := newTester(t, root, 480, 900)
	clickText(t, tt, "Photo")
	clickText(t, tt, i18n.TextIn(i18n.English, "phonePairShoot"))
	pairWaitUntil(t, tt, "the camera to be given up", func() bool { return cameras.released == 1 })
	settle(tt)
	if !hasText(tt, i18n.TextIn(i18n.English, "phonePairCameraUnavailable")) {
		t.Errorf("the screen does not say that the camera is not available: %q", tt.Texts())
	}
	if hasText(tt, countedPreview) {
		t.Errorf("the preview of a camera that is given up still shows: %q", tt.Texts())
	}
}
