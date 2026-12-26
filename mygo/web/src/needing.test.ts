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

import { describe, expect, it } from "vitest";
import { inCI, itNeeding, missing, whatToDo } from "./needing";

// The rule that the tests which need what a checkout may not have follow (picture-icons.test.ts, sdk-detail.test.ts), tested without a test
// that skips: a stand-in for `it` records what the rule does with each, and the one that would fail is called, which fails or does not.

/** A stand-in for `it` that records how a test is registered, and keeps its body. */
function recorder() {
  const registered: { how: "run" | "skip"; name: string; body: () => void | Promise<void> }[] = [];
  const register = Object.assign((name: string, body: () => void | Promise<void>) => void registered.push({ how: "run", name, body }), {
    skip: (name: string, body: () => void | Promise<void>) => void registered.push({ how: "skip", name, body }),
  });
  return { registered, register };
}

describe("a test that needs what a checkout may not have", () => {
  it("runs where the thing is there, in CI or on a person's machine", () => {
    for (const env of [{}, { CI: "true" }]) {
      const { registered, register } = recorder();
      const body = () => {};
      itNeeding(true, "the icons", env, register)("is held to the icons", body);
      expect(registered).toEqual([{ how: "run", name: "is held to the icons", body }]);
    }
  });

  it("skips on a person's machine where the thing is not there", () => {
    const { registered, register } = recorder();
    itNeeding(false, "the icons", {}, register)("is held to the icons", () => {});
    expect(registered.map(({ how, name }) => [how, name])).toEqual([["skip", "is held to the icons"]]);
  });

  it("fails in CI where the thing is not there, and says what is missing and why a skip would not do", () => {
    const { registered, register } = recorder();
    const body = () => {
      throw new Error("the body does not run: nothing is there to check");
    };
    itNeeding(false, "the icons that vfxtool prepare cuts (mygo/assets/icons)", { CI: "true" }, register)("is held to the icons", body);
    // It is a test that runs, and not one that skips, and its body is its own: the one that was given would only fail on what is missing.
    expect(registered).toHaveLength(1);
    expect([registered[0].how, registered[0].name]).toEqual(["run", "is held to the icons"]);
    expect(registered[0].body).not.toBe(body);
    expect(registered[0].body).toThrow("the icons that vfxtool prepare cuts (mygo/assets/icons) is not there");
    expect(registered[0].body).toThrow("a skip is a green run with nothing checked");
    expect(registered[0].body).toThrow(missing("the icons that vfxtool prepare cuts (mygo/assets/icons)"));
  });

  it("takes CI as the runners say it: set to something that is not nothing, false or 0", () => {
    for (const set of ["true", "1", "True", "yes", "github-actions", " true "]) expect([set, inCI({ CI: set })], set).toEqual([set, true]);
    for (const unset of [undefined, "", " ", "false", "False", "FALSE", "0"]) expect([unset, inCI({ CI: unset })], String(unset)).toEqual([unset, false]);
    expect(inCI({})).toBe(false);
    // What is not the variable of the rule does not set it.
    expect(inCI({ GITHUB_ACTIONS: "true", ci: "true" })).toBe(false);
  });

  it("goes by the environment of the process that asks, where none is given", () => {
    expect(whatToDo(true)).toBe("run");
    expect(whatToDo(false)).toBe(inCI(process.env) ? "fail" : "skip");
  });
});
