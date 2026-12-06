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

// What the page checks before it asks the computer, so that it says at once what the computer would refuse. The rules are
// the computer's (MinWebPort and MaxWebPort in mygo/core/settings, and the variables of an address in mygo/core/profile),
// which stay the authority: a value that passes here may still be refused there, and it is then said in the same words.

/** The least port that other devices may connect to: the ports below it are the system's. */
export const MIN_PORT = 1024;

/** The most: there is no port above it. */
export const MAX_PORT = 65535;

/** The port that text names, or null where it names none that other devices may connect to: a whole number from MIN_PORT to MAX_PORT. */
export function portOf(text: string): number | null {
  const typed = text.trim();
  if (!/^\d+$/.test(typed)) return null;
  const port = Number(typed);
  return port >= MIN_PORT && port <= MAX_PORT ? port : null;
}

/**
 * Whether text is an address that a variable of an address takes, such as a mirror: it starts with http:// or https://,
 * names a host and has no space. Without the scheme, vfox takes it for a file of the computer.
 */
export function validAddress(text: string): boolean {
  if (!/^https?:\/\/[^\s/?#]/i.test(text) || /\s/.test(text)) return false;
  try {
    new URL(text);
    return true;
  } catch {
    return false;
  }
}
