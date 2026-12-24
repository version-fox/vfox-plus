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

package gateway

import (
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/version-fox/vfox-plus/mygo/ui/shapes"
)

// taskShapesMark is where the part of mygo/web/src/task-shapes.ts that the shape library makes begins: what is before it (the licence, the words about the file
// and its imports) is the file's own.
const taskShapesMark = "export const SHAPE_COUNT = "

// taskShapesData writes the shapes of the stages of an installation, and the morphs between them, as task-shapes.ts has them from taskShapesMark on: the four
// shapes of mygo/ui/pages/taskstages.go (ShapeCookie6, ShapeSunny, ShapePentagon, ShapeClover4), the same fitted to their circle as the mark of a task has them
// (taskmark.go), and the morph between each two of the fitted ones, each to a thousandth (a sixtieth of a pixel on the largest shape that the page draws).
func taskShapesData() string {
	cubics := func(list []shapes.Cubic, indent string) string {
		var out strings.Builder
		for _, cubic := range list {
			parts := make([]string, len(cubic))
			for i, x := range cubic {
				parts[i] = svgNumber(x)
			}
			fmt.Fprintf(&out, "%s[%s],\n", indent, strings.Join(parts, ", "))
		}
		return out.String()
	}
	stage := []*shapes.Polygon{shapes.ShapeCookie6, shapes.ShapeSunny, shapes.ShapePentagon, shapes.ShapeClover4}
	names := []string{"resolve (ShapeCookie6)", "download (ShapeSunny)", "verify (ShapePentagon)", "unpack (ShapeClover4)"}
	var out strings.Builder
	out.WriteString(taskShapesMark + "4;\n")
	out.WriteString("\n/** The shapes of the row of the stages, as the library draws them (Polygon.Cubics), in the order of the stages: resolve, download, verify, unpack. */\n")
	out.WriteString("export const STAGE_OUTLINES: readonly (readonly Cubic[])[] = [\n")
	for i, polygon := range stage {
		fmt.Fprintf(&out, "  // %s\n  [\n%s  ],\n", names[i], cubics(polygon.Cubics, "    "))
	}
	out.WriteString("];\n")

	fitted := make([]*shapes.Polygon, len(stage))
	out.WriteString("\n/** The same shapes fitted to their circle (Polygon.FitToCircle), which keeps them inside their box as they turn: those that the mark has. */\n")
	out.WriteString("export const FITTED_OUTLINES: readonly (readonly Cubic[])[] = [\n")
	for i, polygon := range stage {
		fitted[i] = polygon.FitToCircle()
		fmt.Fprintf(&out, "  // %s\n  [\n%s  ],\n", names[i], cubics(fitted[i].Cubics, "    "))
	}
	out.WriteString("];\n")

	out.WriteString("\n/** The morph from the fitted shape of a stage to that of another: STAGE_MORPHS[from][to], none from a shape to itself. */\n")
	out.WriteString("export const STAGE_MORPHS: readonly (readonly (MorphData | null)[])[] = [\n")
	for i := range fitted {
		out.WriteString("  [\n")
		for j := range fitted {
			if i == j {
				out.WriteString("    null,\n")
				continue
			}
			morph := shapes.NewMorph(fitted[i], fitted[j])
			fmt.Fprintf(&out, "    // %s to %s\n    {\n", names[i], names[j])
			fmt.Fprintf(&out, "      start: [\n%s      ],\n", cubics(morph.AsCubics(0), "        "))
			fmt.Fprintf(&out, "      end: [\n%s      ],\n", cubics(morph.AsCubics(1), "        "))
			out.WriteString("    },\n")
		}
		out.WriteString("  ],\n")
	}
	out.WriteString("];\n")
	return out.String()
}

func TestTheShapesOfTheTasksOnThePageAreThoseOfTheDesktop(t *testing.T) {
	const file = "../web/src/task-shapes.ts"
	want := taskShapesData()
	got, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	at := strings.Index(string(got), taskShapesMark)
	if os.Getenv("VFOX_PLUS_WRITE_TASK_SHAPES") != "" && at >= 0 {
		// The file is the constant above, and what is written is its own head and what the library makes, when whoever runs the test says so.
		if err := os.WriteFile(file, append(got[:at:at], want...), 0o600); err != nil { //nolint:gosec // See above.
			t.Fatal(err)
		}
		return
	}
	if at < 0 || string(got[at:]) != want {
		t.Errorf("mygo/web/src/task-shapes.ts is not what the shape library makes; write it again with\n  VFOX_PLUS_WRITE_TASK_SHAPES=1 go test ./gateway/ -run TheShapesOfTheTasks")
	}
}
