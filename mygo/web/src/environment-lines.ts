/*
 * Copyright 2026 Han Li and contributors
 *
 * Licensed under the Apache License, Version 2.0 (the "License");
 * you may not use this file except in compliance with the License.
 * You may obtain a copy of the License at
 *
 *   http://www.apache.org/licenses/LICENSE-2.0
 *
 * Unless required by applicable law or agreed to in writing, software
 * distributed under the License is distributed on an "AS IS" BASIS,
 * WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
 * See the License for the specific language governing permissions and
 * limitations under the License.
 */

// The extra environment variables of vfox as the settings write them, one `KEY=value` per line. The rules are those of the
// desktop (ParseEnvironmentLines and FormatEnvironmentLines of mygo/core/settings), so that a line means the same in every
// interface: blank lines and lines that begin with `#` are skipped, a name is letters, digits and `_` that does not begin
// with a digit, and the spaces around the name and the value go. A line that is none of these is named and never dropped:
// saving replaces every variable, so a line that was dropped would delete its variable.

import { t, tn } from "./i18n";

/** What the lines say: the variables of the valid ones, and the numbers, from 1, of those that are none. */
export interface ParsedEnvironment {
  variables: Record<string, string>;
  invalidLines: number[];
}

const NAME = /^[A-Za-z_][A-Za-z0-9_]*$/;

/** Reads `KEY=value` lines. */
export function parseEnvironmentLines(text: string): ParsedEnvironment {
  // No prototype, so that a variable called __proto__ is one like the others.
  const variables = Object.create(null) as Record<string, string>;
  const invalidLines: number[] = [];
  text.split("\n").forEach((raw, index) => {
    const line = raw.trim();
    if (line === "" || line.startsWith("#")) return;
    const at = line.indexOf("=");
    const name = at < 0 ? "" : line.slice(0, at).trim();
    if (!NAME.test(name)) {
      invalidLines.push(index + 1);
      return;
    }
    variables[name] = line.slice(at + 1).trim();
  });
  return { variables, invalidLines };
}

/** Writes variables as lines, sorted by name, as the computer does. */
export function formatEnvironmentLines(variables: Record<string, string>): string {
  return Object.keys(variables)
    .sort()
    .map((name) => name + "=" + variables[name])
    .join("\n");
}

/** What the page says of the lines that are wrong: which they are (`settingsEnvironmentInvalid` of the desktop). */
export function invalidLinesText(lines: number[]): string {
  return tn("envInvalidOne", "envInvalidMany", lines.length, { lines: lines.join(t("listSeparator")) });
}
