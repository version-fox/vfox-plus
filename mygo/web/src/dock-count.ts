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

// A number of the dock that rolls as it changes (mygo/ui/pages/dock.go: the counts of the line under the title are kit.Counter). It is the counter of
// motion.ts, bound to an element as a directive of lit-html, which is where a template draws it; the counter keeps one for each element that the page
// keeps, so that a number that stays and changes rolls from the one that it was, and an element that is new shows its number at once.

import { noChange } from "lit-html";
import { Directive, directive, PartType, type ElementPart, type PartInfo } from "lit-html/directive.js";
import { count } from "./motion";

class Counted extends Directive {
  constructor(info: PartInfo) {
    super(info);
    if (info.type !== PartType.ELEMENT) throw new Error("counted() belongs on an element: <span ${counted(text)}></span>");
  }

  render(_text: string): unknown {
    return noChange;
  }

  override update(part: ElementPart, [text]: [string]): unknown {
    count(part.element as HTMLElement, text);
    return noChange;
  }
}

/**
 * Shows `text` in the element that it is bound to, rolled from the text that the element showed: the places that change roll, and the others stay where
 * they are. The element holds nothing else, and a person who asks for less motion sees the number change at once.
 *
 *     <span class="dockcount" ${counted(String(queued))}></span>
 */
export const counted = directive(Counted);
