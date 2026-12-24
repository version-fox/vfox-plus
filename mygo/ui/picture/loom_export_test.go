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

package picture

// What the tests of the loom (loom_test.go) reach of it: the texts that it writes, the kinds of detail that it can leave out, the
// pieces that its celebration throws, and the springs of its light.

import (
	"slices"
	"sync"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/ui/kit"
)

// LoomSaid lists the texts that the loom writes, in the order that it writes them, until the test ends. The list is read once no
// window draws.
func LoomSaid(t testing.TB) func() []string {
	var (
		mu   sync.Mutex
		said []string
	)
	saved := loomSaid
	loomSaid = func(text string) {
		mu.Lock()
		said = append(said, text)
		mu.Unlock()
	}
	t.Cleanup(func() { loomSaid = saved })
	return func() []string {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(said)
	}
}

// LoomKinds are the names of the kinds of detail of the loom, in the order of their bits.
var LoomKinds = []string{
	"wood", "texture", "folds", "sheen", "shaft", "motes", "sway", "beater", "weights", "fray", "spools", "trail", "shed", "light", "ripple",
	"selvedge", "tie", "lease", "badge", "seam", "fibres", "pulse", "sweep", "shimmer", "twinkle", "glow", "wash", "motif", "hem", "emblem",
}

// LoomLeaveOut has the loom leave out the kind of detail named, until the test ends.
func LoomLeaveOut(t testing.TB, name string) {
	t.Helper()
	for i, kind := range LoomKinds {
		if kind == name {
			loomOff.Store(1 << i)
			t.Cleanup(func() { loomOff.Store(0) })
			return
		}
	}
	t.Fatalf("the loom has no kind of detail named %q", name)
}

// LoomKindBits is the kinds of detail as the loom numbers them, to check that the names above are those that it has.
func LoomKindBits() []uint32 {
	return []uint32{
		uint32(detailWood), uint32(detailTexture), uint32(detailFolds), uint32(detailSheen), uint32(detailShaft), uint32(detailMotes),
		uint32(detailSway), uint32(detailBeater), uint32(detailWeights), uint32(detailFray), uint32(detailSpools), uint32(detailTrail),
		uint32(detailShed), uint32(detailLight), uint32(detailRipple), uint32(detailSelvedge), uint32(detailTie), uint32(detailLease),
		uint32(detailBadge), uint32(detailSeam), uint32(detailFibres), uint32(detailPulse), uint32(detailSweep), uint32(detailShimmer),
		uint32(detailTwinkle), uint32(detailGlow), uint32(detailWash), uint32(detailMotif), uint32(detailHem), uint32(detailEmblem),
	}
}

// LoomDetailCount is how many kinds of detail the loom has.
func LoomDetailCount() int { return int(detailCount) }

// LoomPiece is where a piece of the celebration of the loom is, before it is held inside the picture, how large it is and how opaque.
type LoomPiece struct{ X, Y, Size, Alpha float32 }

// LoomPieces lists the pieces that the celebration throws, each at the place where the loom works it out, until the test ends.
func LoomPieces(t testing.TB) func() []LoomPiece {
	var (
		mu     sync.Mutex
		pieces []LoomPiece
	)
	saved := loomPiece
	loomPiece = func(x, y, size, alpha float32) {
		mu.Lock()
		pieces = append(pieces, LoomPiece{x, y, size, alpha})
		mu.Unlock()
	}
	t.Cleanup(func() { loomPiece = saved })
	return func() []LoomPiece {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(pieces)
	}
}

// LoomSprings are the springs of the light of the loom, which are its own.
func LoomSprings() map[string]kit.Spring {
	return map[string]kit.Spring{"glow": glowSpring, "pulse": pulseSpring}
}
