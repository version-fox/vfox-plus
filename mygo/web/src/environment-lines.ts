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

// The extra environment variables of vfox as the settings write them, one `KEY=value` per line, as the desktop writes them
// (FormatEnvironmentLines of mygo/core/settings). The page shows them: the computer alone changes them.

/** Writes variables as lines, sorted by name, as the computer does. */
export function formatEnvironmentLines(variables: Record<string, string>): string {
  return Object.keys(variables)
    .sort()
    .map((name) => name + "=" + variables[name])
    .join("\n");
}
