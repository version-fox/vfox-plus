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
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/version-fox/vfox-plus/mygo/phone/app"
	"github.com/version-fox/vfox-plus/mygo/phone/i18n"
	"github.com/version-fox/vfox-plus/mygo/phone/internal/phonetest"
)

// TestAConnectingPhoneShowsItsProgress checks the strip above the tabs while the saved
// computer is checked: the tabs are shown, with the progress.
func TestAConnectingPhoneShowsItsProgress(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	tt := newTester(t, root, 480, 900)
	tt.Frame()
	if root.Service().Status().Session != app.Connecting {
		t.Fatalf("the session is %v, want connecting", root.Service().Status().Session)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneSessionConnecting"))
	if !hasText(tt, "Settings") {
		t.Errorf("a connecting phone shows %q; want the tabs", tt.Texts())
	}
	pairSavePicture(t, tt, "session-connecting")
}

// TestAnUnreachableComputerShowsRetry checks that a computer that does not answer keeps
// the tabs, says so, and offers the retry.
func TestAnUnreachableComputerShowsRetry(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	fd.server.Close()
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the computer to be unreachable", func() bool {
		return root.Service().Status().Session == app.Unreachable
	})
	pairWaitFor(t, tt, "Retry")
	if !hasText(tt, noticeText(app.KindUnreachable)) {
		t.Errorf("the strip does not say why; the frame shows %q", tt.Texts())
	}
	if err := tt.Click("Retry"); err != nil {
		t.Fatalf("Click(Retry): %v", err)
	}
	tt.Frame()
	pairSavePicture(t, tt, "session-unreachable")
}

// TestABriefBreakOfTheConnectionIsNotSaid checks that the strip says nothing of a
// connection that broke while the phone was paired and came back with the next try, so
// that the pages stay where they are, and says it once it stayed broken.
func TestABriefBreakOfTheConnectionIsNotSaid(t *testing.T) {
	fd := newPairDesktop(t)
	fd.greets = true
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	// The strip alone: the pages say what their own reads met.
	tt := newPartTester(t, root, root.sessionStrip)
	paired := func() bool { return root.Service().Status().Session == app.Paired }
	streaming := func(streams int) func() bool { return func() bool { return paired() && fd.openStreams() == streams } }
	pairWaitUntil(t, tt, "the connection", streaming(1))
	tt.Frame()
	said := func() bool { return hasText(tt, noticeText(app.KindUnreachable)) }

	fd.server.CloseClientConnections()
	pairWaitUntil(t, tt, "the break", func() bool { return !paired() })
	tt.Frame()
	// The phone tries again after app.DefaultRetryDelay. The frames are drawn at the
	// pace of a phone's while it waits, as each moves the clock of the window, which the
	// grace follows, on by one frame.
	for deadline := time.Now().Add(3 * app.DefaultRetryDelay); !streaming(2)(); {
		if time.Now().After(deadline) {
			t.Fatalf("the connection again did not happen; the frame shows %q", tt.Texts())
		}
		if said() {
			t.Fatalf("a break of a moment is said: %q", tt.Texts())
		}
		time.Sleep(16 * time.Millisecond)
		tt.Frame()
	}
	tt.Frame()

	// A computer that stays away is said once the moment has passed.
	if err := fd.server.Listener.Close(); err != nil {
		t.Fatal(err)
	}
	fd.server.CloseClientConnections()
	pairWaitUntil(t, tt, "the break", func() bool { return !paired() })
	tt.Frame()
	if said() {
		t.Error("said at once")
	}
	// The time of the first break, which the reconnection ended some seconds into, is not that of this one.
	tt.Advance(unreachableGrace - time.Second)
	tt.Frame()
	if said() {
		t.Errorf("said before the moment of this break has passed: %q", tt.Texts())
	}
	tt.Advance(unreachableGrace)
	tt.Frame()
	if !said() {
		t.Errorf("not said after %v: %q", unreachableGrace, tt.Texts())
	}
	pairSavePicture(t, tt, "session-broke")
}

// TestANeedsPairingComputerShowsTheExplanation checks the pairing page of a phone whose
// computer no longer accepts it: the explanation, and the computer it had.
func TestANeedsPairingComputerShowsTheExplanation(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, false)
	tt := newTester(t, root, 480, 900)
	tt.Frame()
	if root.Service().Status().Session != app.NeedsPairing {
		t.Fatalf("the session is %v, want needs pairing", root.Service().Status().Session)
	}
	for _, text := range []string{"This phone must pair again", noticeText(app.KindUnpaired), "Last computer", fd.server.URL, "Pair again"} {
		if !hasText(tt, text) {
			t.Errorf("the pairing page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	if hasText(tt, "Settings") {
		t.Error("a phone that must pair again shows the tabs")
	}
	// Pair again takes the link of the clipboard, as the computer shows it.
	link := fd.server.URL + "/auth/connect/" + pairTestToken
	tt.SetClipboard(link)
	if err := tt.Click("Pair again"); err != nil {
		t.Fatalf("Click(Pair again): %v", err)
	}
	tt.Frame()
	if root.linkText.Peek() != link {
		t.Errorf("Pair again left the field with %q, want the clipboard's link %q", root.linkText.Peek(), link)
	}
	pairSavePicture(t, tt, "session-needs-pairing")
}

// TestASavedSessionThatCannotBeReadSaysSo checks the pairing page of a phone whose saved session cannot be read, as on
// a phone that a backup of the app was restored to: the computer, which was not asked, is not said to refuse it.
func TestASavedSessionThatCannotBeReadSaysSo(t *testing.T) {
	fd := newPairDesktop(t)
	pairSavedRoot(t, fd.server.URL, fd.certificate, false)
	session := filepath.Join(os.Getenv("XDG_CONFIG_HOME"), configDirName, sessionFile)
	if err := os.WriteFile(session, []byte("what another phone encrypted"), 0o600); err != nil { //nolint:gosec // Under the directory of the test.
		t.Fatal(err)
	}
	root, err := newQuietRoot()
	if err != nil {
		t.Fatal(err)
	}
	tt := newTester(t, root, 480, 900)
	tt.Frame()
	if got := root.Service().Status().Session; got != app.NeedsPairing {
		t.Fatalf("the session is %v, want needs pairing", got)
	}
	for _, text := range []string{"This phone must pair again", i18n.Text("phonePairSessionUnreadable"), "Last computer", fd.server.URL} {
		if !hasText(tt, text) {
			t.Errorf("the pairing page has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	if hasText(tt, noticeText(app.KindUnpaired)) {
		t.Errorf("the computer is said to refuse the phone: %q", tt.Texts())
	}
	pairSavePicture(t, tt, "session-unreadable")
}

// TestACertificateThatChangedIsWarnedAndNotTrusted checks a computer whose certificate is
// not the one saved: the phone refuses it, the pairing page warns, and nothing is trusted.
func TestACertificateThatChangedIsWarnedAndNotTrusted(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, phonetest.Another(t), true) // The computer presents another certificate than the one saved.
	pairStartService(t, root)
	tt := newTester(t, root, 480, 900)
	pairWaitUntil(t, tt, "the refusal of the certificate", func() bool {
		return root.Service().Status().Session == app.CertificateChanged
	})
	pairWaitFor(t, tt, "The computer's certificate changed")
	if !hasText(tt, "Pair again") {
		t.Errorf("the warning offers no way to pair again; the frame shows %q", tt.Texts())
	}
	if !hasText(tt, noticeText(app.KindCertificateChanged)) {
		t.Errorf("the warning does not say why; the frame shows %q", tt.Texts())
	}
	fd.mu.Lock()
	connects := fd.connects
	fd.mu.Unlock()
	if connects != 0 {
		t.Errorf("the phone exchanged a token with the changed computer %d times", connects)
	}
	pairSavePicture(t, tt, "session-cert-changed")
}

// TestThePhoneGroupShowsTheComputerAndPairsOrDisconnects checks the group of this phone:
// the address of the computer, the page of a new link that keeps the session, and the
// disconnection, which waits for the confirmation and then forgets the computer.
func TestThePhoneGroupShowsTheComputerAndPairsOrDisconnects(t *testing.T) {
	fd := newPairDesktop(t)
	root := pairSavedRoot(t, fd.server.URL, fd.certificate, true)
	pairStartService(t, root)
	paired := newTester(t, root, 480, 900)
	pairWaitUntil(t, paired, "the connection", func() bool {
		return root.Service().Status().Session == app.Paired
	})
	tt := newPartTester(t, root, root.phoneGroup)
	for _, text := range []string{"This phone", fd.server.URL, "Pair a new link", "Disconnect"} {
		if !hasText(tt, text) {
			t.Errorf("the group has no %q; the frame shows %q", text, tt.Texts())
		}
	}
	if err := tt.Click("Pair a new link"); err != nil {
		t.Fatalf("Click(Pair a new link): %v", err)
	}
	tt.Frame()
	if pages := root.App().Pages(); len(pages) != 1 || pages[0].Kind != app.PagePair {
		t.Errorf("pairing a new link opened %v; want the pairing page", pages)
	}
	if root.Service().Status().Session != app.Paired {
		t.Errorf("pairing a new link changed the session to %v", root.Service().Status().Session)
	}
	root.App().Pop()

	if err := tt.Click("Disconnect"); err != nil {
		t.Fatalf("Click(Disconnect): %v", err)
	}
	pairWaitFor(t, tt, i18n.TextIn(i18n.English, "phoneOutTitle"))
	if root.Service().Status().Session != app.Paired {
		t.Errorf("the phone disconnected before the confirmation")
	}
	pairSavePicture(t, tt, "phone-group")
	if err := tt.Click("Disconnect"); err != nil {
		t.Fatalf("Click(Disconnect) to confirm: %v", err)
	}
	pairWaitUntil(t, tt, "the disconnection", func() bool { return root.Service().Status().Session == app.Unpaired })
}
