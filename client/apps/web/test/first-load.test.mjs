// @vitest-environment node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { endpoints } from "@cadenza/app-transport/api";
import { laterEndpoints } from "@cadenza/app-transport/laterApi";
import { build } from "vite";
import { beforeAll, describe, expect, it } from "vitest";
import config from "../vite.config.ts";

/** The names in the first argument of each call() and send() of a file. */
function callsOf(id) {
  const source = readFileSync(id, "utf8").replace(/^\s*(\/\/|\/?\*).*$/gm, "");
  const first = [...source.matchAll(/\b(?:call|send)\(([^,()]*)/g)].map((m) => m[1]);
  return first.flatMap((arg) => [...arg.matchAll(/"([a-z-]+)"/g)].map((m) => m[1]));
}

describe("the first load", () => {
  let startup = [];
  let later = [];

  beforeAll(async () => {
    const { plugins, css, build: options } = config;
    const root = fileURLToPath(new URL("..", import.meta.url));
    const { output } = await build({ configFile: false, logLevel: "silent", root, plugins, css, build: { ...options, write: false } });
    const html = String(output.find((f) => f.fileName === "index.html").source);
    startup = output.filter((f) => f.type === "chunk" && html.includes(f.fileName));
    later = output.filter((f) => f.type === "chunk" && !startup.includes(f));
  }, 120_000);

  it("has the app's code in one file", () => {
    const own = startup.filter((c) => Object.keys(c.modules).some((id) => id.startsWith("/")));
    expect(own.map((c) => c.name)).toHaveLength(1);
  });

  it("loads live updates at sign-in, not with the library code", () => {
    const parts = ["/sync/SyncEngine.ts", "/sync/savedCopy.ts", "/app/live.ts"];
    const used = (c) => parts.filter((file) => Object.keys(c.modules).some((id) => id.endsWith(file)));
    expect(startup.flatMap(used)).toEqual([]);
    expect(later.map(used).filter((files) => files.length)).toEqual([parts]);
  });

  it("leaves out the licences, which have a chunk of their own", () => {
    const has = (c) => c.code.includes("Third-party software and fonts in Cadenza");
    expect(startup.filter(has)).toEqual([]);
    expect(later.filter(has).map((c) => c.name)).toEqual(["LicencesPage"]);
  });

  it("leaves out the colours and fonts of every style, which the stylesheet has", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0));
    const tokens = used.map(([id]) => id.split("/tokens/src/")[1]).filter(Boolean);
    expect(tokens).toContain("ids.ts");
    for (const table of ["schemes.ts", "styles.ts", "fonts.ts", "fallbacks.ts"]) expect(tokens).not.toContain(table);
  });

  it("leaves out what only other servers and later screens need", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0)).map(([id]) => id);
    const has = (file) => used.some((id) => id.endsWith(file));
    // What the first load has, so a renamed folder can't make the rest of this pass.
    for (const file of ["/features/sources/sources.ts", "/strings/src/screens/library.ts", "/app-state/src/sharing/theirRow.ts"])
      expect(has(file), file).toBe(true);
    const later = [
      "/features/sources/registry.ts",
      "/features/sources/owedSignOuts.ts",
      "/features/sources/reachSource.ts",
      "/features/sources/refuseAddress.ts",
      "/features/sources/sourceModel.ts",
      "/app-state/src/sources/sources.ts",
      "/app-state/src/sources/url.ts",
      "/app-state/src/sources/linkPlaces.ts",
      "/app-transport/src/download.ts",
      "/app-transport/src/sync/unansweredReads.ts",
      "/app-state/src/sources/sourceTokens.ts",
      "/app-state/src/signin/appSignIn.ts",
      "/app-state/src/library/filterWords.ts",
      "/app-state/src/recent/listWords.ts",
      "/app-state/src/sharing/wording.ts",
      "/src/app/keptNotes.ts",
      "/src/app/unsentStore.ts",
      "/features/library/ClosedNoteRow.tsx",
      "/src/app/rowKeys.ts",
      ...["onboarding", "names", "noteEditor", "sharing", "accountEmail", "settings", "people", "sources", "notifications"].map(
        (screen) => `/strings/src/screens/${screen}.ts`,
      ),
    ];
    expect(later.filter(has)).toEqual([]);
  });

  it("has the address of every call it makes, and of no other: the rest comes beside the first later file", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0)).map(([id]) => id);
    const made = new Set(used.filter((id) => /\/client\/.*\/src\/.*\.tsx?$/.test(id)).flatMap(callsOf));
    // A call missing in the first table (cmd/cadenza-gen, startCalls) would fail in every browser.
    expect([...made].filter((name) => name in laterEndpoints)).toEqual([]);
    expect(Object.keys(endpoints).filter((name) => !made.has(name))).toEqual([]);
  });

  it("leaves out what only later screens call, draw or say", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0)).map(([id]) => id);
    const later = [
      "/app-transport/src/api.later.gen.ts",
      "/app-state/src/artifact/access.ts",
      "/app-state/src/exactFormat.ts",
      "/app-state/src/library/filterOptions.ts",
      "/app-state/src/library/searchWords.ts",
      "/app-state/src/recent/opened.ts",
      "/app-state/src/whenServerSays.ts",
      "/strings/src/screens/libraryLater.ts",
      "/ui-web/src/Icon.tsx",
      "/ui-web/src/focus.ts",
      "/features/sources/pictures.ts",
    ];
    expect(later.filter((file) => used.some((id) => id.endsWith(file)))).toEqual([]);
  });
});
