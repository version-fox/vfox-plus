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

package programpages

import (
	"fmt"
	"strings"
	"testing"
)

// smaps is the mappings of a phone app as Android's kernel lists them, cut short: the library, which the linker maps from
// the APK in four parts, the part of it that holds the relocated tables (a copy that the process made), the heap of Go,
// another part with such tables that the system has put into swap, and a mapping of another file.
const smaps = `7a3c10000000-7a3c11200000 r--p 00a44000 fd:08 262731                     /data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk
Size:              18432 kB
KernelPageSize:        4 kB
Rss:                6120 kB
Pss:                6120 kB
Anonymous:             0 kB
7a3c11200000-7a3c11a00000 r-xp 01c44000 fd:08 262731                     /data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk
Size:               8192 kB
Rss:                7340 kB
Pss:                7340 kB
Anonymous:             0 kB
7a3c11a00000-7a3c11c00000 r--p 02444000 fd:08 262731                     /data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk
Size:               2048 kB
Rss:                1840 kB
Pss:                1840 kB
Anonymous:          1840 kB
7a3c11c00000-7a3c11d00000 rw-p 02644000 fd:08 262731                     /data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk
Size:               1024 kB
Rss:                 900 kB
Anonymous:           900 kB
7a3c11d00000-7a3c12000000 rw-p 00000000 00:00 0                          [anon:.bss]
Size:               3072 kB
Rss:                 512 kB
Anonymous:           512 kB
7a3c12000000-7a3c12200000 r--p 02944000 fd:08 262731                     /data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk
Size:               2048 kB
Rss:                 208 kB
Pss:                 208 kB
Anonymous:             0 kB
Swap:               1840 kB
SwapPss:             920 kB
7a3c20000000-7a3c20400000 r--p 00000000 fd:08 99                         /system/lib64/libc.so
Size:               4096 kB
Rss:                 800 kB
Anonymous:             0 kB
7a3c30000000-7a3c30100000 r--p 00000000 00:00 0                          [anon:cfi shadow]
Size:               1024 kB
Rss:                  64 kB
Anonymous:             0 kB
`

func TestParseSmapsReadsTheMappingsAndTheirSizes(t *testing.T) {
	mappings, err := parseSmaps(strings.NewReader(smaps))
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 8 {
		t.Fatalf("%d mappings, want 8: %+v", len(mappings), mappings)
	}
	text := mappings[1]
	if text.start != 0x7a3c11200000 || text.end != 0x7a3c11a00000 || string(text.perms[:]) != "r-xp" ||
		text.path != "/data/app/~~Zx7q==/dev.vfox.vfoxplus-3k==/base.apk" || text.rss != 7340 || text.anonymous != 0 {
		t.Errorf("the text is %+v", text)
	}
	if relocated := mappings[2]; relocated.rss != 1840 || relocated.anonymous != 1840 {
		t.Errorf("the relocated tables are %+v", relocated)
	}
	if bss := mappings[4]; bss.path != "[anon:.bss]" || bss.anonymous != 512 {
		t.Errorf("the bss is %+v", bss)
	}
	if out := mappings[5]; out.rss != 208 || out.anonymous != 0 || out.swapped != 1840 {
		t.Errorf("the tables in swap are %+v", out)
	}
}

func TestParseSmapsKeepsTheSpacesOfAPath(t *testing.T) {
	mappings, err := parseSmaps(strings.NewReader("7f0000000000-7f0000001000 r--p 00000000 fd:01 5   /tmp/a file (deleted)\nRss: 4 kB\n"))
	if err != nil || len(mappings) != 1 {
		t.Fatalf("%v, %+v", err, mappings)
	}
	if mappings[0].path != "/tmp/a file (deleted)" || mappings[0].rss != 4 {
		t.Errorf("the mapping is %+v", mappings[0])
	}
}

func TestParseSmapsSkipsWhatIsNotAMapping(t *testing.T) {
	mappings, err := parseSmaps(strings.NewReader("Rss: 4 kB\nnot a mapping\n7f00-7e00 r--p 0 0:0 0\n7f0000000000-7f0000001000 r--p 0 0:0 0 /x\nRss: lots\nAnonymous: 8 kB\n"))
	if err != nil {
		t.Fatal(err)
	}
	if len(mappings) != 1 || mappings[0].rss != 0 || mappings[0].anonymous != 8 {
		t.Errorf("the mappings are %+v", mappings)
	}
}

func TestEligibleAreTheReadOnlyMappingsOfTheFileOfTheCode(t *testing.T) {
	mappings, err := parseSmaps(strings.NewReader(smaps))
	if err != nil {
		t.Fatal(err)
	}
	// An address in the text of the library.
	chosen := eligible(mappings, 0x7a3c11300000)
	var starts []uintptr
	for _, m := range chosen {
		starts = append(starts, m.start)
	}
	// The first part and the text, and not the tables that the process copied, in memory or in swap, which would bring back
	// the pages of the file, nor what is written, nor what belongs to another file.
	if len(starts) != 2 || starts[0] != 0x7a3c10000000 || starts[1] != 0x7a3c11200000 {
		t.Errorf("chosen %#x, want the two that only read the file", starts)
	}
}

func TestEligibleAreNoneWhereTheCodeIsNotInAFile(t *testing.T) {
	mappings, err := parseSmaps(strings.NewReader(smaps))
	if err != nil {
		t.Fatal(err)
	}
	for name, address := range map[string]uintptr{
		"an anonymous mapping":           0x7a3c11d80000,
		"a mapping with a name":          0x7a3c30000000,
		"an address outside the process": 0x1000,
	} {
		if chosen := eligible(mappings, address); len(chosen) != 0 {
			t.Errorf("%s: chosen %+v", name, chosen)
		}
	}
}

// The reading happens while the app rests, to give memory back: what it allocates stays in the heap of Go until the next
// collection, which counts as much as the pages that it gives back. The lines that it does not use cost nothing.
func TestParseSmapsDoesNotAllocateForTheLinesItDoesNotUse(t *testing.T) {
	var text strings.Builder
	for i := range 3000 {
		address := 0x7a0000000000 + i*0x2000
		fmt.Fprintf(&text, "%x-%x rw-p 00000000 00:00 0 \n", address, address+0x1000)
		for _, name := range []string{"Size", "KernelPageSize", "MMUPageSize", "Rss", "Pss", "Pss_Dirty", "Shared_Clean", "Shared_Dirty",
			"Private_Clean", "Private_Dirty", "Referenced", "Anonymous", "KSM", "LazyFree", "AnonHugePages", "ShmemPmdMapped",
			"FilePmdMapped", "Shared_Hugetlb", "Private_Hugetlb", "Swap", "SwapPss", "Locked", "THPeligible"} {
			fmt.Fprintf(&text, "%s: %d kB\n", name, 4)
		}
		text.WriteString("VmFlags: rd wr mr mw me ac\n")
	}
	input := text.String()
	var count int
	allocations := testing.AllocsPerRun(5, func() {
		mappings, err := parseSmaps(strings.NewReader(input))
		if err != nil {
			t.Fatal(err)
		}
		count = len(mappings)
	})
	if count != 3000 {
		t.Fatalf("%d mappings, want 3000", count)
	}
	if allocations > 20 {
		t.Errorf("%v allocations for %d lines, which should not grow with the lines", allocations, strings.Count(input, "\n"))
	}
}
