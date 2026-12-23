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
// the code that it shows for it (phonelink.Computer.PairingCode), draws the code on a frame of a camera (qrpicture.go), writes it
// over FILE, and taps Photo on the pairing page: the app opens the camera, which the emulator opens on the new file, and the
// live reading of the app (CameraX with ZXing, which tells a code once it is in view) reads the link, which turns the camera
// off, fills in the field, and opens the dialog "Trust this computer?" (pairScanned in mygo/phone/screens/pairing_camera.go).
// The tool then asserts what the dialog says, as a person compares it: the address is the one of the link that the picture
// was made of, and the fingerprint has the form of one. It taps the button that trusts the computer, and the fingerprint
// that the app logs for the pairing must be the one that the dialog showed.
//
// The camera is given the picture before it is opened, and a try that reads nothing in scanTimeout turns the camera off and on
// again with a new code (the emulator reads the file anew each time the camera opens), up to scanTries times. Each try is in the
// output, so that a run that needed one is not taken for a run that did not.

import (
	"errors"
	"fmt"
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

// pairByScan pairs the phone with the code that the camera of the emulator sees, as the package documentation of this file
// says, and returns the match of the line that the app logs for the pairing, as pairPhone does. It is --check-live-scan.
func (s *session) pairByScan(c config, pkg string, links *pairingLinks) (match []string, err error) {
	defer func() {
		if err != nil {
			s.keepCameraEvidence(c.shots)
			err = fmt.Errorf("live scan: %w", err)
		}
	}()
	if _, err := os.Stat(c.checkLiveScan); err != nil {
		return nil, fmt.Errorf("the file of the camera is not there (%w): the emulator reads its back camera from it, which it was to be started with: -camera-back imagefile:%s", err, c.checkLiveScan)
	}
	// An app that does not ask for the camera refuses the grant: the dialog of the system is then answered.
	if _, err := s.adb("shell", "pm", "grant", pkg, cameraPermission); err != nil {
		fmt.Fprintf(s.log, "live scan: warning: the camera was not granted to the app beforehand (%v): the dialog of the system is answered instead\n", err)
	}
	fmt.Fprintf(s.log, "live scan: START: the back camera of the emulator (%s) shows the code that the computer makes for the phone; the app has to read it, fill in the link and ask to trust the computer\n", c.checkLiveScan)
	for try := 1; ; try++ {
		match, err = s.scanOnce(c, pkg, links, try)
		var retry scanRetry
		if err == nil || !errors.As(err, &retry) {
			return match, err
		}
		if try == scanTries {
			return nil, fmt.Errorf("the camera paired nothing in %d tries, the last: %w", scanTries, retry.error)
		}
		fmt.Fprintf(s.log, "live scan: try %d of %d failed: %v: trying again with a new code\n", try, scanTries, retry.error)
		s.sleep(retryPause)
	}
}

// scanOnce is one try of the scan: a new code on the camera, the camera turned on, the dialog of the trust that it opens, and the
// pairing. An error that is a scanRetry is one that another try may mend.
func (s *session) scanOnce(c config, pkg string, links *pairingLinks, try int) ([]string, error) {
	name := fmt.Sprintf("live-scan-%d", try)
	link, svg, err := links.nextCode()
	if err != nil {
		return nil, err
	}
	address, ok := hostPort(link)
	if !ok {
		return nil, errors.New("the link of the computer names no host and port")
	}
	data, module, err := cameraPictureOf(svg)
	if err != nil {
		return nil, err
	}
	if err := s.cameraOff(c); err != nil {
		return nil, err
	}
	// The picture is put in place with the camera off: the emulator reads the file when the camera opens.
	if err := putCameraPicture(c.checkLiveScan, data); err != nil {
		return nil, err
	}
	fmt.Fprintf(s.log, "live scan: try %d of %d: the camera shows a picture of %d by %d pixels with the code of %s, %d pixels a module; tapping Photo\n",
		try, scanTries, cameraWidth, cameraHeight, address, module)
	if _, err := s.tapOnPage(photoLabel, tabTimeout, "button that opens the camera"); err != nil {
		return nil, err
	}
	shot, err := s.awaitScan(c, name, scanTimeout)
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

// awaitScan waits, from the tap on Photo, until the dialog of the trust shows its button, which it returns the screen of, and
// answers what comes before it: the dialog of the system that asks for the camera is allowed, a camera that the app cannot use,
// or is denied, fails the run, and a code that is no pairing link, a computer that does not answer, or no code in time are for
// another try. The preview is photographed once, as the evidence that the camera shows the picture.
func (s *session) awaitScan(c config, name string, timeout time.Duration) (screen, error) {
	deadline := s.now().Add(timeout)
	var last screen
	viewed := false
	for {
		if shot, err := s.dump(); err == nil {
			last = shot
			switch state := scanScreen(shot); state {
			case scanTrust:
				return shot, nil
			case scanAsking:
				fmt.Fprintln(s.log, "live scan: the system asks to let the app take pictures: allowing it")
				if target, ok := buttonFor(shot.elements, allowLabel); ok {
					x, y := target.center()
					if _, err := s.adb("shell", fmt.Sprintf("input tap %d %d", x, y)); err != nil {
						return shot, err
					}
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
				if !viewed {
					viewed = true
					_ = s.screenshotTo(filepath.Join(c.shots, name+"-viewfinder.png"))
					fmt.Fprintln(s.log, "live scan: the camera is on, and the app points it at the code")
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

// keepCameraEvidence leaves in dir what explains a camera that showed no code: whether the device has the cameras that the app
// asks for (the features, the camera service), how the system sees the permission, and the lines of the log about them. Nothing
// here fails the run, which has its error already.
func (s *session) keepCameraEvidence(dir string) {
	if dir == "" {
		return
	}
	var report strings.Builder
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
