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
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"github.com/version-fox/vfox-plus/mygo/phone/remote"
	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

func TestThePairingAddressesStartWithThePublicOne(t *testing.T) {
	web := remote.WebState{
		PublicAddress: "https://pub.example:8443",
		Addresses:     []string{"https://10.0.0.2:8443", "https://pub.example:8443", "10.0.0.3"},
	}
	if got := settingsInitialHost(web); got != "https://pub.example:8443" {
		t.Errorf("the link names %q first, want the public address", got)
	}
	choices := settingsHostChoices(web)
	var values, labels []string
	for _, choice := range choices {
		values = append(values, choice.Value)
		labels = append(labels, choice.Label)
	}
	wantValues := "https://pub.example:8443 https://10.0.0.2:8443 10.0.0.3"
	wantLabels := "pub.example:8443 10.0.0.2:8443 10.0.0.3"
	if got := strings.Join(values, " "); got != wantValues {
		t.Errorf("the addresses are %q, want %q", got, wantValues)
	}
	if got := strings.Join(labels, " "); got != wantLabels {
		t.Errorf("the labels are %q, want %q (without the scheme, as the web writes them)", got, wantLabels)
	}
}

func TestWithoutAPublicAddressTheFirstOneIsTheDefault(t *testing.T) {
	web := remote.WebState{Addresses: []string{"192.168.1.5:8443"}}
	if got := settingsInitialHost(web); got != "192.168.1.5:8443" {
		t.Errorf("the link names %q, want the first address", got)
	}
	if got := settingsInitialHost(remote.WebState{}); got != "" {
		t.Errorf("a computer with no address names %q, want none (the computer chooses)", got)
	}
}

func TestThePairingCodeIsASquareWithAQuietZone(t *testing.T) {
	matrix, err := settingsQRMatrix("https://192.168.1.5:8443/auth/connect/0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	if len(matrix) < 21 {
		t.Fatalf("the code has %d rows, want at least 21 (version 1)", len(matrix))
	}
	for y, row := range matrix {
		if len(row) != len(matrix) {
			t.Fatalf("row %d has %d modules, want %d (a square)", y, len(row), len(matrix))
		}
	}
	for x := range matrix[0] {
		if matrix[0][x] {
			t.Fatal("the first row is dark: the code has no quiet zone")
		}
	}
}

// The link and the fingerprint of a pairing are folded away under a button, which says to TalkBack whether they are shown.
func TestThePairingDetailsSayWhetherTheyAreShown(t *testing.T) {
	tt := newPartTester(t, newRoot(t), func(k kit.Ctx) {
		settingsPairingDetails(k, func() string { return "https://192.168.1.5:8443/auth/connect/0123" }, func() string { return "AB:CD" })
	})
	tt.Frame()
	foldSays(t, tt, "Link and certificate", "Collapsed")
	envClick(t, tt, "Link and certificate")
	pairWaitFor(t, tt, "AB:CD")
	foldSays(t, tt, "Link and certificate", "Expanded")
}

// pairingsAsked are the pairing links that the computer was asked for, as it recorded them: the method, the path and the address.
func pairingsAsked(f *tsFake) []string {
	var asked []string
	for _, call := range f.tsRecorded() {
		if strings.HasPrefix(call, "POST /api/web/pairing") {
			asked = append(asked, call)
		}
	}
	return asked
}

// pairingDialogAsking opens the pairing dialog, and returns once the computer has the request of its link, whose answer it keeps.
func pairingDialogAsking(t *testing.T) (*Root, *ui.Tester, *tsFake) {
	t.Helper()
	f := settingsServer(t)
	settingsListening(f)
	root, tt := settingsWindow(t, f)
	tsWaitText(t, tt, "Show code")
	arrived, _ := f.tsHoldReply(t, http.MethodPost, "/api/web/pairing", nil)
	if err := tt.Click("Show code"); err != nil {
		t.Fatalf("Click(Show code): %v", err)
	}
	tsWaitUntil(t, tt, "the link to be asked for", func() bool { return closed(arrived) })
	return root, tt, f
}

// A link that the app's going to the background cancelled while the computer made it is no failure to show: the dialog goes on waiting,
// and asks again, for the address that it had, as the app comes back.
func TestAPairingLinkThatTheAppLeftWhileItWasAskedForIsAskedAgainAsTheAppComesBack(t *testing.T) {
	root, tt, f := pairingDialogAsking(t)
	root.Service().Suspend()
	// The request ends as the app goes, and the dialog has it before the app comes back.
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if tsHas(tt, "Retry") || tsHas(tt, "Something went wrong.") {
		t.Fatalf("the dialog says that the link could not be made, where the app only went away; the frame shows %q", tt.Texts())
	}
	root.Service().Resume()
	tsWaitText(t, tt, "Each link works once, for five minutes.")
	asked := pairingsAsked(f)
	if len(asked) != 2 || asked[0] != asked[1] {
		t.Errorf("the computer was asked for %q, want the link of the same address twice", asked)
	}
}

// The app may come back before the dialog has the answer of the request that its going away cancelled: nothing tells the dialog then
// but the answer itself, which asks again at once.
func TestAPairingLinkThatTheAppLeftAndCameBackToBeforeTheAnswerWasSeenIsAskedAgain(t *testing.T) {
	root, tt, f := pairingDialogAsking(t)
	root.Service().Suspend()
	root.Service().Resume()
	tsWaitText(t, tt, "Each link works once, for five minutes.")
	asked := pairingsAsked(f)
	if len(asked) != 2 || asked[0] != asked[1] {
		t.Errorf("the computer was asked for %q, want the link of the same address twice", asked)
	}
	if tsHas(tt, "Retry") || tsHas(tt, "Something went wrong.") {
		t.Errorf("the dialog says that the link could not be made; the frame shows %q", tt.Texts())
	}
}

// A dialog that was closed while its link was being made asks the computer for no other as the app goes away and comes back: nobody
// would see it.
func TestAPairingDialogThatWasClosedWhileItsLinkWasAskedForAsksForNoOtherAsTheAppComesBack(t *testing.T) {
	root, tt, f := pairingDialogAsking(t)
	if err := tt.Click("Close"); err != nil {
		t.Fatalf("Click(Close): %v; the frame shows %q", err, tt.Texts())
	}
	tsSettle(tt)
	root.Service().Suspend()
	root.Service().Resume()
	for range 20 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
		time.Sleep(5 * time.Millisecond)
	}
	if asked := pairingsAsked(f); len(asked) != 1 {
		t.Errorf("the computer was asked for %q: a link that nobody sees was made", asked)
	}
}
