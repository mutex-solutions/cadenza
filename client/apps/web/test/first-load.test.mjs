// @vitest-environment node
import { readFileSync } from "node:fs";
import { fileURLToPath } from "node:url";
import { endpoints } from "@cadenza/app-transport/api";
import { laterEndpoints } from "@cadenza/app-transport/laterApi";
import { build } from "vite";
import { beforeAll, describe, expect, it } from "vitest";
import { smallStart } from "../scripts/small-start.mjs";
import { JOINED } from "../scripts/joined-files.mjs";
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

  it("leaves few files for the first tap on a row: a browser asks for six at a time", () => {
    const named = (name) => later.find((c) => c.name === name);
    const files = (names) => {
      const all = new Set();
      const add = (c) => {
        if (!c || startup.includes(c) || all.has(c.fileName)) return;
        all.add(c.fileName);
        c.imports.forEach((file) => add(later.find((l) => l.fileName === file)));
      };
      for (const name of names) {
        expect(named(name), name).toBeTruthy();
        add(named(name));
      }
      return all;
    };
    const rows = files(["afterStart", "lateKeys", "live", "LibraryMenuItems", "AddMenuItems"]);
    expect(rows.size).toBeLessThanOrEqual(12);
    const page = [...files(["ArtifactPage"])].filter((file) => !rows.has(file));
    expect(page.length, page.join("\n")).toBeLessThanOrEqual(12);
  });

  it("joins only files that are still there", () => {
    const ids = later.flatMap((c) => Object.keys(c.modules));
    for (const [name, folders] of Object.entries(JOINED)) {
      const listed = Object.entries(folders).flatMap(([folder, files]) => files.map((file) => `/client/${folder}/${file}`));
      expect(listed.filter((file) => !ids.some((id) => id.endsWith(file)))).toEqual([]);
      expect(later.filter((c) => c.name === name)).toHaveLength(1);
    }
  });

  it("has no later files that load each other in a circle: the app would not start", () => {
    const needs = Object.fromEntries(later.map((c) => [c.fileName, c.imports]));
    const reaches = (from) => {
      const all = new Set();
      const add = (file) => needs[file]?.forEach((next) => !all.has(next) && add(all.add(next) && next));
      add(from);
      return all;
    };
    expect(later.filter((c) => !c.name.startsWith("drawing") && reaches(c.fileName).has(c.fileName)).map((c) => c.name)).toEqual([]);
  });

  it("has the app's code in one file", () => {
    const own = startup.filter((c) => Object.keys(c.modules).some((id) => id.startsWith("/")));
    expect(own.map((c) => c.name)).toHaveLength(1);
  });

  it("loads live updates at sign-in, not with the library code", () => {
    const parts = ["/sync/SyncEngine.ts", "/sync/savedCopy.ts", "/app/live.ts", "/app/heard.ts"];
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
      ...["KeySettings.tsx", "KeysInUse.tsx", "LibraryKeys.tsx", "pinStore.ts"].map((file) => `/features/keys/${file}`),
      ...["card.ts", "receipt.ts", "requests.ts"].map((file) => `/app-state/src/keys/${file}`),
      "/strings/src/screens/agentKeys.ts",
      ...["onboarding", "names", "noteEditor", "sharing", "accountEmail", "settings", "people", "sources", "notifications"].map(
        (screen) => `/strings/src/screens/${screen}.ts`,
      ),
    ];
    expect(later.filter(has)).toEqual([]);
  });

  it("chooses a signed-out screen in the sign-in file", () => {
    const setup = (c) => c.code.includes("setup_token_needed");
    expect(startup.some(setup)).toBe(false);
    expect(later.some(setup)).toBe(true);
  });

  it("keeps the New button counts and helpers for later screens with their callers", () => {
    const files = ["/library/news.ts", "/sayWhy.ts", "/titleWords.ts"];
    const used = (c) => files.filter((f) => Object.keys(c.modules).some((id) => id.endsWith(f)));
    expect(startup.flatMap(used)).toEqual([]);
    expect(later.flatMap(used).sort()).toEqual(files);
  });

  it("has the address of every call it makes, and of no other: the rest comes beside the first later file", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0)).map(([id]) => id);
    const made = new Set(used.filter((id) => /\/client\/.*\/src\/.*\.tsx?$/.test(id)).flatMap(callsOf));
    // A call missing in the first table (cmd/cadenza-gen, startCalls) would fail in every browser.
    expect([...made].filter((name) => name in laterEndpoints)).toEqual([]);
    expect(Object.keys(endpoints).filter((name) => !made.has(name))).toEqual([]);
  });

  it("asks for no artifact's data: what reads every digit of its numbers comes with the later calls", () => {
    const ids = (c) => Object.entries(c.modules).flatMap(([id, m]) => (m.renderedLength > 0 ? [id] : []));
    const holds = (file) => later.filter((c) => ids(c).some((id) => id.endsWith(file))).map((c) => c.name);
    expect(holds("/app-transport/src/exactNumbers.ts")).toEqual(["afterStart"]);
    expect(holds("/src/app/laterCalls.ts")).toEqual(["afterStart"]);
    const sources = startup.flatMap(ids).filter((id) => /\/client\/.*\/src\/.*\.tsx?$/.test(id));
    const asks = sources.flatMap((id) => readFileSync(id, "utf8").match(/call\("thread-view".*/g) ?? []);
    expect(asks.length).toBeGreaterThan(0);
    // Only the heading, which holds none.
    expect(asks.filter((ask) => !ask.includes('query: { view: "summary" }'))).toEqual([]);
  });

  it("leaves out what only later screens call, draw or say", () => {
    const used = startup.flatMap((c) => Object.entries(c.modules).filter(([, m]) => m.renderedLength > 0)).map(([id]) => id);
    const later = [
      "/app-transport/src/api.later.gen.ts",
      "/app-transport/src/fileNames.ts",
      "/app-state/src/artifact/access.ts",
      "/app-state/src/exactFormat.ts",
      "/app-state/src/library/filterOptions.ts",
      "/app-state/src/library/searchWords.ts",
      "/app-state/src/recent/opened.ts",
      "/app-state/src/retry.ts",
      "/app-state/src/whenServerSays.ts",
      "/strings/src/screens/libraryLater.ts",
      "/ui-web/src/Icon.tsx",
      "/ui-web/src/focus.ts",
      "/features/sources/pictures.ts",
    ];
    expect(later.filter((file) => used.some((id) => id.endsWith(file)))).toEqual([]);
  });
});

it("shortens only the entry and leaves the later import for Vite to preload", async () => {
  const code = 'const longNameForTheAddress = "./later.js"; export const open = () => import(longNameForTheAddress);';
  const { renderChunk } = smallStart();
  expect(await renderChunk(code, { isEntry: false })).toBeUndefined();
  const shorter = await renderChunk(code, { isEntry: true });
  expect(shorter).not.toContain("longNameForTheAddress");
  expect(shorter).toContain('import("./later.js")');
});
