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

package measureapk

// The tests of the checks of the flows of the phone: the pairing by the camera (livescan.go), the plan (plancheck.go) and the
// command palette (palettecheck.go). The device is the fake one of the other tests, a machine of the screens of the app that the
// taps, the keys and the typed text lead through, with the labels that the app gives them in English and in Chinese. What a test
// checks is what the tool does with a screen, not that the app draws it: the app is the business of the emulator of CI.

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/png"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// flowNode is a node of a dump: its label, whether a tap on it does something, and its bounds.
func flowNode(label string, clickable bool, left, top, right, bottom int) string {
	return fmt.Sprintf(`  <node text="%s" class="android.view.View" clickable="%t" bounds="[%d,%d][%d,%d]" />`, label, clickable, left, top, right, bottom)
}

// cover is coverScreen with the elements in a list.
func cover(title string, extra ...string) string {
	return coverScreen(title, strings.Join(extra, "\n"))
}

var (
	englishTabs = [4]string{"Overview", "Projects", "Toolchain", "Settings"}
	chineseTabs = [4]string{"总览", "项目", "工具链", "设置"}
	// tabScreens are the names of the screens that the four tabs lead to in English, and chineseScreenNames in Chinese.
	tabScreens         = [4]string{"overview", "projects", "toolchain", "settings"}
	chineseScreenNames = [4]string{"overview-zh", "projects-zh", "toolchain-zh", "settings-zh"}
)

// pageIn is pageScreen with the labels of the tabs that a language gives, and its elements in a list.
func pageIn(labels [4]string, title string, extra ...string) string {
	var b strings.Builder
	b.WriteString("<?xml version='1.0' encoding='UTF-8' standalone='yes' ?>\n<hierarchy rotation=\"0\">\n")
	b.WriteString(flowNode(title, false, 0, 0, 1080, 120) + "\n")
	for _, e := range extra {
		b.WriteString(e + "\n")
	}
	for i, label := range labels {
		b.WriteString(flowNode(label, true, i*270, 2200, (i+1)*270, 2400) + "\n")
	}
	b.WriteString("</hierarchy>\n")
	return b.String()
}

// tabTapsOf are the taps on the four tabs, which lead to the screens that the names give, with the taps of more.
func tabTapsOf(names [4]string, more map[string]string) map[string]string {
	taps := map[string]string{"135 2300": names[0], "405 2300": names[1], "675 2300": names[2], "945 2300": names[3]}
	maps.Copy(taps, more)
	return taps
}

// The taps of the screens of the tests, each at the middle of the node that the screens give it.
const (
	photoTap       = "280 950"
	stopTap        = "750 950"
	shootTap       = "300 1050"
	trustTap       = "760 1880"
	cancelTap      = "250 1880"
	dialogCloseTap = "864 1398"
	allowTap       = "540 1500"
	onceTap        = "540 1610"
	searchTap      = "970 65"
	addPluginTap   = "800 250"
	planBarTap     = "600 370"
	pickTap        = "950 1050"
	previewTap     = "800 1750"
	undoTap        = "970 2050"
	appChineseTap  = "860 430"
	zhChineseTap   = "860 830"
	zhEnglishTap   = "530 830"
)

// scanFingerprint is the fingerprint that the dialog of the trust shows in the tests, and the app logs.
const scanFingerprint = "AA:BB:CC:DD:EE:FF:00:11"

func pairingScreen(note string) string {
	extra := []string{flowNode("Photo", true, 60, 900, 500, 1000)}
	if note != "" {
		extra = append(extra, flowNode(note, false, 100, 700, 980, 780))
	}
	return cover("Pair with the computer", extra...)
}

// cameraScreen is the pairing page with the preview of the camera over it: the texture of the preview is where it is on the emulator of
// CI (ciPreview), under the line that says what to do and the buttons of the app.
func cameraScreen(line string) string {
	return cover("Pair with the computer", flowNode("Photo", true, 60, 900, 500, 1000), flowNode(line, false, 100, 700, 980, 780),
		flowNode("Cancel", true, 600, 900, 900, 1000), flowNode("Take the photo", true, 100, 1000, 500, 1100),
		`  <node text="" class="android.widget.FrameLayout" clickable="false" bounds="[0,0][1080,2400]" />`,
		`  <node text="" class="android.view.TextureView" clickable="false" bounds="[42,832][1037,1567]" />`)
}

func trustScreen(address, fingerprint string) string {
	return cover("Trust this computer?", flowNode("Address", false, 126, 1000, 953, 1040), flowNode(address, false, 126, 1040, 953, 1090),
		flowNode("Fingerprint", false, 126, 1100, 953, 1140), flowNode(fingerprint, false, 126, 1140, 953, 1240),
		flowNode("Cancel", true, 100, 1800, 400, 1960), flowNode("Trust and pair", true, 500, 1800, 1020, 1960))
}

// systemAskScreen is the dialog of the system that asks to let the app take pictures: the button that lets it while it is used
// is above the one for this time only.
func systemAskScreen() string {
	return cover("Allow vfox+ to take pictures and record video?", flowNode("While using the app", true, 100, 1450, 980, 1550),
		flowNode("Only this time", true, 100, 1560, 980, 1660), flowNode("Don't allow", true, 100, 1670, 980, 1770))
}

func deniedScreen() string {
	return cover("Camera access is off", flowNode("Cancel", true, 100, 1800, 400, 1960), flowNode("Open settings", true, 500, 1800, 1020, 1960))
}

func mustParse(t *testing.T, dump string) screen {
	t.Helper()
	shot, err := parseScreen([]byte(dump))
	if err != nil {
		t.Fatal(err)
	}
	return shot
}

func TestScanScreenTellsWhatThePairingPageShows(t *testing.T) {
	for _, tc := range []struct {
		name string
		dump string
		want scanState
	}{
		{"the page of the pairing", pairingScreen(""), scanIdle},
		{"the preview that says what to do", cameraScreen("Point the camera at the code."), scanAiming},
		{"the preview in Chinese", cover("配对", flowNode("拍照", true, 60, 900, 500, 1000), flowNode("请把相机对准二维码。", false, 100, 700, 980, 780)), scanAiming},
		{"the preview of a code that is no link", cameraScreen("That code is not a pairing link."), scanNotLink},
		{"the note of a phone with no camera", pairingScreen("The camera is not available."), scanNoCamera},
		{"the dialog that says that the camera is off", deniedScreen(), scanDenied},
		{"the dialog of the system", systemAskScreen(), scanAsking},
		{"the dialog of the trust with its button", trustScreen("10.0.2.2:8369", scanFingerprint), scanTrust},
		{"the dialog of the trust in Chinese", cover("信任这台电脑吗？", flowNode("信任并配对", true, 500, 1800, 1020, 1960)), scanTrust},
		{"the dialog of the trust that looks for the computer", cover("Trust this computer?", flowNode("Cancel", true, 100, 1800, 400, 1960)), scanProbing},
		{"the dialog that the computer did not answer", unreachableScreen, scanUnreachable},
		{"the overview", pageScreen("Overview", ""), scanOther},
	} {
		if got := scanScreen(mustParse(t, tc.dump)); got != tc.want {
			t.Errorf("%s: scanScreen = %v, want %v", tc.name, got, tc.want)
		}
	}
	if got := scanTrust.String(); got != "the dialog of the trust" {
		t.Errorf("scanTrust.String() = %q", got)
	}
}

func TestTrustDialogShowsWhatThePersonCompares(t *testing.T) {
	got, err := trustDialogShows(mustParse(t, trustScreen("10.0.2.2:8369", "aa:bb:cc:dd:ee:ff:00:11")), "10.0.2.2:8369")
	if err != nil || got != "AA:BB:CC:DD:EE:FF:00:11" {
		t.Fatalf("trustDialogShows = %q, %v, want the fingerprint in capitals", got, err)
	}
	zh := cover("信任这台电脑吗？", flowNode("地址", false, 1, 1, 2, 2), flowNode("10.0.2.2:8369", false, 1, 3, 2, 4),
		flowNode("指纹", false, 1, 5, 2, 6), flowNode(scanFingerprint, false, 1, 7, 2, 8))
	if got, err := trustDialogShows(mustParse(t, zh), "10.0.2.2:8369"); err != nil || got != scanFingerprint {
		t.Errorf("the dialog in Chinese: trustDialogShows = %q, %v", got, err)
	}
	for _, tc := range []struct {
		name, dump, want string
	}{
		{"no title", cover("Pair", flowNode("Address", false, 1, 1, 2, 2), flowNode("10.0.2.2:8369", false, 1, 3, 2, 4),
			flowNode("Fingerprint", false, 1, 5, 2, 6), flowNode(scanFingerprint, false, 1, 7, 2, 8)), "no title"},
		{"another address", trustScreen("10.0.2.2:9999", scanFingerprint), "is not 10.0.2.2:8369"},
		{"an address that is only a part of a line", cover("Trust this computer?", flowNode("Address", false, 1, 1, 2, 2),
			flowNode("Pair with 10.0.2.2:8369 now", false, 1, 3, 2, 4), flowNode("Fingerprint", false, 1, 5, 2, 6),
			flowNode(scanFingerprint, false, 1, 7, 2, 8)), "is not 10.0.2.2:8369"},
		{"no name of the address", cover("Trust this computer?", flowNode("10.0.2.2:8369", false, 1, 3, 2, 4), flowNode("Fingerprint", false, 1, 5, 2, 6),
			flowNode(scanFingerprint, false, 1, 7, 2, 8)), `no "Address"`},
		{"no name of the fingerprint", cover("Trust this computer?", flowNode("Address", false, 1, 1, 2, 2), flowNode("10.0.2.2:8369", false, 1, 3, 2, 4),
			flowNode(scanFingerprint, false, 1, 7, 2, 8)), `no "Fingerprint"`},
		{"a fingerprint that is no fingerprint", trustScreen("10.0.2.2:8369", "AA:BB"), "shows no fingerprint"},
	} {
		if _, err := trustDialogShows(mustParse(t, tc.dump), "10.0.2.2:8369"); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: trustDialogShows error = %v, want %q", tc.name, err, tc.want)
		}
	}
}

func TestCameraLinesPicksWhatTheLogSaysOfTheCamera(t *testing.T) {
	log := strings.Join([]string{
		"11-20 10:00:00.000  100  100 I Camera3-Device: opened",
		"11-20 10:00:00.100  100  100 D SurfaceFlinger: frame",
		"11-20 10:00:00.200  200  200 W ImageAnalysis: no frame",
		"11-20 10:00:00.300  200  200 I mygo    : vfoxplus: paired host=10.0.2.2",
		"11-20 10:00:00.400  300  300 E CameraX: bind failed",
		"11-20 10:00:00.500  100  100 D SurfaceFlinger: frame",
	}, "\n")
	got := strings.Split(cameraLines(log, 100), "\n")
	if len(got) != 4 || !strings.Contains(got[0], "Camera3-Device") || !strings.Contains(got[3], "bind failed") {
		t.Errorf("cameraLines = %q, want the four lines that name the camera, the analysis or the app", got)
	}
	if got := strings.Split(cameraLines(log, 2), "\n"); len(got) != 2 || !strings.Contains(got[1], "bind failed") {
		t.Errorf("cameraLines(log, 2) = %q, want the last two", got)
	}
	if got := cameraLines("", 5); got != "" {
		t.Errorf("cameraLines of nothing = %q", got)
	}
}

func TestHostPortIsTheAddressTheDialogShows(t *testing.T) {
	if got, ok := hostPort("https://10.0.2.2:8369/auth/connect/abc"); !ok || got != "10.0.2.2:8369" {
		t.Errorf("hostPort = %q, %v", got, ok)
	}
	if got, ok := hostPort("not a link"); ok {
		t.Errorf("hostPort(not a link) = %q", got)
	}
}

func TestClosestBelowPicksTheButtonOfTheCardUnderTheTitle(t *testing.T) {
	// The card of the language of the application is over the card of the language of the screens, and has the same buttons.
	screen := pageIn(englishTabs, "Settings",
		flowNode("Application language", false, 40, 300, 700, 360), flowNode("简体中文", true, 700, 380, 1020, 480),
		flowNode("Interface language", false, 40, 700, 700, 760), flowNode("English", true, 370, 780, 690, 880),
		flowNode("简体中文", true, 700, 780, 1020, 880), flowNode("简体中文", false, 700, 900, 1020, 940),
		flowNode("简体中文", true, 700, 1200, 1020, 1300))
	shot := mustParse(t, screen)
	title, ok := highest(shot.elements, screenLanguageLabel)
	if !ok {
		t.Fatal("no title")
	}
	got, ok := closestBelow(shot.elements, title, chineseScreens.segment)
	if !ok {
		t.Fatal("no button under the title")
	}
	if x, y := got.center(); x != 860 || y != 830 {
		t.Errorf("the button is at %d %d, want the one of the card under the title, 860 830", x, y)
	}
	if _, ok := closestBelow(shot.elements, title, regexp.MustCompile(`^Nothing$`)); ok {
		t.Error("a button that has no such label was found")
	}
	// A button that is only under the screen, with no size, is none.
	unseen := mustParse(t, pageIn(englishTabs, "Settings", flowNode("Interface language", false, 40, 700, 700, 760), flowNode("简体中文", true, 0, 0, 0, 0)))
	title, _ = highest(unseen.elements, screenLanguageLabel)
	if _, ok := closestBelow(unseen.elements, title, chineseScreens.segment); ok {
		t.Error("an element without a size was found")
	}
}

func TestTypeTextTypesOnlyWhatTheKeysOfTheVirtualKeyboardHave(t *testing.T) {
	var typed []string
	m := &screenMachine{now: "overview", screens: map[string]string{"overview": pageScreen("Overview", "")}, typed: func(text string) { typed = append(typed, text) }}
	d := &fakeDevice{machine: m, fails: map[string]bool{}}
	s := d.session()
	if err := s.typeText("install java 21"); err != nil {
		t.Fatal(err)
	}
	if want := []string{"install%sjava%s21"}; !slices.Equal(typed, want) {
		t.Errorf("typed %q, want %q: the space is spelled %%s", typed, want)
	}
	for _, text := range []string{"预演", "", " install", "install  java", "rm -rf /", "a;b", "it's"} {
		if err := s.typeText(text); err == nil {
			t.Errorf("typeText(%q) succeeded", text)
		}
	}
	if len(typed) != 1 {
		t.Errorf("a text that cannot be typed was sent to the device: %q", typed)
	}
	d.fails["shell input text plan"] = true
	if err := s.typeText("plan"); err == nil || !strings.Contains(err.Error(), `typing "plan"`) {
		t.Errorf("typeText with a device that fails: err = %v", err)
	}
}

// scanScene is the pairing page of the app with the camera of the emulator: the camera shows the preview with the tap on Photo, and
// reads the code at its second look at it where the picture that the emulator shows has one that the live reading catches, which opens
// the dialog of the trust.
//
// The emulator is what the first run of --check-live-scan measured: the preview shows a window of the picture, zoomed in (window), and
// the screenshots that the device takes of it are made of the picture that it was given, through that window, with the line and the
// buttons of the app over it (emulatedScreen), black for the first frames (blank). The live reading catches a code where all of its
// dark pixels are in the window, which is what a camera that is given the picture whole and shows a part of it does to a code that is
// in the middle of the picture; reads, where a test gives it, says for each opening of the camera on a picture of a code (not for the
// openings on the picture of the gradient) whether it does, whatever the picture is.
type scanScene struct {
	m    *screenMachine
	file string
	// reads says, for each opening of the camera on a picture of a code, whether its live reading catches the code, in place of the window.
	reads []bool
	// window is the part of the picture that the preview shows, blank how many screenshots of the preview are black after the camera
	// opens, and gain a camera that gives the red a fraction of what it was given (0 for one that gives the colours that it was given).
	// readAfter is how many looks at the preview the live reading takes to catch a code that it can, and plain a screen whose overlays have
	// no blue that is the one of the gradient, as those of the app have none.
	window    image.Rectangle
	blank     int
	gain      float64
	readAfter int
	plain     bool
	// photoTo is the screen that the tap on Photo leads to, and unanswered how many of the first taps on the button of the trust are
	// answered by the dialog that says that the computer did not answer.
	photoTo    string
	unanswered int
	// dialog is the screen of the dialog of the trust, which the camera opens.
	dialog string
	// opened counts the openings of the camera, of all the pictures, codes counts those on a picture of a code, looks the looks at the
	// preview since the last opening, frames the screenshots of it, and trusts the taps on the button of the trust; pictures keep the file
	// of the camera as each opening found it, and shown is the one that the camera shows now.
	opened, codes, looks, frames, trusts int
	pictures                             [][]byte
	shown                                image.Image
	// gradient is the picture of the calibration, to tell its opening from the others.
	gradient []byte
}

func newScanScene(t *testing.T, reads ...bool) *scanScene {
	t.Helper()
	gradient, err := calibrationPicture()
	if err != nil {
		t.Fatal(err)
	}
	sc := &scanScene{reads: reads, file: filepath.Join(t.TempDir(), "camera", "back.png"), photoTo: "camera", gradient: gradient,
		// The window that the first run measured.
		window: image.Rect(1, 214, 719, 745), blank: 1, readAfter: 5,
		dialog: trustScreen("10.0.2.2:8369", scanFingerprint)}
	if err := writeFile(sc.file, "the picture that the emulator starts with"); err != nil {
		t.Fatal(err)
	}
	sc.m = &screenMachine{
		now: "pairing",
		screens: map[string]string{
			"pairing":     pairingScreen(""),
			"camera":      cameraScreen("Point the camera at the code."),
			"nocamera":    pairingScreen("The camera is not available."),
			"denied":      deniedScreen(),
			"asking":      systemAskScreen(),
			"unreachable": unreachableScreen,
			"confirm":     confirmScreen,
			"overview":    pageScreen("Overview", ""),
			"projects":    pageScreen("Projects", ""),
			"toolchain":   pageScreen("Toolchain", ""),
			"settings":    pageScreen("Settings", ""),
		},
		next: map[string]map[string]string{
			"pairing":     {},
			"camera":      {stopTap: "pairing", shootTap: "trust"},
			"trust":       {trustTap: "overview", cancelTap: "pairing"},
			"unreachable": {dialogCloseTap: "pairing"},
			"asking":      {allowTap: "camera", onceTap: "camera"},
			"confirm":     {"540 1880": "overview"},
			"denied":      {},
		},
	}
	for _, name := range []string{"overview", "projects", "toolchain", "settings"} {
		sc.m.next[name] = tabTapsOf(tabScreens, nil)
	}
	sc.m.screens["trust"] = sc.dialog
	sc.m.tapped = func(tap string) {
		switch {
		case tap == photoTap && sc.m.now == "pairing":
			sc.opened++
			sc.looks, sc.frames = 0, 0
			data, _ := os.ReadFile(sc.file)
			sc.pictures = append(sc.pictures, data)
			sc.shown, _ = png.Decode(bytes.NewReader(data))
			if !bytes.Equal(data, sc.gradient) && !darkGround(sc.shown) {
				sc.codes++
			}
			sc.m.next["pairing"][photoTap] = sc.photoTo
		case tap == trustTap && sc.m.now == "trust":
			sc.trusts++
			sc.m.next["trust"][trustTap] = "overview"
			if sc.trusts <= sc.unanswered {
				sc.m.next["trust"][trustTap] = "unreachable"
			}
		}
	}
	// The screenshot of the preview is the picture of the camera through the window, over the screen of the emulator.
	sc.m.shot = func() []byte {
		if sc.m.now != "camera" || sc.shown == nil {
			return nil
		}
		sc.frames++
		e := &emulatedScreen{rect: ciPreview, origin: sc.window.Min, scale: float64(ciPreview.Dx()) / float64(sc.window.Dx()), overlays: !sc.plain,
			black: sc.frames <= sc.blank, noise: 2, seed: uint32(sc.frames), gain: sc.gain} //nolint:gosec // a count of a few frames
		var out bytes.Buffer
		if err := png.Encode(&out, e.render(sc.shown)); err != nil {
			t.Fatal(err)
		}
		return out.Bytes()
	}
	sc.m.afterDump = func() {
		if sc.m.now != "camera" {
			return
		}
		sc.looks++
		if sc.looks >= sc.readAfter && sc.reading() {
			sc.m.now = "trust"
		}
	}
	return sc
}

// reading reports whether the live reading catches the code that the camera shows now: the one that a test says it does, or one that is
// whole in the window.
func (sc *scanScene) reading() bool {
	// The live reading passes a code that is light on dark by, which the photo alone reads (photoread.go).
	if sc.shown == nil || len(sc.pictures) == 0 || bytes.Equal(sc.pictures[len(sc.pictures)-1], sc.gradient) || darkGround(sc.shown) {
		return false
	}
	if sc.reads != nil {
		return sc.codes <= len(sc.reads) && sc.reads[sc.codes-1]
	}
	return sc.inWindow()
}

// darkGround says whether the picture has a black corner, as the picture whose code is light on dark has.
func darkGround(picture image.Image) bool {
	r, g, b, _ := picture.At(picture.Bounds().Min.X, picture.Bounds().Min.Y).RGBA()
	return r == 0 && g == 0 && b == 0
}

// inWindow says whether the picture that is shown has all of its dark pixels in the window, and some.
func (sc *scanScene) inWindow() bool {
	b := sc.shown.Bounds()
	dark := 0
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			if r, _, _, _ := sc.shown.At(x, y).RGBA(); r != 0 {
				continue
			}
			if !image.Pt(x, y).In(sc.window) {
				return false
			}
			dark++
		}
	}
	return dark > 0
}

// scanRun is the result of a pairing by the camera.
type scanRun struct {
	d      *fakeDevice
	output string
	shots  string
	link   string
	codes  int
	match  []string
	err    error
}

// run pairs by the camera on a device whose log is logs, the line of the pairing with scanFingerprint where it is none.
func (sc *scanScene) run(t *testing.T, tune func(*fakeDevice, *config), logs ...string) scanRun {
	t.Helper()
	if sc.dialog != "" {
		sc.m.screens["trust"] = sc.dialog
	}
	dir := t.TempDir()
	var output strings.Builder
	d := &fakeDevice{machine: sc.m, logs: logs, fails: map[string]bool{}}
	if len(logs) == 0 {
		d.logs = []string{pairedLogText("10.0.2.2", scanFingerprint)}
	}
	s := d.session()
	s.log = &output
	c := config{shots: filepath.Join(dir, "shots"), checkLiveScan: sc.file}
	if tune != nil {
		tune(d, &c)
	}
	linkFile := filepath.Join(dir, "link.txt")
	run := scanRun{d: d, shots: c.shots, link: linkFile}
	links := &pairingLinks{
		file: linkFile,
		code: func() (string, string, error) {
			run.codes++
			return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", run.codes), computerCode, nil
		},
	}
	run.match, run.err = s.pairByScan(c, "dev.vfox.vfoxplus", links)
	run.output = output.String()
	return run
}

func (r scanRun) has(t *testing.T, name string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(r.shots, name)); err != nil {
		t.Errorf("the run left no %s: %v", name, err)
	}
}

// codePicture is the picture of the code of the computer in the middle of the whole picture, as the first run gave it to the camera.
func codePicture(t *testing.T, share float64) image.Image {
	t.Helper()
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	data, _, _, err := cameraPictureIn(matrix, image.Rect(0, 0, cameraWidth, cameraHeight), share)
	if err != nil {
		t.Fatal(err)
	}
	return decoded(t, data)
}

// TestTheSceneDoesNotReadACodeThatTheWindowCuts is the first run of --check-live-scan: the code in the middle of the picture, 540 pixels
// wide at 370 from the left, is cut by the window of 718 pixels that the preview showed, and the live reading catches nothing.
func TestTheSceneDoesNotReadACodeThatTheWindowCuts(t *testing.T) {
	sc := newScanScene(t)
	sc.shown = codePicture(t, 0.5625)
	if b, _ := darkBounds(t, sc.shown); b.Min.X != 370+4*12 || b.Max.X != 370+540-4*12 {
		t.Fatalf("the code of the first run is at x %d to %d, want 418 to 862", b.Min.X, b.Max.X)
	}
	if sc.inWindow() {
		t.Error("the code in the middle of the picture is read through a window that cuts it")
	}
}

func TestPairByScanReadsTheCodeOfTheComputerFromTheCamera(t *testing.T) {
	// No reads: the camera catches the code where it is whole in the window that the preview shows, which is the window of the first run.
	sc := newScanScene(t)
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	if r.match[1] != "10.0.2.2" || r.match[2] != scanFingerprint {
		t.Errorf("match = %v, want the line of the pairing", r.match)
	}
	// The camera was opened twice: on the picture of the gradient, which tells the window, and on the picture of the code in it.
	if sc.opened != 2 || len(sc.pictures) != 2 || sc.codes != 1 {
		t.Fatalf("the camera was opened %d times, on %d pictures of a code, want twice and once", sc.opened, sc.codes)
	}
	if !bytes.Equal(sc.pictures[0], sc.gradient) {
		t.Error("the first picture of the camera is not the gradient")
	}
	img, err := png.Decode(bytes.NewReader(sc.pictures[1]))
	if err != nil {
		t.Fatalf("the camera showed %.40q, not a picture: %v", sc.pictures[1], err)
	}
	if b := img.Bounds(); b.Dx() != cameraWidth || b.Dy() != cameraHeight {
		t.Errorf("the picture of the camera is %d by %d, want %d by %d", b.Dx(), b.Dy(), cameraWidth, cameraHeight)
	}
	// The code is in the window, with its quiet zone, and in the middle of it.
	bounds, count := darkBounds(t, img)
	if count == 0 || !bounds.In(sc.window) {
		t.Errorf("the dark pixels of the code, %v, are not in the window %v", bounds, sc.window)
	}
	if mx, my := (bounds.Min.X+bounds.Max.X)/2, (bounds.Min.Y+bounds.Max.Y)/2; absInt(mx-(sc.window.Min.X+sc.window.Max.X)/2) > 8 || absInt(my-(sc.window.Min.Y+sc.window.Max.Y)/2) > 8 {
		t.Errorf("the code is centred at %d, %d, not in the middle of the window %v", mx, my, sc.window)
	}
	// The link did not come in through a deep link: the camera read it. The camera was allowed beforehand.
	if got := deepLinkCommands(r.d); got != 0 {
		t.Errorf("the app was opened with a link %d times, want 0: the camera reads it", got)
	}
	if !slices.Contains(r.d.commands, "shell pm grant dev.vfox.vfoxplus "+cameraPermission) {
		t.Errorf("the camera was not allowed beforehand: %q", r.d.commands)
	}
	// Photo for the gradient, the stop of that preview, Photo for the code, and the button that trusts the computer.
	if want := []string{photoTap, stopTap, photoTap, trustTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v", r.d.taps, want)
	}
	if got, want := readText(t, r.link), "https://10.0.2.2:8369/auth/connect/tok1\n"; got != want {
		t.Errorf("the file of the link holds %q, want %q", got, want)
	}
	for _, want := range []string{
		"live scan: START",
		"live scan: try 1 of 3: the camera shows a picture of 1280 by 960 pixels that is the colour of the place of each pixel",
		"live scan: try 1 of 3: calibration: the preview, 995x735 at 42,832 on the screen, shows x from ",
		"where a pixel of it is 1.38",
		"live scan: try 1 of 3: the camera shows a picture of 1280 by 960 pixels with the code in the middle of the window that the preview shows (x ",
		"7 pixels a module, of the code of 10.0.2.2:8369; tapping Photo",
		"live scan: the camera is on, and the app points it at the code",
		"live scan: live-scan-1: the black of the code is at x ",
		`in the dialog "Trust this computer?", whether to trust 10.0.2.2:8369, fingerprint ` + scanFingerprint,
		"live scan: PASS: the camera read the code",
	} {
		if !strings.Contains(r.output, want) {
			t.Errorf("the output has no %q:\n%s", want, r.output)
		}
	}
	if strings.Contains(r.output, "warning") {
		t.Errorf("the output has a warning where the code is in its place:\n%s", r.output)
	}
	for _, name := range []string{"confirm.xml", "live-scan-1-viewfinder.png", "live-scan-1-calibration.png", "live-scan-1-picture.png"} {
		r.has(t, name)
	}
	// The picture that was kept is the one that the camera was given, and the screenshot of the calibration is a screenshot.
	if got, _ := os.ReadFile(filepath.Join(r.shots, "live-scan-1-picture.png")); !bytes.Equal(got, sc.pictures[1]) {
		t.Error("live-scan-1-picture.png is not the picture that the camera was given")
	}
	if got, _ := os.ReadFile(filepath.Join(r.shots, "live-scan-1-calibration.png")); decoded(t, got).Bounds().Dy() != screenHeight {
		t.Error("live-scan-1-calibration.png is not a screenshot of the screen")
	}
}

// TestPairByScanReadsTheCodeWhereverThePreviewShowsThePicture is what the calibration is for: whichever part of the picture the preview
// shows, and however zoomed, the code that the tool draws is whole in it, and the camera reads it.
func TestPairByScanReadsTheCodeWhereverThePreviewShowsThePicture(t *testing.T) {
	for _, window := range []image.Rectangle{
		image.Rect(1, 214, 719, 745),
		image.Rect(281, 211, 999, 749),
		image.Rect(562, 422, 1280, 960),
		image.Rect(0, 0, 1000, 738),
		image.Rect(300, 100, 900, 545),
	} {
		t.Run(window.String(), func(t *testing.T) {
			sc := newScanScene(t)
			sc.window = window
			r := sc.run(t, nil)
			if r.err != nil {
				t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
			}
			if sc.opened != 2 {
				t.Errorf("the camera was opened %d times, want twice: the code is read in the first try", sc.opened)
			}
		})
	}
}

func TestPairByScanTriesAgainWithANewCodeWhereTheCameraReadsNothing(t *testing.T) {
	sc := newScanScene(t, false, true)
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	// The first try: the gradient, and a code in the window that nothing read. The second try: the code over the whole picture, with no
	// window to measure, which the camera read.
	if sc.opened != 3 || sc.codes != 2 || r.codes != 2 {
		t.Errorf("the camera was opened %d times, on %d pictures of a code, with %d codes made, want 3, 2 and 2: each try has a code of its own", sc.opened, sc.codes, r.codes)
	}
	// The preview is stopped with its Cancel, and Photo opens the camera again.
	if want := []string{photoTap, stopTap, photoTap, stopTap, photoTap, trustTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v", r.d.taps, want)
	}
	if got, want := readText(t, r.link), "https://10.0.2.2:8369/auth/connect/tok2\n"; got != want {
		t.Errorf("the file of the link holds %q, want the second code %q", got, want)
	}
	for _, want := range []string{"live scan: try 1 of 3 failed: no dialog of the trust within 45s", "trying again with a new code",
		"live scan: try 2 of 3: the camera shows a picture of 1280 by 960 pixels with the code 20 times over it, 5 pixels a module"} {
		if !strings.Contains(r.output, want) {
			t.Errorf("the output has no %q:\n%s", want, r.output)
		}
	}
	// The second picture needs no window: no gradient was shown for it.
	if got := strings.Count(r.output, "calibration:"); got != 1 {
		t.Errorf("the window was measured %d times, want once (the picture of the second try does not need it)", got)
	}
	r.has(t, "live-scan-1-no-dialog.xml")
	r.has(t, "live-scan-1-no-dialog.png")
	r.has(t, "live-scan-2-picture.png")
}

func TestPairByScanGivesUpAfterThreeTriesAndKeepsWhatExplainsTheCamera(t *testing.T) {
	sc := newScanScene(t, false, false, false)
	r := sc.run(t, nil)
	if r.err == nil {
		t.Fatalf("pairByScan paired where the camera read nothing\n%s", r.output)
	}
	for _, want := range []string{"live scan: ", "paired nothing in 3 tries", "no dialog of the trust within 45s", "Point the camera at the code."} {
		if !strings.Contains(r.err.Error(), want) {
			t.Errorf("the error %q does not say %q", r.err, want)
		}
	}
	// The first and the third try measure the window and show a code in it, the second shows the code over the picture.
	if sc.opened != 5 || sc.codes != 3 {
		t.Errorf("the camera was opened %d times, on %d pictures of a code, want 5 and 3", sc.opened, sc.codes)
	}
	report := readText(t, filepath.Join(r.shots, "live-scan-camera.txt"))
	for _, want := range []string{"what the tries of the scan measured and showed the camera:", "try 1 of 3: calibration:", "try 3 of 3: calibration:",
		"with the code 20 times over it", "$ pm list features | grep -i camera", "$ dumpsys media.camera", "$ getprop | grep -i -E 'camera|qemu'", "$ logcat -d"} {
		if !strings.Contains(report, want) {
			t.Errorf("the evidence of the camera has no %q:\n%s", want, report)
		}
	}
	for _, name := range []string{"live-scan-1-no-dialog.xml", "live-scan-2-no-dialog.xml", "live-scan-3-no-dialog.xml",
		"live-scan-1-picture.png", "live-scan-2-picture.png", "live-scan-3-picture.png", "live-scan-1-calibration.png", "live-scan-3-calibration.png"} {
		r.has(t, name)
	}
}

func TestPairByScanStopsAtOnceWhereTheAppHasNoCamera(t *testing.T) {
	sc := newScanScene(t)
	sc.photoTo = "nocamera"
	r := sc.run(t, nil)
	if r.err == nil || !strings.Contains(r.err.Error(), "The camera is not available.") || !strings.Contains(r.err.Error(), "-camera-back imagefile:") {
		t.Fatalf("pairByScan = %v, want the camera that the app cannot use, with what the emulator has to be started with", r.err)
	}
	if sc.opened != 1 {
		t.Errorf("the camera was opened %d times, want once: a phone with no camera is not a try again", sc.opened)
	}
	r.has(t, "live-scan-1-no-camera.xml")
	r.has(t, "live-scan-camera.txt")
}

func TestPairByScanStopsAtOnceWhereTheCameraIsOffForTheApp(t *testing.T) {
	sc := newScanScene(t)
	sc.photoTo = "denied"
	r := sc.run(t, nil)
	if r.err == nil || !strings.Contains(r.err.Error(), "camera access is off") {
		t.Fatalf("pairByScan = %v, want the camera that is not allowed", r.err)
	}
	if sc.opened != 1 {
		t.Errorf("the camera was opened %d times, want once", sc.opened)
	}
}

func TestPairByScanAllowsTheDialogOfTheSystemForAsAsLongAsTheAppIsUsed(t *testing.T) {
	sc := newScanScene(t)
	sc.photoTo = "asking"
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	// Each opening of the camera is answered by the dialog, here, and the upper button of it is the one that is tapped.
	if want := []string{photoTap, allowTap, stopTap, photoTap, allowTap, trustTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v: the button that allows the camera while the app is used, which is the upper one", r.d.taps, want)
	}
	if !strings.Contains(r.output, "the system asks to let the app take pictures: allowing it") {
		t.Errorf("the output does not say that the dialog was answered:\n%s", r.output)
	}
}

func TestPairByScanGoesOnWhereTheGrantOfTheCameraIsRefused(t *testing.T) {
	sc := newScanScene(t)
	r := sc.run(t, func(d *fakeDevice, _ *config) { d.fails["shell pm grant dev.vfox.vfoxplus "+cameraPermission] = true })
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	if !strings.Contains(r.output, "live scan: warning: the camera was not granted to the app beforehand") {
		t.Errorf("the output does not say that the grant failed:\n%s", r.output)
	}
}

func TestPairByScanFailsOnADialogThatNamesAnotherComputer(t *testing.T) {
	sc := newScanScene(t)
	sc.dialog = trustScreen("10.0.2.2:9999", scanFingerprint)
	r := sc.run(t, nil)
	if r.err == nil || !strings.Contains(r.err.Error(), "the address that the dialog shows is not 10.0.2.2:8369") {
		t.Fatalf("pairByScan = %v, want the address of another computer", r.err)
	}
	if want := []string{photoTap, stopTap, photoTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v: the computer is not trusted", r.d.taps, want)
	}
	r.has(t, "live-scan-1-dialog.xml")
}

func TestPairByScanFailsOnAFingerprintThatTheAppDidNotPairWith(t *testing.T) {
	sc := newScanScene(t)
	r := sc.run(t, nil, pairedLogText("10.0.2.2", "11:22:33:44:55:66:77:88"))
	if r.err == nil || !strings.Contains(r.err.Error(), "paired with the fingerprint 11:22:33:44:55:66:77:88") ||
		!strings.Contains(r.err.Error(), "showed "+scanFingerprint) {
		t.Fatalf("pairByScan = %v, want the two fingerprints", r.err)
	}
}

func TestPairByScanTriesAgainWhereTheComputerDoesNotAnswer(t *testing.T) {
	sc := newScanScene(t, true, true)
	sc.unanswered = 1
	// The log is read once by the first wait for the pairing, and once more as the dialog that says that the computer did not answer
	// shows, before the second wait for it.
	r := sc.run(t, nil, "", "", pairedLogText("10.0.2.2", scanFingerprint))
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	// The window is measured in the first try, and the second shows the code over the picture.
	if sc.opened != 3 {
		t.Errorf("the camera was opened %d times, want 3", sc.opened)
	}
	if want := []string{photoTap, stopTap, photoTap, trustTap, dialogCloseTap, photoTap, trustTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v: the dialog that says that the computer did not answer is closed", r.d.taps, want)
	}
	if !strings.Contains(r.output, "live scan: try 1 of 3 failed: the computer did not answer the pairing") {
		t.Errorf("the output does not say why the first try failed:\n%s", r.output)
	}
	r.has(t, "live-scan-1-pairing-unreachable.xml")
}

func TestPairByScanNeedsTheFileOfTheCamera(t *testing.T) {
	sc := newScanScene(t)
	if err := os.Remove(sc.file); err != nil {
		t.Fatal(err)
	}
	r := sc.run(t, nil)
	if r.err == nil || !strings.Contains(r.err.Error(), "the file of the camera is not there") || !strings.Contains(r.err.Error(), "-camera-back imagefile:") {
		t.Fatalf("pairByScan = %v, want the file of the camera that is not there", r.err)
	}
	if len(r.d.taps) != 0 {
		t.Errorf("the device was tapped without a camera file: %v", r.d.taps)
	}
}

func TestPairByScanNeedsAComputerThatMakesCodes(t *testing.T) {
	sc := newScanScene(t)
	d := &fakeDevice{machine: sc.m, logs: []string{pairedLogText("10.0.2.2", scanFingerprint)}}
	s := d.session()
	_, err := s.pairByScan(config{shots: t.TempDir(), checkLiveScan: sc.file}, "dev.vfox.vfoxplus", &pairingLinks{})
	if err == nil || !strings.Contains(err.Error(), "no computer makes pairing codes") {
		t.Fatalf("pairByScan = %v, want the missing computer", err)
	}
}

// TestPairByScanGivesTheCodeOverThePictureWhereTheWindowIsNotMeasured is the way on where the preview never shows the gradient: the
// camera gives no frame in time, so nothing says where the window is, and the picture of the try has the code over all of it.
func TestPairByScanGivesTheCodeOverThePictureWhereTheWindowIsNotMeasured(t *testing.T) {
	sc := newScanScene(t, true)
	// Black for more screenshots than the calibration takes in the time that it is given, and the dialog after the viewfinder gave up.
	sc.blank, sc.readAfter, sc.plain = 1000, 15, true
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	for _, want := range []string{"try 1 of 3: warning: the window that the preview shows was not measured (no view of the gradient within 1m0s of the tap on Photo",
		"as many times as fit, instead", "with the code 20 times over it, 5 pixels a module",
		"live-scan-1: warning: the preview is still black 20s after the app pointed the camera at the code"} {
		if !strings.Contains(r.output, want) {
			t.Errorf("the output has no %q:\n%s", want, r.output)
		}
	}
	if want := []string{photoTap, stopTap, photoTap, trustTap}; !slices.Equal(r.d.taps, want) {
		t.Errorf("taps = %v, want %v", r.d.taps, want)
	}
	// What the camera showed is kept: the black screenshot of the viewfinder, and the dump and the screenshot of the calibration.
	for _, name := range []string{"live-scan-1-viewfinder.png", "live-scan-1-calibration.xml", "live-scan-1-calibration.png", "live-scan-1-picture.png"} {
		r.has(t, name)
	}
}

// TestPairByScanDoesNotWaitOutAPreviewWhoseColoursAreWrong is the camera that does not give the colours that it was given: the window is
// not what such colours say, and there is no use in waiting for them to change.
func TestPairByScanDoesNotWaitOutAPreviewWhoseColoursAreWrong(t *testing.T) {
	sc := newScanScene(t, true)
	sc.gain = 0.8
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	if !strings.Contains(r.output, "the preview shows the gradient, and not as a view of the picture that holds (4 looks in a row)") ||
		!strings.Contains(r.output, "scale and a shift") {
		t.Errorf("the output does not say why the window was not measured:\n%s", r.output)
	}
	if strings.Contains(r.output, "within 1m0s") {
		t.Errorf("the tool waited the minute out for colours that do not change:\n%s", r.output)
	}
}

// TestPairByScanWaitsForTheFirstFrameOfTheCamera is the black preview of the first look of the first run: the screenshot of the viewfinder
// is taken once the preview shows the picture.
func TestPairByScanWaitsForTheFirstFrameOfTheCamera(t *testing.T) {
	sc := newScanScene(t)
	sc.blank = 3
	r := sc.run(t, nil)
	if r.err != nil {
		t.Fatalf("pairByScan = %v\n%s", r.err, r.output)
	}
	got, err := os.ReadFile(filepath.Join(r.shots, "live-scan-1-viewfinder.png"))
	if err != nil {
		t.Fatal(err)
	}
	img := decoded(t, got)
	if !pictureShown(img, ciPreview) {
		t.Error("the screenshot of the viewfinder is of a preview that is still black")
	}
	if strings.Contains(r.output, "still black") {
		t.Errorf("the output says that the preview stayed black:\n%s", r.output)
	}
}

// TestCodeOnScreenSaysWhereTheCodeIs is the check of the viewfinder against the calibration: the black of the code is looked for in the
// screenshot, and a code that is cut by the edge of the preview, or is not where the calibration says it is, is said.
func TestCodeOnScreenSaysWhereTheCodeIs(t *testing.T) {
	e := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385}
	view, err := viewOf(e.render(gradient(t)), ciPreview)
	if err != nil {
		t.Fatal(err)
	}
	matrix, err := codeModules(computerCode)
	if err != nil {
		t.Fatal(err)
	}
	line := mustParse(t, cameraScreen("Point the camera at the code."))
	for _, tc := range []struct {
		name    string
		picture func() image.Image
		want    []string
		not     []string
	}{
		{"the code in the window", func() image.Image {
			data, _, _, _ := cameraPictureIn(matrix, view.window, 0.60)
			return decoded(t, data)
		}, []string{"the black of the code is at x"}, []string{"warning"}},
		{"the code in the middle of the picture, cut at the right edge", func() image.Image { return codePicture(t, 0.5625) },
			[]string{"touches the edge of the preview"}, nil},
		{"the code that is not where the calibration says", func() image.Image {
			data, _, _, _ := cameraPictureIn(matrix, image.Rect(1, 214, 400, 745), 0.60)
			return decoded(t, data)
		}, []string{"not where the calibration says it is"}, nil},
		{"no code", func() image.Image { return decoded(t, mustPicture(t, whiteCameraPicture())) }, []string{"no black pixel of the code is in the preview"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, module, at, err := cameraPictureIn(matrix, view.window, 0.60)
			if err != nil {
				t.Fatal(err)
			}
			var output strings.Builder
			s := (&fakeDevice{}).session()
			s.log = &output
			var report strings.Builder
			try := scanTry{name: "live-scan-1", view: &view, shows: scanShows{code: at, module: module}, report: &report}
			shot := &emulatedScreen{rect: ciPreview, origin: image.Pt(1, 214), scale: 1.385, overlays: true}
			s.codeOnScreen(try, line, shot.render(tc.picture()), ciPreview)
			for _, want := range tc.want {
				if !strings.Contains(output.String(), want) {
					t.Errorf("the output has no %q:\n%s", want, output.String())
				}
			}
			for _, not := range tc.not {
				if strings.Contains(output.String(), not) {
					t.Errorf("the output has %q:\n%s", not, output.String())
				}
			}
			if output.String() != report.String() {
				t.Errorf("the report of the evidence is not the output:\n%s\n%s", output.String(), report.String())
			}
		})
	}
}

// mustPicture is the picture as a PNG.
func mustPicture(t *testing.T, picture image.Image) []byte {
	t.Helper()
	data, err := encodeCameraPicture(picture)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

// TestMeasureWithTheLiveScanPairsByTheCameraAndMeasuresAsBefore is --check-live-scan through the whole run: the phone pairs
// by the camera in the place of the link, and what is measured after the pairing is measured as without it.
func TestMeasureWithTheLiveScanPairsByTheCameraAndMeasuresAsBefore(t *testing.T) {
	sc := newScanScene(t)
	dir := t.TempDir()
	shots := filepath.Join(dir, "shots")
	made := 0
	d := &fakeDevice{machine: sc.m, logs: []string{"", pairedLogText("10.0.2.2", scanFingerprint), pairedLogText("10.0.2.2", scanFingerprint)}}
	var output strings.Builder
	s := d.session()
	s.log = &output
	s.connect = func(loopbackFile, host string) (computer, error) {
		return computer{
			link: func() (string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), nil
			},
			code: func() (string, string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), computerCode, nil
			},
		}, nil
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: filepath.Join(dir, "link.txt"), loopbackLinkFile: "loopback.txt", linkHost: "10.0.2.2",
		shots: shots, aapt2: "aapt2", checkLiveScan: sc.file}
	if err := s.measure(c); err != nil {
		t.Fatalf("measure = %v\n%s", err, output.String())
	}
	if got := deepLinkCommands(d); got != 0 {
		t.Errorf("the app was opened with a link %d times, want 0", got)
	}
	if sc.opened != 3 {
		t.Errorf("the camera was opened %d times, want 3 times: for the photo, the gradient, and the code", sc.opened)
	}
	for _, name := range []string{"memory.txt", "memory-paired.txt"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the run wrote no %s: %v", name, err)
		}
	}
	if !strings.Contains(output.String(), "live scan: PASS") || !strings.Contains(output.String(), "paired with 10.0.2.2") {
		t.Errorf("the output does not say that the camera paired the phone:\n%s", output.String())
	}
}

// TestMeasureGoesOnWithThePlanAndThePaletteAfterALiveScanThatFailed is what the three checks are, each its own: the camera reads nothing
// in three tries, the phone is paired with the link, the plan and the palette run and pass, and the run fails with the live scan alone.
func TestMeasureGoesOnWithThePlanAndThePaletteAfterALiveScanThatFailed(t *testing.T) {
	scan := newScanScene(t, false, false, false)
	flows := newFlowScene(flowOptions{})
	// The pairing page, the camera and the dialogs are in front of the app that the flows run in: one machine of both.
	for name, screen := range scan.m.screens {
		if _, there := flows.m.screens[name]; !there {
			flows.m.screens[name] = screen
		}
	}
	for name, taps := range scan.m.next {
		if _, there := flows.m.next[name]; !there {
			flows.m.next[name] = taps
		}
	}
	scanTapped, flowTapped := scan.m.tapped, flows.m.tapped
	scanAfter, flowAfter := scan.m.afterDump, flows.m.afterDump
	flows.m.shot = scan.m.shot
	flows.m.tapped = func(tap string) { scanTapped(tap); flowTapped(tap) }
	flows.m.afterDump = func() { scanAfter(); flowAfter() }
	flows.m.now = "pairing"
	scan.m = flows.m
	made := 0
	d := &fakeDevice{machine: flows.m}
	d.logs = []string{"", "", pairedLogText("10.0.2.2", "AA:BB"), pairedLogText("10.0.2.2", "AA:BB")}
	dir := t.TempDir()
	var output strings.Builder
	s := d.session()
	s.log = &output
	s.connect = func(loopbackFile, host string) (computer, error) {
		return computer{
			link: func() (string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), nil
			},
			code: func() (string, string, error) {
				made++
				return fmt.Sprintf("https://10.0.2.2:8369/auth/connect/tok%d", made), computerCode, nil
			},
		}, nil
	}
	c := config{apk: "phone.apk", outputDir: dir, pairLinkFile: filepath.Join(dir, "link.txt"), loopbackLinkFile: "loopback.txt", linkHost: "10.0.2.2",
		shots: filepath.Join(dir, "shots"), aapt2: "aapt2", checkLiveScan: scan.file, checkPlan: true, checkPalette: true}
	err := s.measure(c)
	if err == nil || !strings.HasPrefix(err.Error(), "live scan: ") || !strings.Contains(err.Error(), "paired nothing in 3 tries") {
		t.Fatalf("measure = %v, want the live scan that read nothing", err)
	}
	if strings.Contains(err.Error(), "plan: ") || strings.Contains(err.Error(), "palette: ") {
		t.Errorf("the plan or the palette is said to have failed, where they passed: %v", err)
	}
	out := output.String()
	for _, want := range []string{"live scan: START", "live scan: FAIL: the camera paired nothing in 3 tries",
		"live scan: the phone is paired with the link instead, so that the checks after it are run", "paired with 10.0.2.2", "plan: START", "plan: PASS", "palette: START", "palette: PASS"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output has no %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "live scan: PASS") || strings.Contains(out, "plan: FAIL") || strings.Contains(out, "palette: FAIL") {
		t.Errorf("the output says that a check passed that did not, or failed that did not:\n%s", out)
	}
	if got := deepLinkCommands(d); got != 1 {
		t.Errorf("the link was opened %d times, want once: the phone is paired with it after the camera failed", got)
	}
	if scan.opened != 6 {
		t.Errorf("the camera was opened %d times, want 6 (the photo and the three tries)", scan.opened)
	}
	// The memory of the paired session is measured as it is without the camera.
	if _, err := os.Stat(filepath.Join(dir, "memory-paired.txt")); err != nil {
		t.Errorf("the run wrote no memory-paired.txt: %v", err)
	}
}

// TestMeasureEndsWithEveryCheckThatFailedAndGoesOnAfterEach is the plan that fails and the palette after it: both are in the error, in
// the log, and the palette ran.
func TestMeasureEndsWithEveryCheckThatFailedAndGoesOnAfterEach(t *testing.T) {
	sc := newFlowScene(flowOptions{noDeno: true, noInstallEntry: true})
	sc.m.now = "pairing"
	sc.m.screens["pairing"] = coverScreen("Pair with the computer", "")
	_, output, _, err := pairedRun(t, sc.m, func(c *config) { c.checkPlan, c.checkPalette = true, true })
	if err == nil || !strings.Contains(err.Error(), "plan: ") || !strings.Contains(err.Error(), "palette: ") {
		t.Fatalf("measure = %v, want the plan and the palette that failed", err)
	}
	for _, want := range []string{"plan: START", "plan: FAIL: ", "palette: START", "palette: FAIL: "} {
		if !strings.Contains(output, want) {
			t.Errorf("the output has no %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "plan: PASS") || strings.Contains(output, "palette: PASS") {
		t.Errorf("the output says that a check passed that did not:\n%s", output)
	}
}

// The screens of the flows of the plan and of the palette. The page of a tab is in English or in Chinese, as the screens of the
// app are, and the pages above the tabs and the dialogs are in English, as the run is.
// flowOptions are the ways in which the app of a test differs from the one that works.
type flowOptions struct {
	// nothingToDo has the preview of the plan say that there is nothing to do, taskFails the task fail, messageMissed the message that
	// the plan is done not show at all, and noDeno leaves the plugin out of the registry.
	nothingToDo, taskFails, messageMissed, noDeno bool
	// undoRises has the message that the plan is done come in with a rise, as the snack bar of the app does: the first read of it
	// puts Undo a way below its place, and the reads after it in its place.
	undoRises bool
	// noCtrlK is a system that does not give the app Ctrl+K as the shortcut, noInstallEntry a palette that offers nothing for the words
	// of the install, noPlanEntry one that offers nothing in Chinese, and englishToo one that offers the entry in English as well.
	noCtrlK, noInstallEntry, noPlanEntry, englishToo bool
}

// flowScene is the app of the phone with the flows of the plan and of the palette: its tabs, the registry, the dialog of the plan, the
// list of tasks, the palette and the settings of the language of the screens.
type flowScene struct {
	m *screenMachine
	// looks counts the looks at the list of tasks that shows the task queued, which the task ends after.
	looks int
	// chords and typed are the key combinations and the texts that the device was given, and appLanguage how many times the choice of the
	// language of the application, which the computer keeps, was tapped.
	chords, typed []string
	appLanguage   int
}

func newFlowScene(opts flowOptions) *flowScene {
	sc := &flowScene{}
	back := flowNode("Back", true, 60, 200, 200, 320)
	row := func(label string, top int) string { return flowNode(label, true, 40, top, 1040, top+150) }
	groups := func(application, interfaceTitle string, system string) []string {
		return []string{
			flowNode(application, false, 40, 300, 700, 360), flowNode(system, true, 40, 380, 360, 480), flowNode("English", true, 370, 380, 690, 480), flowNode("简体中文", true, 700, 380, 1020, 480),
			flowNode(interfaceTitle, false, 40, 700, 700, 760), flowNode(system, true, 40, 780, 360, 880), flowNode("English", true, 370, 780, 690, 880), flowNode("简体中文", true, 700, 780, 1020, 880),
		}
	}
	registry := func(picked bool) string {
		bar, pick := "Plan", "Add to plan deno"
		if picked {
			bar, pick = "Plan (1)", "Remove from plan deno"
		}
		extra := []string{back, flowNode(bar, true, 500, 320, 700, 420)}
		if !opts.noDeno {
			extra = append(extra, flowNode("deno", false, 40, 980, 800, 1100), flowNode(pick, true, 900, 1000, 1000, 1100))
		}
		return cover("Plugins", extra...)
	}
	preview := cover("Preview a plan", flowNode("Add deno from https://github.com/version-fox/vfox-deno", false, 40, 300, 1040, 360), flowNode("vfox add deno", false, 60, 600, 1020, 680),
		flowNode("Cancel", true, 20, 1700, 200, 1800), flowNode("Back", true, 300, 1700, 500, 1800), flowNode("Apply", true, 600, 1700, 1000, 1800))
	if opts.nothingToDo {
		preview = cover("Preview a plan", flowNode("Nothing to do.", false, 40, 300, 1040, 360), flowNode("Back", true, 300, 1700, 500, 1800), flowNode("Apply", true, 600, 1700, 1000, 1800))
	}
	done := cover("Tasks", back, row("Add plugin deno, Done", 300), flowNode("1 command done.", false, 40, 2000, 700, 2100), flowNode("Undo", true, 900, 2000, 1040, 2100))
	// The message on its way up: the same screen with the message and Undo 300 px below where they stay.
	rising := cover("Tasks", back, row("Add plugin deno, Done", 300), flowNode("1 command done.", false, 40, 2300, 700, 2400), flowNode("Undo", true, 900, 2300, 1040, 2400))
	switch {
	case opts.taskFails:
		done = cover("Tasks", back, row("Add plugin deno, Failed", 300))
	case opts.messageMissed:
		done = cover("Tasks", back, row("Add plugin deno, Done", 300))
	}
	palette := func(title, field string, rows ...string) string {
		return cover(title, append([]string{flowNode(field, false, 40, 150, 1040, 260)}, rows...)...)
	}
	installRows := []string{flowNode("Install java 21", true, 40, 300, 1040, 420), flowNode("Install java@21 by name", true, 40, 430, 1040, 550)}
	installPalette := palette("Command palette", "install java 21", installRows...)
	if opts.noInstallEntry {
		installPalette = palette("Command palette", "install java 21", flowNode("Nothing matches “install java 21”", false, 40, 300, 1040, 420))
	}
	planRows := []string{flowNode("预演安装计划", true, 40, 300, 1040, 420)}
	if opts.englishToo {
		planRows = append(planRows, flowNode("Preview a plan", true, 40, 430, 1040, 550))
	}
	planPalette := palette("命令面板", "plan", planRows...)
	if opts.noPlanEntry {
		planPalette = palette("命令面板", "plan", flowNode("没有匹配“plan”的内容", false, 40, 300, 1040, 420))
	}
	sc.m = &screenMachine{
		now:           "overview",
		keyboard:      true,
		opensKeyboard: map[string]bool{"plan-dialog": true},
		screens: map[string]string{
			"overview":        pageIn(englishTabs, "Overview", flowNode("Search", true, 900, 20, 1040, 110)),
			"projects":        pageIn(englishTabs, "Projects"),
			"toolchain":       pageIn(englishTabs, "Toolchain", flowNode("Add plugin", true, 600, 200, 1000, 300)),
			"settings":        pageIn(englishTabs, "Settings", groups("Application language", "Interface language", "System")...),
			"overview-zh":     pageIn(chineseTabs, "总览", flowNode("搜索", true, 900, 20, 1040, 110)),
			"settings-zh":     pageIn(chineseTabs, "设置", groups("应用语言", "界面语言", "跟随系统")...),
			"registry":        registry(false),
			"registry-picked": registry(true),
			"plan-dialog":     cover("Preview a plan", flowNode("Cancel", true, 100, 1700, 400, 1800), flowNode("Preview", true, 600, 1700, 1000, 1800)),
			"plan-preview":    preview,
			"tasks-queued": cover("Tasks", back, row("Add plugin deno, Queued", 300), flowNode("Queued 1 command.", false, 40, 2000, 700, 2100),
				flowNode("Cancel", true, 800, 2000, 1040, 2100)),
			"tasks-done":    done,
			"tasks-rising":  rising,
			"tasks-undone":  cover("Tasks", back, row("Remove deno, Done", 300), row("Add plugin deno, Done", 460)),
			"tasks-list":    cover("Tasks", back, row("Add plugin deno, Done", 300)),
			"palette":       palette("Command palette", "", flowNode("Go to Overview", true, 40, 300, 1040, 420)),
			"palette-zh":    palette("命令面板", "", flowNode("前往总览", true, 40, 300, 1040, 420)),
			"palette-found": installPalette,
			"palette-zh-ok": planPalette,
		},
		next: map[string]map[string]string{
			"overview":        tabTapsOf(tabScreens, map[string]string{searchTap: "palette"}),
			"projects":        tabTapsOf(tabScreens, nil),
			"toolchain":       tabTapsOf(tabScreens, map[string]string{addPluginTap: "registry"}),
			"settings":        tabTapsOf(tabScreens, map[string]string{zhChineseTap: "settings-zh", appChineseTap: "settings"}),
			"overview-zh":     tabTapsOf(chineseScreenNames, map[string]string{searchTap: "palette-zh"}),
			"settings-zh":     tabTapsOf(chineseScreenNames, map[string]string{zhEnglishTap: "settings", appChineseTap: "settings-zh"}),
			"registry":        {pickTap: "registry-picked"},
			"registry-picked": {planBarTap: "plan-dialog"},
			"plan-dialog":     {previewTap: "plan-preview"},
			"plan-preview":    {previewTap: "tasks-queued"},
			"tasks-done":      {undoTap: "tasks-undone"},
		},
		back: map[string]string{
			"registry": "toolchain", "registry-picked": "toolchain", "tasks-queued": "registry-picked", "tasks-done": "registry-picked", "tasks-rising": "registry-picked",
			"tasks-undone": "tasks-list", "tasks-list": "registry-picked",
			"palette": "overview", "palette-found": "overview", "palette-zh": "overview-zh", "palette-zh-ok": "overview-zh",
		},
	}
	sc.m.screens["confirm"] = confirmScreen
	sc.m.next["confirm"] = map[string]string{"540 1880": "overview"}
	sc.m.tapped = func(tap string) {
		if tap == appChineseTap && (sc.m.now == "settings" || sc.m.now == "settings-zh") {
			sc.appLanguage++
		}
	}
	// The list of tasks shows the task as it runs, and its end a few looks later, with the message on its way up for one look where it
	// rises.
	sc.m.afterDump = func() {
		switch sc.m.now {
		case "tasks-rising":
			sc.m.now = "tasks-done"
		case "tasks-queued":
			if sc.looks++; sc.looks >= 3 {
				sc.m.now = "tasks-done"
				if opts.undoRises {
					sc.m.now = "tasks-rising"
				}
			}
		}
	}
	sc.m.combined = func(keys string) {
		sc.chords = append(sc.chords, keys)
		if opts.noCtrlK || keys != paletteKeys {
			return
		}
		switch sc.m.now {
		case "overview":
			sc.m.now = "palette"
		case "overview-zh":
			sc.m.now = "palette-zh"
		}
	}
	sc.m.typed = func(text string) {
		sc.typed = append(sc.typed, text)
		switch {
		case sc.m.now == "palette" && text == "install%sjava%s21":
			sc.m.now = "palette-found"
		case sc.m.now == "palette-zh" && text == "plan":
			sc.m.now = "palette-zh-ok"
		}
	}
	return sc
}

// flowRun runs a check of the flows on the scene, with the output and the directory of the evidence.
func (sc *flowScene) flowRun(t *testing.T, check func(*session, config) error, tune func(*fakeDevice)) (*fakeDevice, string, string, error) {
	t.Helper()
	d := &fakeDevice{machine: sc.m, fails: map[string]bool{}}
	if tune != nil {
		tune(d)
	}
	var output strings.Builder
	s := d.session()
	s.log = &output
	shots := filepath.Join(t.TempDir(), "shots")
	err := check(s, config{shots: shots})
	return d, output.String(), shots, err
}

func (sc *flowScene) plan(t *testing.T) (*fakeDevice, string, string, error) {
	t.Helper()
	return sc.flowRun(t, func(s *session, c config) error { return s.planRunsAndUndoes(c) }, nil)
}

func (sc *flowScene) palette(t *testing.T, tune func(*fakeDevice)) (*fakeDevice, string, string, error) {
	t.Helper()
	return sc.flowRun(t, func(s *session, c config) error { return s.paletteFindsWhatIsTyped(c) }, tune)
}

func exists(t *testing.T, dir string, names ...string) {
	t.Helper()
	for _, name := range names {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("the run left no %s: %v", name, err)
		}
	}
}

func TestThePlanIsPickedPreviewedAppliedAndUndone(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	d, output, shots, err := sc.plan(t)
	if err != nil {
		t.Fatalf("planRunsAndUndoes = %v\n%s", err, output)
	}
	// The toolchain is opened, the plugin is picked in the registry, the bar opens the dialog, the dialog previews and applies, and
	// Undo takes it back.
	if want := []string{"675 2300", addPluginTap, pickTap, planBarTap, previewTap, previewTap, undoTap}; !slices.Equal(d.taps, want) {
		t.Errorf("taps = %v, want %v", d.taps, want)
	}
	// The soft keyboard that comes up with the field of the dialog is closed before Preview is tapped, with a key that the fake device
	// does not count as one that goes back, and the three pages that were opened are left with the key back, one key for each, and
	// on a page above the tabs.
	if want := []string{"tasks-undone", "tasks-list", "registry-picked"}; !slices.Equal(sc.m.backs, want) {
		t.Errorf("the key back was pressed with %v shown, want %v", sc.m.backs, want)
	}
	if sc.m.now != "toolchain" {
		t.Errorf("the run ends on %q, want the toolchain, a page of a tab", sc.m.now)
	}
	for _, want := range []string{
		"plan: START", "plan: picked deno in the registry", "plan: the preview says that the plan adds deno, and lists the command that does",
		"plan: applied: the list of tasks has the task that adds deno", `plan: the tasks of the plan ended ("1 command done.") and Undo was tapped`, "plan: PASS: deno was picked",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("the output has no %q:\n%s", want, output)
		}
	}
	exists(t, shots, "plan-preview.xml", "plan-preview.png", "plan-done.xml", "plan-undone.xml", "plan-undone.png")
}

// The message that the plan is done comes in with a rise, and Undo with it (the snack bar of the app rises from below the window on a
// spring): a tap on the place that the first read gave goes to where the button was. The button is tapped where two reads in a row, with
// the pause between them, put it in the same place.
func TestUndoIsTappedWhereItStaysAndNotWhereItRises(t *testing.T) {
	sc := newFlowScene(flowOptions{undoRises: true})
	d, output, shots, err := sc.plan(t)
	if err != nil {
		t.Fatalf("planRunsAndUndoes = %v\n%s", err, output)
	}
	if !slices.Contains(d.taps, undoTap) {
		t.Errorf("taps = %v, want Undo tapped where it stays (%s)", d.taps, undoTap)
	}
	if slices.Contains(d.taps, "970 2350") {
		t.Errorf("taps = %v: Undo was tapped where it was on its way up (970 2350)", d.taps)
	}
	if sc.m.now != "toolchain" {
		t.Errorf("the run ends on %q, want the toolchain, a page of a tab", sc.m.now)
	}
	// The dump that is kept as the evidence is the one that the tap was made from, with the button where it stays.
	kept, err := os.ReadFile(filepath.Join(shots, "plan-done.xml"))
	if err != nil {
		t.Fatalf("the run left no plan-done.xml: %v", err)
	}
	if !strings.Contains(string(kept), `bounds="[900,2000][1040,2100]"`) {
		t.Errorf("plan-done.xml is not the dump of the button where it stays:\n%s", kept)
	}
}

func TestThePlanCheckFailsWithTheScreenThatIsNotAsItShouldBe(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts flowOptions
		want []string
		kept []string
	}{
		{"a registry without the plugin", flowOptions{noDeno: true}, []string{"plan: ", "no button that adds deno to the plan"}, []string{"plan-pick-not-found.xml"}},
		{"a preview that has nothing to do", flowOptions{nothingToDo: true}, []string{"plan: ", "Nothing to do."}, []string{"plan-adds-not-found.xml"}},
		{"a task that fails", flowOptions{taskFails: true}, []string{"plan: ", "the task that adds deno failed", "Add plugin deno, Failed"}, []string{"plan-task-failed.xml", "plan-task-failed.png"}},
		{"a message that is missed", flowOptions{messageMissed: true}, []string{"plan: ", "no message that the plan is done with its Undo", "the message that stays for eight seconds was missed"},
			[]string{"plan-no-undo.xml", "plan-no-undo.png"}},
	} {
		sc := newFlowScene(tc.opts)
		_, output, shots, err := sc.plan(t)
		if err == nil {
			t.Errorf("%s: planRunsAndUndoes succeeded\n%s", tc.name, output)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the error %q does not say %q", tc.name, err, want)
			}
		}
		exists(t, shots, tc.kept...)
		if strings.Contains(output, "plan: PASS") {
			t.Errorf("%s: the output says that the plan passed:\n%s", tc.name, output)
		}
	}
}

// TestThePaletteIsSearchedFromATabWhereAFailedCheckLeftAPageOpen: the palette is looked for from a tab, and the plan that failed on the
// list of tasks leaves it open, as the run on an emulator that did not find the task of the undoing showed ("no overview tab within
// 1m30s"). The check goes back to a tab first, and passes.
func TestThePaletteIsSearchedFromATabWhereAFailedCheckLeftAPageOpen(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	sc.m.now = "tasks-list"
	_, output, _, err := sc.palette(t, nil)
	if err != nil {
		t.Fatalf("paletteFindsWhatIsTyped = %v\n%s", err, output)
	}
	// The two pages that the plan left open are left with the key back, before the palette is opened (which is closed with it too).
	if want := []string{"tasks-list", "registry-picked"}; len(sc.m.backs) < len(want) || !slices.Equal(sc.m.backs[:len(want)], want) {
		t.Errorf("the key back was pressed with %v shown, want %v first", sc.m.backs, want)
	}
	if !strings.Contains(output, "palette: PASS") {
		t.Errorf("the output does not say that the palette passed:\n%s", output)
	}
}

// TestTheTitlesOfTheTasksAreThoseOfTheMessagesOfThePhone holds the labels that the plan check looks for to the messages of the phone,
// in English and in Chinese: the first run of it on an emulator looked for "Remove plugin deno", the screen had "Remove deno, Done",
// and the check said that the task was not there. The row of a task is named by its title and its status.
func TestTheTitlesOfTheTasksAreThoseOfTheMessagesOfThePhone(t *testing.T) {
	messages := func(file string) map[string]string {
		var catalogue map[string]any
		if err := json.Unmarshal([]byte(readPhoneRepository(t, "shared", "i18n", file)), &catalogue); err != nil {
			t.Fatalf("%s: %v", file, err)
		}
		found := map[string]string{}
		for _, key := range []string{"taskAddPlugin", "phoneTaskRemovePlugin"} {
			message, ok := catalogue[key].(string)
			if !ok {
				t.Fatalf("%s has no message %s", file, key)
			}
			found[key] = strings.ReplaceAll(message, "{subject}", planPlugin)
		}
		return found
	}
	for _, tc := range []struct {
		file, done string
	}{{"app_en.arb", "Done"}, {"app_zh.arb", "已完成"}} {
		found := messages(tc.file)
		for _, check := range []struct {
			key         string
			title, done *regexp.Regexp
		}{
			{"taskAddPlugin", addTaskLabel, addTaskDone},
			{"phoneTaskRemovePlugin", removeTaskLabel, removeTaskDone},
		} {
			title := found[check.key]
			row := title + ", " + tc.done
			if !check.title.MatchString(title) || !check.done.MatchString(row) {
				t.Errorf("%s: the row %q (message %s, %q) is not what the plan check looks for", tc.file, row, check.key, title)
			}
		}
		// The other task is not taken for the one that undoes: the rows of the plan that is added and of its removal differ.
		if removeTaskDone.MatchString(found["taskAddPlugin"]+", "+tc.done) || addTaskDone.MatchString(found["phoneTaskRemovePlugin"]+", "+tc.done) {
			t.Errorf("%s: the row of the task that adds is taken for the one that removes, or the other way round", tc.file)
		}
	}
}

func TestThePaletteIsOpenedWithCtrlKAndSearchedInEnglishAndInChinese(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	d, output, shots, err := sc.palette(t, nil)
	if err != nil {
		t.Fatalf("paletteFindsWhatIsTyped = %v\n%s", err, output)
	}
	if want := []string{paletteKeys, paletteKeys}; !slices.Equal(sc.chords, want) {
		t.Errorf("the keys pressed were %q, want Ctrl+K twice", sc.chords)
	}
	if want := []string{"install%sjava%s21", "plan"}; !slices.Equal(sc.typed, want) {
		t.Errorf("the texts typed were %q, want %q", sc.typed, want)
	}
	// Neither the search button nor the choice of the application language, which the computer keeps, was tapped.
	for _, tap := range d.taps {
		if tap == searchTap {
			t.Errorf("the button of the header was tapped, where Ctrl+K opens the palette")
		}
	}
	if sc.appLanguage != 0 {
		t.Errorf("the language of the application, which the computer keeps, was changed %d times", sc.appLanguage)
	}
	if want := []string{zhChineseTap, zhEnglishTap}; !slices.Equal(tapsOf(d.taps, zhChineseTap, zhEnglishTap), want) {
		t.Errorf("the language of the screens was chosen with %v, want %v", tapsOf(d.taps, zhChineseTap, zhEnglishTap), want)
	}
	if sc.m.now != "settings" {
		t.Errorf("the run ends on %q, want the settings in English: the language of the screens is put back", sc.m.now)
	}
	for _, want := range []string{
		"palette: START", "palette: Ctrl+K opened the palette", `palette: "install java 21" was typed`, `"Install java@21 by name"`, "palette: the screens of the app are in Chinese now",
		`"预演安装计划"`, "palette: the screens of the app are in English again", "palette: PASS: opened with Ctrl+K",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("the output has no %q:\n%s", want, output)
		}
	}
	if strings.Contains(output, "warning") {
		t.Errorf("the output has a warning:\n%s", output)
	}
	exists(t, shots, "palette-install.xml", "palette-install.png", "palette-plan.xml", "palette-plan.png")
}

// tapsOf are the taps in the list that are one of the wanted, in order.
func tapsOf(taps []string, wanted ...string) []string {
	var found []string
	for _, tap := range taps {
		if slices.Contains(wanted, tap) {
			found = append(found, tap)
		}
	}
	return found
}

func TestThePaletteIsOpenedWithTheButtonWhereCtrlKDoesNothingAndTheRunSaysSo(t *testing.T) {
	sc := newFlowScene(flowOptions{noCtrlK: true})
	d, output, _, err := sc.palette(t, nil)
	if err != nil {
		t.Fatalf("paletteFindsWhatIsTyped = %v\n%s", err, output)
	}
	if got := tapsOf(d.taps, searchTap); len(got) != 2 {
		t.Errorf("the button of the header was tapped %d times, want twice: the palette was opened with it each time", len(got))
	}
	for _, want := range []string{
		"palette: warning: Ctrl+K did not open the palette within 10s", "which does not prove the shortcut",
		"palette: PASS: opened with the button of the header",
	} {
		if !strings.Contains(output, want) {
			t.Errorf("the output has no %q:\n%s", want, output)
		}
	}
}

func TestThePaletteSaysThatCtrlKWasNotPressedWhereTheDeviceCannotPressIt(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	_, output, _, err := sc.palette(t, func(d *fakeDevice) { d.fails["shell input keycombination "+paletteKeys] = true })
	if err != nil {
		t.Fatalf("paletteFindsWhatIsTyped = %v\n%s", err, output)
	}
	if !strings.Contains(output, "palette: warning: Ctrl+K was not pressed") || !strings.Contains(output, "palette: PASS: opened with the button of the header") {
		t.Errorf("the output does not say that the keys were not pressed:\n%s", output)
	}
}

func TestThePaletteCheckFailsWhereTheEntryIsNotOffered(t *testing.T) {
	for _, tc := range []struct {
		name string
		opts flowOptions
		want []string
		kept []string
		// endsOn is the screen that the run ends on: the palette that offered nothing, for the search in English, which has changed no
		// language; the settings in English, for the search in Chinese, whose language is put back.
		endsOn string
	}{
		{"no entry that installs by name", flowOptions{noInstallEntry: true}, []string{"palette: ", "the palette offers no entry that matches", "Install java@21 by name", "the field shows what was typed: true"},
			[]string{"palette-install-not-found.xml", "palette-install-not-found.png"}, "palette-found"},
		{"no entry of the plan in Chinese", flowOptions{noPlanEntry: true}, []string{"palette: ", "the palette offers no entry that matches", "预演安装计划"},
			[]string{"palette-plan-not-found.xml"}, "settings"},
		{"the entry in English as well", flowOptions{englishToo: true}, []string{"palette: ", "which the screens in this language do not have", "Preview a plan"},
			[]string{"palette-plan-wrong-language.xml"}, "settings"},
	} {
		sc := newFlowScene(tc.opts)
		_, output, shots, err := sc.palette(t, nil)
		if err == nil {
			t.Errorf("%s: paletteFindsWhatIsTyped succeeded\n%s", tc.name, output)
			continue
		}
		for _, want := range tc.want {
			if !strings.Contains(err.Error(), want) {
				t.Errorf("%s: the error %q does not say %q", tc.name, err, want)
			}
		}
		exists(t, shots, tc.kept...)
		if sc.m.now != tc.endsOn {
			t.Errorf("%s: the run ends on %q, want %q", tc.name, sc.m.now, tc.endsOn)
		}
		if strings.Contains(output, "palette: PASS") {
			t.Errorf("%s: the output says that the palette passed:\n%s", tc.name, output)
		}
	}
}

func TestTheScreensAreBackInEnglishWhereTheChineseSearchFails(t *testing.T) {
	sc := newFlowScene(flowOptions{noPlanEntry: true})
	_, output, _, err := sc.palette(t, nil)
	if err == nil {
		t.Fatalf("paletteFindsWhatIsTyped succeeded\n%s", output)
	}
	if sc.m.now != "settings" {
		t.Errorf("the run ends on %q, want the settings in English: the language of the screens is put back whatever came before", sc.m.now)
	}
	if !strings.Contains(output, "palette: the screens of the app are in English again") || strings.Contains(output, "left in Chinese") {
		t.Errorf("the output does not say that the language was put back:\n%s", output)
	}
	if sc.appLanguage != 0 {
		t.Errorf("the language of the application, which the computer keeps, was changed %d times", sc.appLanguage)
	}
}

// TestMeasureRunsThePlanAndThePaletteAfterTheMeasurements is --check-plan and --check-palette through the whole run: the
// memory of the paired session is read before the flows, which change the computer and the language, begin, and the plan comes
// before the palette.
func TestMeasureRunsThePlanAndThePaletteAfterTheMeasurements(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	sc.m.now = "pairing"
	sc.m.screens["pairing"] = coverScreen("Pair with the computer", "")
	d, output, shots, err := pairedRun(t, sc.m, func(c *config) { c.checkPlan, c.checkPalette = true, true })
	if err != nil {
		t.Fatalf("measure = %v\n%s", err, output)
	}
	plan, palette := strings.Index(output, "plan: PASS"), strings.Index(output, "palette: PASS")
	paired := strings.Index(output, "memory (apk-paired)")
	if paired < 0 || plan < paired || palette < plan {
		t.Errorf("the memory of the paired session was read at %d, the plan passed at %d and the palette at %d, want them in this order:\n%s", paired, plan, palette, output)
	}
	if got := deepLinkCommands(d); got != 1 {
		t.Errorf("the link was opened %d times, want once: the flows do not pair again", got)
	}
	exists(t, shots, "plan-preview.xml", "palette-install.xml", "logcat.txt")
}

func TestMeasureWithoutTheFlowsStaysAsItWas(t *testing.T) {
	sc := newFlowScene(flowOptions{})
	sc.m.now = "pairing"
	sc.m.screens["pairing"] = coverScreen("Pair with the computer", "")
	d, output, _, err := pairedRun(t, sc.m, func(*config) {})
	if err != nil {
		t.Fatalf("measure = %v\n%s", err, output)
	}
	if strings.Contains(output, "plan:") || strings.Contains(output, "palette:") || strings.Contains(output, "live scan:") {
		t.Errorf("the output has the flows that were not asked for:\n%s", output)
	}
	for _, command := range d.commands {
		if strings.Contains(command, "input text") || strings.Contains(command, "keycombination") || strings.Contains(command, cameraPermission) {
			t.Errorf("the run sent %q to the device without a check of the flows", command)
		}
	}
}
