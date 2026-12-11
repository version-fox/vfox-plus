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

// Requests that go one after the other. The notices of an environment are read and marked by requests that must not overtake one
// another: an answer to a read that was asked before a mark would say what the notices were before it, and the page would show
// them as they were (notices-actions.ts).

// The last job of each line, which the next job of the line waits for.
const tails = new Map<string, Promise<unknown>>();

/**
 * Runs `job` once every job that was given before it, for the same `line`, has ended, whether well or not, and answers what it
 * answers. Jobs of another line do not wait for it.
 */
export function inOrder<T>(line: string, job: () => Promise<T>): Promise<T> {
  const before = tails.get(line) ?? Promise.resolve();
  const run = before.then(() => job());
  // What follows waits for the end of this one and not for its failure, which only the caller of the job has to deal with.
  const tail = run.then(
    () => {},
    () => {},
  );
  tails.set(line, tail);
  void tail.then(() => {
    // The line is free again once nothing was given after this job.
    if (tails.get(line) === tail) tails.delete(line);
  });
  return run;
}
