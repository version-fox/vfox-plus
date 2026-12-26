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

// The rule for a test that needs what a checkout may not have: the icons that `vfxtool prepare` cuts (mygo/assets/icons), or a shell of
// Unix. On the machine of a person the test skips where the thing is not there, as they may not have made it yet and the other tests are
// worth their run. In CI it fails: a skip is a green run with nothing checked, and the thing is there unless the workflow was changed so
// that it is not (the step that cuts the icons comes before the tests, .github/workflows/mygo.yml), which is what the failure says.

import { it } from "vitest";

/** What a test that needs something does: it runs where the thing is there, and where it is not skips on a person's machine and fails in CI. */
export type Do = "run" | "skip" | "fail";

type Env = Record<string, string | undefined>;

/**
 * Whether this is a run of CI, which the runners of GitHub and most others mark by setting `CI`, to "true". A person's machine sets
 * none, and what sets it to nothing, "false" or "0" says that it is not one.
 */
export function inCI(env: Env = process.env): boolean {
  const value = (env.CI ?? "").trim().toLowerCase();
  return value !== "" && value !== "false" && value !== "0";
}

/** What a test that needs something does, where the thing is there or not. */
export function whatToDo(present: boolean, env: Env = process.env): Do {
  if (present) return "run";
  return inCI(env) ? "fail" : "skip";
}

/** Why a test that needs `what` fails in CI where it is not there. */
export function missing(what: string): string {
  return `${what} is not there, so this test would check nothing. On a person's machine it is skipped; in CI (CI is set) it fails, as a skip is a green run with nothing checked. The step that makes it comes before the tests (.github/workflows/mygo.yml), and it has not run, or it has made it elsewhere.`;
}

/** The part of `it` that is used, which a test of the rule can stand in for. */
interface Register {
  (name: string, body: () => void | Promise<void>): void;
  skip(name: string, body: () => void | Promise<void>): void;
}

/**
 * `it` for a test that needs `what`, which is there or not (`present`): the test runs where it is, and where it is not skips on the
 * machine of a person and fails in CI, with `what` as the reason.
 */
export function itNeeding(present: boolean, what: string, env: Env = process.env, register: Register = it as Register): (name: string, body: () => void | Promise<void>) => void {
  switch (whatToDo(present, env)) {
    case "run":
      return (name, body) => register(name, body);
    case "skip":
      return (name, body) => register.skip(name, body);
    default:
      return (name) =>
        register(name, () => {
          throw new Error(missing(what));
        });
  }
}
