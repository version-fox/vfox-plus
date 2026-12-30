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

// With --check-live-scan FILE the paired session pairs the phone as a person does who has the code on the screen of the
// computer: nothing of the link goes in through a deep link or the clipboard, the camera reads it.
//
// The emulator is started with -camera-back imagefile:FILE, which makes the picture in FILE what its back camera sees (the file
// holds a placeholder at the start, which the step of the workflow makes). The tool asks the computer for a pairing link and
// the code that it shows for it (phonelink.Computer.PairingCode), draws the code on a picture of a camera (qrpicture.go), writes it
// over FILE, and taps Photo on the pairing page: the app opens the camera, which the emulator opens on the new file, and the
// live reading of the app (CameraX with ZXing, which tells a code once it is in view) reads the link, which turns the camera
// off, fills in the field, and opens the dialog "Trust this computer?" (pairScanned in mygo/phone/screens/pairing_camera.go).
// The tool then asserts what the dialog says, as a person compares it: the address is the one of the link that the picture
// was made of, and the fingerprint has the form of one. It taps the button that trusts the computer, and the fingerprint
// that the app logs for the pairing must be the one that the dialog showed.
//
// The preview does not show the picture whole, so where the code goes is measured first (calibration.go): the camera is opened on a
// picture that is the colour of the place of each of its pixels, the preview is photographed, and the part of the picture that it
// shows, the window, is what the colours say. The code is drawn in the middle of it. A picture that does not need the window (the code
// drawn over the whole picture again and again) is the one of the second try, and of any try whose window was not measured.
//
// The camera is given the picture before it is opened, and a try that reads nothing in scanTimeout turns the camera off and on
// again with a new code (the emulator reads the file anew each time the camera opens), up to scanTries times, each with another picture
// (scanPictures). Each try, what it measured and what it showed the camera is in the output, so that a run that needed one is not
// taken for a run that did not, and in the evidence of a scan that fails (live-scan-camera.txt, live-scan-N-picture.png, the
// screenshots of the calibration and of the viewfinder of each try).

import (
	"bytes"
	"errors"
	"fmt"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/version-fox/vfox-plus/shared/tooling/internal/phonelink"
)

const (
	// scanTimeout is the wait of one try, from the tap on Photo, for the camera to read the code and the app to open the dialog
	// of the trust. The emulator draws with SwiftShader and opens its camera in a few seconds, and ZXing reads a frame in a
	// fraction of one: what takes longer is a camera that shows another picture.
	scanTimeout = 45 * time.Second
	// scanTries is how many times the camera is given a new code when it reads none.
	scanTries = 3
	// cameraPermission is what the camera of the app needs: the tool grants it, as it grants the one of the notices, so that
	// the dialog of the system does not stand over the page, and answers that dialog where the grant did not take.
	cameraPermission = "android.permission.CAMERA"
)

var (
	// photoLabel is the button of the pairing page that opens the camera.
	photoLabel = regexp.MustCompile(`^(Photo|拍照)$`)
	// aimLabel is the line over the preview of the camera that says what to do, notLinkLabel the one that says that the code it
	// read is no pairing link, and noCameraLabel the one that says that the phone has no camera that the app can use.
	aimLabel      = regexp.MustCompile(`^(Point the camera at the code\.|请把相机对准二维码。)$`)
	notLinkLabel  = regexp.MustCompile(`^(That code is not a pairing link\.|这个二维码不是配对链接。)$`)
	noCameraLabel = regexp.MustCompile(`^(The camera is not available\.|相机不可用。)$`)
	// cameraOffLabel is the title of the dialog of the app that says that the camera is off in the settings of the system.
	cameraOffLabel = regexp.MustCompile(`^(Camera access is off|相机权限未开启)$`)
	// allowLabel is the button of the dialog of the system that asks to let the app take pictures that lets it.
	allowLabel = regexp.MustCompile(`^(While using the app|Only this time)$`)
	// trustTitleLabel is the title of the dialog of the trust, and addressLabel and fingerprintLabel the names of what it has
	// the person compare.
	trustTitleLabel  = regexp.MustCompile(`^(Trust this computer\?|信任这台电脑吗？)$`)
	addressLabel     = regexp.MustCompile(`^(Address|地址)$`)
	fingerprintLabel = regexp.MustCompile(`^(Fingerprint|指纹)$`)
	// fingerprintValue is a fingerprint as the dialog and the log of the app write it: bytes of two hexadecimal digits, with colons.
	fingerprintValue = regexp.MustCompile(`^[0-9A-Fa-f]{2}(?::[0-9A-Fa-f]{2}){7,}$`)
	// cameraLine is what the log of the device says of the camera, the reading of the codes and the app.
	cameraLine = regexp.MustCompile(`(?i)camera|cam2|\bqemu\b|ImageAnalysis|zxing|vfoxplus|permission`)
)

// scanState is what the pairing page of the app shows while the camera reads the code.
type scanState int

// The states of the pairing page, in the order of a scan.
const (
	// scanOther is a screen that is none of the others: the app is not on the pairing page, or has not drawn it.
	scanOther scanState = iota
	// scanIdle is the pairing page with the camera off.
	scanIdle
	// scanAiming is the preview of the camera, which says to point it at the code.
	scanAiming
	// scanNotLink is the preview, saying that the code that it read is no pairing link.
	scanNotLink
	// scanNoCamera is the page saying that the phone has no camera that the app can use.
	scanNoCamera
	// scanDenied is the dialog that says that the camera is off in the settings of the system.
	scanDenied
	// scanAsking is the dialog of the system that asks to let the app take pictures.
	scanAsking
	// scanProbing is the dialog of the trust while the app looks for the computer, scanTrust the dialog with the button that
	// trusts it, and scanUnreachable the dialog that says that the computer did not answer.
	scanProbing
	scanTrust
	scanUnreachable
)

func (s scanState) String() string {
	return [...]string{"another screen", "the pairing page", "the camera aiming", "the camera that read no pairing link", "no camera",
		"the camera denied", "the dialog of the system that asks for the camera", "the dialog of the trust, probing the computer",
		"the dialog of the trust", "the dialog of the trust, saying that the computer did not answer"}[s]
}

// scanScreen says which state of a scan the screen is in.
func scanScreen(shot screen) scanState {
	has := func(pattern *regexp.Regexp) bool { return hasLabel(shot.elements, pattern) }
	_, trusts := lowestClickable(shot.elements, confirmLabel)
	_, allows := lowestClickable(shot.elements, allowLabel)
	switch {
	case allows:
		return scanAsking
	case has(cameraOffLabel):
		return scanDenied
	case has(unreachableLabel):
		return scanUnreachable
	case trusts:
		return scanTrust
	case has(trustTitleLabel):
		return scanProbing
	case has(notLinkLabel):
		return scanNotLink
	case has(noCameraLabel):
		return scanNoCamera
	case has(aimLabel):
		return scanAiming
	}
	if _, photo := lowestClickable(shot.elements, photoLabel); photo {
		return scanIdle
	}
	return scanOther
}

// trustDialogShows checks what the dialog of the trust has the person compare, on the screen that has its button: its title, the
// address that it is about to connect to, which has to be address (the host and the port of the link that the picture of the
// camera was made of), and a fingerprint, which it returns in capitals. It says what is missing otherwise.
func trustDialogShows(shot screen, address string) (fingerprint string, err error) {
	if !hasLabel(shot.elements, trustTitleLabel) {
		return "", errors.New(`the dialog has no title "Trust this computer?"`)
	}
	if !hasLabel(shot.elements, addressLabel) {
		return "", errors.New(`the dialog has no "Address"`)
	}
	if !hasLabel(shot.elements, regexp.MustCompile(`^`+regexp.QuoteMeta(address)+`$`)) {
		return "", fmt.Errorf("the address that the dialog shows is not %s, the one of the link in the picture of the camera", address)
	}
	if !hasLabel(shot.elements, fingerprintLabel) {
		return "", errors.New(`the dialog has no "Fingerprint"`)
	}
	for _, e := range shot.elements {
		if label := strings.TrimSpace(e.label); fingerprintValue.MatchString(label) {
			return strings.ToUpper(label), nil
		}
	}
	return "", errors.New("the dialog shows no fingerprint (bytes of two hexadecimal digits with colons)")
}

// scanRetry is why a try of the scan did not pair, where another try may: the camera read nothing in time, or the app did
// not find the computer.
type scanRetry struct{ error }

func (e scanRetry) Unwrap() error { return e.error }

// nextCode is next for the camera: a new link, with the svg of the code that the computer shows for it. The file of the link
// holds the link, as it does for every other opening.
func (p *pairingLinks) nextCode() (link, svg string, err error) {
	if p.code == nil {
		return "", "", errors.New("no computer makes pairing codes: the camera needs --loopback-link-file")
	}
	if link, svg, err = p.code(); err != nil {
		return "", "", fmt.Errorf("a new pairing code: %w", err)
	}
	if p.file != "" {
		if err := phonelink.WriteLink(p.file, link); err != nil {
			return "", "", err
		}
	}
	p.last = link
	return link, svg, nil
}

// scanNote is a line of the log of the scan, which the evidence of a scan that fails has too (live-scan-camera.txt): what each try
// measured and showed the camera is what says why a code was not read.
func (s *session) scanNote(report *strings.Builder, format string, args ...any) {
	line := fmt.Sprintf(format, args...)
	fmt.Fprintln(s.log, line)
	report.WriteString(line + "\n")
}

// scanPicture is what a try of the scan shows the camera. With share, it is one code in the middle of the window that the preview shows
// (the calibration measures it), which takes at most that share of the shorter side of it, with its quiet zone. With module, or where the
// window could not be measured, it is the code again and again over the whole picture, module pixels to a module: some of the codes are
// whole in any window of two of them wide and high.
type scanPicture struct {
	share  float64
	module int
}

// scanTileModule is the pixels of a module of the tiles of the picture of a try that has no window to put one code in.
const scanTileModule = 5

// scanPictures are the pictures of the tries, which differ so that three tries are three different looks at a camera that reads none:
// a code that leaves room to be off its place, tiles that do not depend on what the calibration measured (the live reading may see
// another part of the picture than the preview does), and a code as big as the window lets it be (which a reading that has few pixels to a
// module needs).
var scanPictures = [scanTries]scanPicture{{share: 0.60}, {module: scanTileModule}, {share: 0.80}}

// prepareCamera fails where the file that the emulator reads as its camera is not there, and grants the camera to the app.
func (s *session) prepareCamera(c config, pkg string) error {
	if _, err := os.Stat(c.checkLiveScan); err != nil {
		return fmt.Errorf("the file of the camera is not there (%w): the emulator reads its back camera from it, which it was to be started with: -camera-back imagefile:%s", err, c.checkLiveScan)
	}
	// An app that does not ask for the camera refuses the grant: the dialog of the system is then answered.
	if _, err := s.adb("shell", "pm", "grant", pkg, cameraPermission); err != nil {
		fmt.Fprintf(s.log, "live scan: warning: the camera was not granted to the app beforehand (%v): the dialog of the system is answered instead\n", err)
	}
	return nil
}

// pairByScan pairs the phone with the code that the camera of the emulator sees, as the package documentation of this file
// says, and returns the match of the line that the app logs for the pairing, as pairPhone does. It is --check-live-scan.
func (s *session) pairByScan(c config, pkg string, links *pairingLinks) (match []string, err error) {
	// What the tries measured and showed the camera, which the evidence of a scan that fails has.
	var report strings.Builder
	defer func() {
		if err != nil {
			s.keepCameraEvidence(c.shots, report.String())
			err = fmt.Errorf("live scan: %w", err)
		}
	}()
	if err := s.prepareCamera(c, pkg); err != nil {
		return nil, err
	}
	fmt.Fprintf(s.log, "live scan: START: the back camera of the emulator (%s) shows the code that the computer makes for the phone; the app has to read it, fill in the link and ask to trust the computer\n", c.checkLiveScan)
	for try := 1; ; try++ {
		match, err = s.scanOnce(c, links, try, &report)
		var retry scanRetry
		if err == nil {
			s.keepScanNotes(c.shots, report.String())
			return match, nil
		}
		if !errors.As(err, &retry) {
			return match, err
		}
		if try == scanTries {
			return nil, fmt.Errorf("the camera paired nothing in %d tries, the last: %w", scanTries, retry.error)
		}
		s.scanNote(&report, "live scan: try %d of %d failed: %v: trying again with a new code", try, scanTries, retry.error)
		s.sleep(retryPause)
	}
}

// scanOnce is one try of the scan: the window that the preview shows, measured where the try puts the code in it, a new code on the
// camera, the camera turned on, the dialog of the trust that it opens, and the pairing. An error that is a scanRetry is one that another
// try may mend.
func (s *session) scanOnce(c config, links *pairingLinks, try int, report *strings.Builder) ([]string, error) {
	name := fmt.Sprintf("live-scan-%d", try)
	plan := scanPictures[try-1]
	if err := s.cameraOff(c); err != nil {
		return nil, err
	}
	// The preview shows a part of the picture that is not the whole of it: the part is measured, with a picture that says where each of
	// its pixels is, and the code goes in the middle of it.
	var view *cameraView
	if plan.share > 0 {
		measured, err := s.calibrate(c, name, try, report)
		var unmeasured calibrationFailure
		switch {
		case err == nil:
			view = &measured
		case errors.As(err, &unmeasured):
			s.scanNote(report, "live scan: try %d of %d: warning: the window that the preview shows was not measured (%v): the picture has the code over it, as many times as fit, instead", try, scanTries, unmeasured.error)
		default:
			return nil, err
		}
	}
	link, svg, err := links.nextCode()
	if err != nil {
		return nil, err
	}
	address, ok := hostPort(link)
	if !ok {
		return nil, errors.New("the link of the computer names no host and port")
	}
	matrix, err := codeModules(svg)
	if err != nil {
		return nil, err
	}
	data, shows, err := plan.draw(matrix, view)
	if err != nil {
		return nil, scanRetry{err}
	}
	// The picture is put in place with the camera off: the emulator reads the file when the camera opens.
	if err := putCameraPicture(c.checkLiveScan, data); err != nil {
		return nil, err
	}
	if c.shots != "" {
		_ = writeFile(filepath.Join(c.shots, name+"-picture.png"), string(data))
	}
	s.scanNote(report, "live scan: try %d of %d: the camera shows %s, of the code of %s; tapping Photo", try, scanTries, shows.what, address)
	if _, err := s.tapOnPage(photoLabel, "button that opens the camera"); err != nil {
		return nil, err
	}
	attempt := scanTry{name: name, view: view, shows: shows, report: report}
	shot, err := s.awaitScan(c, attempt, scanTimeout)
	if err != nil {
		return nil, err
	}
	fingerprint, err := trustDialogShows(shot, address)
	if err != nil {
		s.keepDump(c.shots, name+"-dialog", shot)
		_ = s.screenshotTo(filepath.Join(c.shots, name+"-dialog.png"))
		return nil, fmt.Errorf("the dialog that the camera opened is not as it should be: %w", err)
	}
	fmt.Fprintf(s.log, "live scan: the camera read the code: the app filled in the link and asks, in the dialog \"Trust this computer?\", whether to trust %s, fingerprint %s\n", address, fingerprint)
	s.scanNote(report, "live scan: try %d of %d: the camera read %s", try, scanTries, attempt.read())
	s.keepDump(c.shots, "confirm", shot)
	// The picture of the dialog for the guide, which a pairing by the camera gives as well as one by the link.
	if c.pictures != "" {
		s.sleep(tabSettle)
		if err := s.picture(c, trustPicture); err != nil {
			fmt.Fprintf(s.log, "the picture of the dialog of the trust was not taken: %v\n", err)
		}
	}
	trust, ok := lowestClickable(shot.elements, confirmLabel)
	if !ok {
		return nil, errors.New("the dialog has no button that trusts the computer")
	}
	x, y := trust.center()
	if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
		return nil, err
	}
	fmt.Fprintln(s.log, "tapped the confirmation")
	match, failed, err := s.awaitPairing(pairedTimeout)
	if err != nil {
		return nil, err
	}
	if failed != nil {
		s.keepDump(c.shots, name+"-pairing-unreachable", *failed)
		return nil, scanRetry{fmt.Errorf("the computer did not answer the pairing: the screen has %s", labelsOf(failed.elements))}
	}
	if !strings.EqualFold(match[2], fingerprint) {
		return nil, fmt.Errorf("the app paired with the fingerprint %s, and the dialog that the camera opened showed %s", match[2], fingerprint)
	}
	fmt.Fprintf(s.log, "live scan: PASS: the camera read the code, the dialog showed %s with the fingerprint %s, and the app paired with that fingerprint\n", address, fingerprint)
	return match, nil
}

// hostPort is the host and the port that the link names, as the dialog of the trust writes the address.
func hostPort(link string) (string, bool) {
	host, port, ok := addressOf(link)
	if !ok {
		return "", false
	}
	return host + ":" + port, true
}

// cameraOff leaves the pairing page with the camera off and no dialog over it, whatever a try before left: a preview is stopped
// with its Cancel (the camera is then opened anew by the next tap on Photo, which the emulator answers with the file as it is
// by then), and a dialog that asks about the computer, or says that it did not answer, is closed.
func (s *session) cameraOff(c config) error {
	for attempt := 1; attempt <= dialogAttempts+1; attempt++ {
		shot, ok := s.awaitScreen(tabTimeout, func(shot screen) bool { return scanScreen(shot) != scanOther })
		if !ok {
			s.keepDump(c.shots, "live-scan-no-pairing-page", shot)
			_ = s.screenshotTo(filepath.Join(c.shots, "live-scan-no-pairing-page.png"))
			return fmt.Errorf("no pairing page within %s: the screen has %s", tabTimeout, labelsOf(shot.elements))
		}
		var press *regexp.Regexp
		switch state := scanScreen(shot); state {
		case scanIdle:
			return nil
		case scanNoCamera:
			// The note stays under the field after the camera was turned off: the page is the pairing page.
			return nil
		case scanDenied:
			s.keepDump(c.shots, "live-scan-camera-denied", shot)
			return errors.New("the camera is off in the settings of the system: the grant of the permission did not take")
		case scanAiming, scanNotLink, scanTrust:
			// The stop of the preview, and the cancel of the dialog of the trust.
			press = cancelLabel
		case scanProbing, scanUnreachable:
			// The dialog that looks for the computer, or did not find it, has a button that closes it and no other.
			press = closeLabel
		case scanAsking:
			press = allowLabel
		default:
			return fmt.Errorf("the screen is %s, which the camera is not turned off from", state)
		}
		target, ok := buttonFor(shot.elements, press)
		if !ok {
			s.keepDump(c.shots, "live-scan-cannot-stop", shot)
			return fmt.Errorf("%s is shown, which has no button to leave it with: the screen has %s", scanScreen(shot), labelsOf(shot.elements))
		}
		x, y := target.center()
		if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
			return err
		}
		s.sleep(tabSettle)
	}
	return errors.New("the pairing page does not come back to its camera off")
}

// buttonFor is the button of the screen that a label names: the lowest of them, which is the one that cancels or closes a dialog, and
// for the dialog of the system that lets the app use the camera the highest, which lets it for as long as it is used (the other
// is for this time only).
func buttonFor(elements []element, pattern *regexp.Regexp) (element, bool) {
	if pattern == allowLabel {
		return highest(elements, pattern)
	}
	return lowestClickable(elements, pattern)
}

// scanTry is what a try of the scan knows while it waits for the dialog of the trust: its name (live-scan-1, which names its files),
// the window that the preview shows where it was measured, what the picture of the try shows, and the report of the scan.
type scanTry struct {
	name   string
	view   *cameraView
	shows  scanShows
	report *strings.Builder
}

// read says what the camera read in this try, for the notes that a scan that passed keeps (live-scan-camera.txt) beside the window
// that the calibration measured: the next run compares the two to see whether the window moves from one emulator to the next.
func (t scanTry) read() string {
	if t.view == nil || t.shows.code.Empty() {
		return t.shows.what + ", which needs no window"
	}
	code, window := t.shows.code, t.view.window
	return fmt.Sprintf("the code that was put at x %d to %d, y %d to %d of the picture (%d pixels a module), in the middle of the window x %d to %d, y %d to %d that the calibration measured: %s",
		code.Min.X, code.Max.X, code.Min.Y, code.Max.Y, t.shows.module, window.Min.X, window.Max.X, window.Min.Y, window.Max.Y, t.view)
}

// scanShows is what the picture of a try shows: what to say of it, and where the code is in it.
type scanShows struct {
	what string
	// code is the rectangle of the one code in the picture, with its quiet zone, and module the pixels of a module of it: both are
	// zero for a picture of tiles.
	code   image.Rectangle
	module int
}

// draw makes the picture of the try from the modules of the code, and from the window that the preview shows where it was measured.
func (p scanPicture) draw(matrix [][]bool, view *cameraView) ([]byte, scanShows, error) {
	if p.share > 0 && view != nil {
		data, module, at, err := cameraPictureIn(matrix, view.window, p.share)
		if err != nil {
			return nil, scanShows{}, err
		}
		what := fmt.Sprintf("a picture of %d by %d pixels with the code in the middle of the window that the preview shows (x %d to %d, y %d to %d), at x %d to %d, y %d to %d, %d pixels a module",
			cameraWidth, cameraHeight, view.window.Min.X, view.window.Max.X, view.window.Min.Y, view.window.Max.Y, at.Min.X, at.Max.X, at.Min.Y, at.Max.Y, module)
		return data, scanShows{what: what, code: at, module: module}, nil
	}
	module := p.module
	if module == 0 {
		module = scanTileModule
	}
	data, tiles, err := cameraPictureTiled(matrix, module)
	if err != nil {
		return nil, scanShows{}, err
	}
	return data, scanShows{what: fmt.Sprintf("a picture of %d by %d pixels with the code %d times over it, %d pixels a module", cameraWidth, cameraHeight, len(tiles), module)}, nil
}

// calibrationFailure is why the window that the preview shows could not be measured, where a picture that does not need it may do: the
// camera did not show the picture of the gradient in time, or what it showed is not a view of it that holds.
type calibrationFailure struct{ error }

func (e calibrationFailure) Unwrap() error { return e.error }

const (
	// calibrationTimeout is how long the camera is given, from the tap on Photo, to show the picture of the gradient, and
	// calibrationBadLooks how many looks in a row at a preview that shows it, and not as a view of it that holds, are the end of the wait.
	calibrationTimeout  = 60 * time.Second
	calibrationBadLooks = 4
	// viewfinderWait is how long the photograph of the preview waits for the camera to give its first frame: the preview is black until
	// then.
	viewfinderWait = 20 * time.Second
)

// screenshot takes a screenshot of the screen of the device, and returns the PNG and the picture of it.
func (s *session) screenshot() ([]byte, image.Image, error) {
	data, err := s.adb("exec-out", "screencap", "-p")
	if err != nil {
		return nil, nil, err
	}
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		return data, nil, fmt.Errorf("the screenshot is not a PNG: %w", err)
	}
	return data, img, nil
}

// calibrate measures the window that the preview shows: the camera is given the picture of the gradient (calibration.go), opened with
// the tap on Photo, photographed until the preview shows the gradient, and turned off again. An error that is a calibrationFailure is one
// that the scan goes on after, with a picture that does not need the window.
func (s *session) calibrate(c config, name string, try int, report *strings.Builder) (cameraView, error) {
	data, err := calibrationPicture()
	if err != nil {
		return cameraView{}, err
	}
	// The camera is off, and the emulator reads the file when it opens.
	if err := putCameraPicture(c.checkLiveScan, data); err != nil {
		return cameraView{}, err
	}
	s.scanNote(report, "live scan: try %d of %d: the camera shows a picture of %d by %d pixels that is the colour of the place of each pixel, to measure what the preview shows of it; tapping Photo", try, scanTries, cameraWidth, cameraHeight)
	if _, err := s.tapOnPage(photoLabel, "button that opens the camera"); err != nil {
		return cameraView{}, err
	}
	view, err := s.measureView(c, name, try, report)
	// The preview is stopped whatever came of the measure: the next picture is opened with the tap on Photo.
	if off := s.cameraOff(c); off != nil {
		var unmeasured calibrationFailure
		if err == nil || errors.As(err, &unmeasured) {
			err = off
		}
	}
	return view, err
}

// measureView waits until the preview shows the gradient, and measures it (viewOf).
func (s *session) measureView(c config, name string, try int, report *strings.Builder) (cameraView, error) {
	deadline := s.now().Add(calibrationTimeout)
	var last screen
	var lastShot []byte
	lastError := errors.New("the screen never showed the preview of the camera")
	// bad counts the looks in a row at a preview that shows something that is not a view of the gradient that holds: the colours that
	// the camera gives are not those that it was given, which another look does not change, and there is no use in waiting.
	bad := 0
	for {
		if shot, err := s.dump(); err == nil {
			last = shot
			switch state := scanScreen(shot); state {
			case scanAsking:
				if err := s.allowCamera(shot); err != nil {
					return cameraView{}, err
				}
			case scanDenied:
				s.keepDump(c.shots, name+"-denied", shot)
				return cameraView{}, errors.New("the app is not let use the camera: it says that the camera access is off")
			case scanNoCamera:
				s.keepDump(c.shots, name+"-no-camera", shot)
				_ = s.screenshotTo(filepath.Join(c.shots, name+"-no-camera.png"))
				return cameraView{}, errors.New("the app has no camera to use (\"The camera is not available.\"): the emulator was not started with a back camera, -camera-back imagefile:FILE")
			case scanAiming:
				preview, found := previewOf(shot)
				if !found {
					lastError = fmt.Errorf("the screen has no view of the preview of the camera: it has %s", classesOf(shot))
					break
				}
				data, img, err := s.screenshot()
				if err != nil {
					lastError = err
					break
				}
				lastShot = data
				view, err := viewOf(img, preview)
				if err != nil {
					lastError = err
					if errors.Is(err, errNoGradient) {
						bad = 0
					} else if bad++; bad >= calibrationBadLooks {
						s.keepDump(c.shots, name+"-calibration", shot)
						if c.shots != "" {
							_ = writeFile(filepath.Join(c.shots, name+"-calibration.png"), string(data))
						}
						return cameraView{}, calibrationFailure{fmt.Errorf("the preview shows the gradient, and not as a view of the picture that holds (%d looks in a row): %w", bad, err)}
					}
					break
				}
				if c.shots != "" {
					_ = writeFile(filepath.Join(c.shots, name+"-calibration.png"), string(data))
				}
				s.scanNote(report, "live scan: try %d of %d: calibration: %s", try, scanTries, view)
				return view, nil
			default:
				lastError = fmt.Errorf("the screen is %s, not the preview of the camera", state)
			}
		}
		if !s.now().Before(deadline) {
			s.keepDump(c.shots, name+"-calibration", last)
			if lastShot != nil && c.shots != "" {
				_ = writeFile(filepath.Join(c.shots, name+"-calibration.png"), string(lastShot))
			}
			return cameraView{}, calibrationFailure{fmt.Errorf("no view of the gradient within %s of the tap on Photo: %w", calibrationTimeout, lastError)}
		}
		s.sleep(pollInterval)
	}
}

// allowCamera taps the button of the dialog of the system that asks to let the app take pictures that lets it.
func (s *session) allowCamera(shot screen) error {
	fmt.Fprintln(s.log, "live scan: the system asks to let the app take pictures: allowing it")
	if target, ok := buttonFor(shot.elements, allowLabel); ok {
		x, y := target.center()
		if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
			return err
		}
	}
	return nil
}

// viewfinder photographs the preview of the camera once it shows a picture (it is black until the first frame of the camera), as the
// evidence of what the camera shows, and says where the code is in it, as a person would look: where the black of it is on the screen,
// and where the calibration says that it is. It reports whether it is done, which it is not while the preview is black and the camera has
// time to give its first frame.
func (s *session) viewfinder(c config, try scanTry, shot screen, aimed time.Time) bool {
	late := !s.now().Before(aimed.Add(viewfinderWait))
	data, img, err := s.screenshot()
	if err != nil {
		return late
	}
	preview, found := previewOf(shot)
	shown := !found || pictureShown(img, preview)
	if !shown && !late {
		return false
	}
	_ = writeFile(filepath.Join(c.shots, try.name+"-viewfinder.png"), string(data))
	fmt.Fprintln(s.log, "live scan: the camera is on, and the app points it at the code")
	if !shown {
		s.scanNote(try.report, "live scan: %s: warning: the preview is still black %s after the app pointed the camera at the code: the camera gives no frame", try.name, viewfinderWait)
		return true
	}
	if found {
		s.codeOnScreen(try, shot, img, preview)
	}
	return true
}

// codeOnScreen says where the code is in the screenshot of the preview, and warns where it is cut by the edge of the preview or is not
// where the calibration says: the evidence that the picture is what the camera shows, as the first run on the emulator was not.
func (s *session) codeOnScreen(try scanTry, shot screen, img image.Image, preview image.Rectangle) {
	if try.view == nil || try.shows.code.Empty() {
		return
	}
	module, code := try.shows.module, try.shows.code
	// The dark modules, which are inside the quiet zone.
	dark := image.Rect(code.Min.X+quietModules*module, code.Min.Y+quietModules*module, code.Max.X-quietModules*module, code.Max.Y-quietModules*module)
	want := try.view.screenRect(dark)
	// The line and the buttons of the app are over the preview, and over the code where they meet it: its pixels are not seen there.
	var covered []image.Rectangle
	for _, e := range shot.elements {
		if r := e.rect(); strings.TrimSpace(e.label) != "" && r.Overlaps(preview) && r.Dx()*r.Dy() < preview.Dx()*preview.Dy() {
			covered = append(covered, r)
		}
	}
	got, count := blackBounds(img, preview, covered)
	if count == 0 {
		s.scanNote(try.report, "live scan: %s: warning: no black pixel of the code is in the preview (the calibration says x %d to %d, y %d to %d of the screen): the camera does not show it",
			try.name, want.Min.X, want.Max.X, want.Min.Y, want.Max.Y)
		return
	}
	s.scanNote(try.report, "live scan: %s: the black of the code is at x %d to %d, y %d to %d of the screen, where the calibration says x %d to %d, y %d to %d (the preview is at x %d to %d, y %d to %d)",
		try.name, got.Min.X, got.Max.X, got.Min.Y, got.Max.Y, want.Min.X, want.Max.X, want.Min.Y, want.Max.Y, preview.Min.X, preview.Max.X, preview.Min.Y, preview.Max.Y)
	const edge = 3
	if got.Min.X <= preview.Min.X+edge || got.Min.Y <= preview.Min.Y+edge || got.Max.X >= preview.Max.X-edge || got.Max.Y >= preview.Max.Y-edge {
		s.scanNote(try.report, "live scan: %s: warning: the black of the code touches the edge of the preview: the camera shows the code cut", try.name)
	}
	if far := preview.Dx() / 16; absInt(got.Min.X-want.Min.X) > far || absInt(got.Max.X-want.Max.X) > far {
		s.scanNote(try.report, "live scan: %s: warning: the code is not where the calibration says it is, by more than %d pixels along the screen", try.name, far)
	}
}

// absInt is the size of n.
func absInt(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// awaitScan waits, from the tap on Photo, until the dialog of the trust shows its button, which it returns the screen of, and
// answers what comes before it: the dialog of the system that asks for the camera is allowed, a camera that the app cannot use,
// or is denied, fails the run, and a code that is no pairing link, a computer that does not answer, or no code in time are for
// another try. The preview is photographed once, as the evidence that the camera shows the picture, when it shows one.
func (s *session) awaitScan(c config, try scanTry, timeout time.Duration) (screen, error) {
	name := try.name
	deadline := s.now().Add(timeout)
	var last screen
	var aimed time.Time
	viewed := false
	for {
		if shot, err := s.dump(); err == nil {
			last = shot
			switch state := scanScreen(shot); state {
			case scanTrust:
				return shot, nil
			case scanAsking:
				if err := s.allowCamera(shot); err != nil {
					return shot, err
				}
			case scanDenied:
				s.keepDump(c.shots, name+"-denied", shot)
				return shot, errors.New("the app is not let use the camera: it says that the camera access is off")
			case scanNoCamera:
				s.keepDump(c.shots, name+"-no-camera", shot)
				_ = s.screenshotTo(filepath.Join(c.shots, name+"-no-camera.png"))
				return shot, errors.New("the app has no camera to use (\"The camera is not available.\"): the emulator was not started with a back camera, -camera-back imagefile:FILE")
			case scanNotLink:
				s.keepDump(c.shots, name+"-not-link", shot)
				_ = s.screenshotTo(filepath.Join(c.shots, name+"-not-link.png"))
				return shot, scanRetry{errors.New("the camera read a code that the app does not take for a pairing link")}
			case scanUnreachable:
				s.keepDump(c.shots, name+"-unreachable", shot)
				return shot, scanRetry{errors.New("the dialog of the trust says that the computer did not answer")}
			case scanAiming:
				if aimed.IsZero() {
					aimed = s.now()
				}
				if !viewed {
					viewed = s.viewfinder(c, try, shot, aimed)
				}
			}
		}
		if !s.now().Before(deadline) {
			s.keepDump(c.shots, name+"-no-dialog", last)
			_ = s.screenshotTo(filepath.Join(c.shots, name+"-no-dialog.png"))
			return last, scanRetry{fmt.Errorf("no dialog of the trust within %s of the tap on Photo (%s): the screen has %s", timeout, scanScreen(last), labelsOf(last.elements))}
		}
		s.sleep(pollInterval)
	}
}

// cameraLines picks from the log of the device the lines that say something of the camera, the reading of the codes and
// the app, the last limit of them.
func cameraLines(log string, limit int) string {
	var lines []string
	for _, line := range strings.Split(log, "\n") {
		if cameraLine.MatchString(line) {
			lines = append(lines, line)
		}
	}
	if len(lines) > limit {
		lines = lines[len(lines)-limit:]
	}
	return strings.Join(lines, "\n")
}

// scanNotesHeader opens the notes of the tries in live-scan-camera.txt.
const scanNotesHeader = "what the tries of the scan measured and showed the camera:"

// keepScanNotes leaves in dir the notes of a scan that passed: the window that the calibration measured and where the code that the
// camera read was put in it, which a run that fails has in live-scan-camera.txt too, under what the device says of its cameras.
func (s *session) keepScanNotes(dir, tries string) {
	if dir == "" {
		return
	}
	_ = writeFile(filepath.Join(dir, "live-scan-camera.txt"), scanNotesHeader+"\n"+tries)
}

// keepCameraEvidence leaves in dir what explains a camera that showed no code: what the tries measured and showed it (tries), whether
// the device has the cameras that the app asks for (the features, the camera service), how the system sees the permission, and the lines of
// the log about them. Nothing here fails the run, which has its error already.
func (s *session) keepCameraEvidence(dir, tries string) {
	if dir == "" {
		return
	}
	var report strings.Builder
	if tries != "" {
		fmt.Fprintf(&report, "%s\n%s\n", scanNotesHeader, tries)
	}
	for _, command := range []string{
		"pm list features | grep -i camera",
		"dumpsys media.camera | head -n 60",
		"dumpsys package dev.vfox.vfoxplus | grep -i -E 'permission.CAMERA|granted=' | head -n 20",
		"getprop | grep -i -E 'camera|qemu'",
	} {
		out, err := s.adb("shell", command)
		fmt.Fprintf(&report, "$ %s\n%s", command, out)
		if err != nil {
			fmt.Fprintf(&report, "[%v]\n", err)
		}
		report.WriteString("\n")
		if errors.Is(err, errNoAnswer) {
			break
		}
	}
	if text, err := s.logText(); err == nil {
		fmt.Fprintf(&report, "$ logcat -d | grep (the camera, the codes and the app), the last 200 lines\n%s\n", cameraLines(text, 200))
	}
	_ = writeFile(filepath.Join(dir, "live-scan-camera.txt"), report.String())
}
