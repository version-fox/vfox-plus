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

// The one script of the pages of the gateway, which is why the policy of the pages has a nonce for scripts: it shows the buttons
// that copy a fingerprint or a link, which the pages carry hidden. Without it the pages work all the same: a click on the
// text selects it whole (user-select: all), and the forms of a page post without it.
(function () {
  "use strict";
  var buttons = document.querySelectorAll("button[data-copy]");
  var pending = new WeakMap();

  // copy puts text on the clipboard: the asynchronous API where the page may use it, and the selection of a field otherwise.
  function copy(text) {
    if (navigator.clipboard && window.isSecureContext) {
      return navigator.clipboard.writeText(text);
    }
    return new Promise(function (resolve, reject) {
      var field = document.createElement("textarea");
      field.className = "offscreen";
      field.value = text;
      field.setAttribute("readonly", "");
      document.body.appendChild(field);
      field.select();
      var done = false;
      try {
        done = document.execCommand("copy");
      } catch (error) {
        done = false;
      }
      field.remove();
      if (done) {
        resolve();
      } else {
        reject(new Error("copy"));
      }
    });
  }

  // say marks the button as done for a moment, and tells a screen reader, which the change of an icon does not.
  function say(button, copied) {
    var status = button.parentNode.querySelector("[data-status]");
    var icon = button.querySelector("use");
    if (copied) {
      button.setAttribute("data-copied", "");
      icon.setAttribute("href", "#i-check");
      status.textContent = button.getAttribute("data-done");
    } else {
      button.removeAttribute("data-copied");
      icon.setAttribute("href", "#i-content-copy");
      status.textContent = "";
    }
  }

  buttons.forEach(function (button) {
    button.hidden = false;
    button.addEventListener("click", function () {
      copy(button.getAttribute("data-copy")).then(function () {
        say(button, true);
        window.clearTimeout(pending.get(button));
        pending.set(button, window.setTimeout(function () { say(button, false); }, 2000));
      }, function () {
        // Nothing was copied, and the text is selected for the person to copy it by hand.
        var code = button.parentNode.querySelector("code");
        if (code) {
          window.getSelection().selectAllChildren(code);
        }
      });
    });
  });
}());
