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

// What the tests read of the markup that a template draws: the words between its tags (textBetweenTags). It takes the tags out in one scan
// and never by a pattern: a pattern that is replaced once leaves what the rest of the text makes of what it took out, which CodeQL reports
// for each such replacement (incomplete multi-character sanitization), and the tests that read the words of a page are many.

import { describe, expect, it } from "vitest";
import { textBetweenTags } from "./fake-page";

describe("the words between the tags of a piece of markup", () => {
  it("are what is left of it without its tags, with whatever the tags held", () => {
    expect(textBetweenTags('<div class="a" data-x=1>Hello <b>there</b></div>')).toBe("Hello there");
    expect(textBetweenTags("<svg><use href=#i-check-circle></use></svg>")).toBe("");
    expect(textBetweenTags("<h2>No notices</h2>")).toBe("No notices");
    expect(textBetweenTags("no tag at all")).toBe("no tag at all");
    expect(textBetweenTags("")).toBe("");
  });

  it("keep the text of every part, in order, around the tags that a template binds between", () => {
    expect(textBetweenTags("<p>3 <vfox-count n=3></vfox-count> versions, <i>2</i> queued</p>")).toBe("3  versions, 2 queued");
    expect(textBetweenTags("<ul><li>a</li><li>b</li></ul>")).toBe("ab");
  });

  it("take a tag from its `<` to the next `>`, as a pattern of the same words does, and leave a `<` that no `>` follows", () => {
    expect(textBetweenTags("1 < 2")).toBe("1 < 2");
    expect(textBetweenTags("a <b> c < d")).toBe("a  c < d");
    expect(textBetweenTags("<a title=x>y")).toBe("y");
    expect(textBetweenTags("x</a")).toBe("x</a");
    expect(textBetweenTags("<<a>b")).toBe("b");
  });

  it("leave no tag in what they say, whatever the tags around it were made of", () => {
    // A `<` stays only where no `>` follows it, which is what a tag needs to be one: what a removal joins is never a tag.
    expect(textBetweenTags("a<b>c<d>e")).toBe("ace");
    for (const markup of ["<scr<b>ipt>alert(1)", "<<script>script>alert(1)", "<<a>script>x</<b>script>", "<scr<!-- -->ipt>", "< <> >", "<<<>>>", "a<b<c>d>e"]) {
      const words = textBetweenTags(markup);
      const open = words.indexOf("<");
      expect(open < 0 || words.indexOf(">", open) < 0, `${markup} became ${words}`).toBe(true);
    }
  });
});
