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
import { MAX_PORT, MIN_PORT, portOf, validAddress } from "./checks";

describe("a port", () => {
  it("is a whole number that other devices may connect to", () => {
    expect([MIN_PORT, MAX_PORT]).toEqual([1024, 65535]);
    expect(["1024", "8369", " 8369 ", "65535", "08369"].map(portOf)).toEqual([1024, 8369, 8369, 65535, 8369]);
  });

  it("is none that the system keeps, or that does not exist, or that is no number", () => {
    for (const text of ["", " ", "0", "80", "443", "1023", "65536", "99999999999", "-8369", "8369.5", "1e4", "0x2000", "8 369", "port", "８３６９"]) {
      expect(portOf(text), text).toBeNull();
    }
  });
});

describe("an address of a variable", () => {
  it("starts with http:// or https:// and names a host", () => {
    for (const text of ["https://npmmirror.com/mirrors/node", "http://localhost:8080", "HTTPS://Mirror.Example/x?y=1#z", "http://192.168.1.2/", "http://[::1]:9000/"]) {
      expect(validAddress(text), text).toBe(true);
    }
  });

  it("is not one without its scheme, that names no host, or that has a space", () => {
    for (const text of ["", "npmmirror.com/mirrors/node", "//npmmirror.com", "ftp://mirror.example", "file:///tmp/x", "/usr/local/node", "C:\\node", "https://", "https:///x", "http:/mirror.example",
      "https://mirror .example", "https://mirror.example/a b", " https://mirror.example", "https://mirror.example\n", "https://[bad"]) {
      expect(validAddress(text), JSON.stringify(text)).toBe(false);
    }
  });
});
