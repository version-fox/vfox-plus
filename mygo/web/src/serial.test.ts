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
import { inOrder } from "./serial";

// A job that ends when the test says so, and notes when it started and ended.
function job(log: string[], name: string) {
  let end!: (value: string) => void;
  let fail!: (error: Error) => void;
  const run = () =>
    new Promise<string>((resolve, reject) => {
      log.push("start " + name);
      end = (value) => {
        log.push("end " + name);
        resolve(value);
      };
      fail = (error) => {
        log.push("fail " + name);
        reject(error);
      };
    });
  return { run, end: (value = name) => end(value), fail: (message = "no") => fail(new Error(message)) };
}

const settle = () => new Promise((resolve) => setTimeout(resolve, 0));

describe("jobs of one line", () => {
  it("start one after the other, in the order that they were given, and answer what they answer", async () => {
    const log: string[] = [];
    const [a, b, c] = ["a", "b", "c"].map((name) => job(log, name));
    const answers = [inOrder("line", a.run), inOrder("line", b.run), inOrder("line", c.run)];
    await settle();
    expect(log).toEqual(["start a"]);
    a.end();
    await settle();
    expect(log).toEqual(["start a", "end a", "start b"]);
    b.end();
    await settle();
    c.end();
    expect(await Promise.all(answers)).toEqual(["a", "b", "c"]);
    expect(log).toEqual(["start a", "end a", "start b", "end b", "start c", "end c"]);
  });

  it("wait for a job that failed, which does not stop them, and its failure is its own caller's", async () => {
    const log: string[] = [];
    const [a, b] = ["a", "b"].map((name) => job(log, name));
    const first = inOrder("line", a.run);
    const second = inOrder("line", b.run);
    const failed = expect(first).rejects.toThrow("broken");
    await settle();
    a.fail("broken");
    await failed;
    await settle();
    expect(log).toEqual(["start a", "fail a", "start b"]);
    b.end();
    await expect(second).resolves.toBe("b");
  });

  it("start at once where nothing is before them, also after the line was busy", async () => {
    const log: string[] = [];
    const a = job(log, "a");
    const answer = inOrder("line", a.run);
    await settle();
    a.end();
    await answer;
    await settle();
    const b = job(log, "b");
    void inOrder("line", b.run);
    await settle();
    expect(log).toEqual(["start a", "end a", "start b"]);
    b.end();
  });
});

describe("jobs of lines of their own", () => {
  it("do not wait for each other", async () => {
    const log: string[] = [];
    const [a, b] = ["a", "b"].map((name) => job(log, name));
    void inOrder("one", a.run);
    void inOrder("another", b.run);
    await settle();
    expect(log).toEqual(["start a", "start b"]);
    a.end();
    b.end();
  });
});
