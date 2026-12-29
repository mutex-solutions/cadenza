// Drive the real lazy route, including its old-server gate.
import { Suspense } from "react";
import { act, cleanup, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, expect, it, vi } from "vitest";
import { heardFeatures } from "@cadenza/app-state";
import { notesStartPref } from "../../app/notePrefs.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { BlockButton } from "../../app/BlockButton.tsx";
import { matchRoute } from "../../app/registry.ts";
import { navigate } from "../../app/router.tsx";
import { ROUTES } from "../../app/routes.ts";

// Every card is on the screen at once, unless a test says which are.
let onScreen = (_: Element) => true;
beforeEach(() => {
  onScreen = () => true;
  vi.stubGlobal(
    "IntersectionObserver",
    class {
      constructor(private readonly tell: (entries: { target: Element; isIntersecting: boolean }[]) => void) {}
      observe(target: Element) {
        this.tell([{ target, isIntersecting: onScreen(target) }]);
      }
      unobserve() {}
      disconnect() {}
    },
  );
});
const week = {
  kind: "block",
  name: "weekly-numbers",
  source: "agent",
  group: "yours",
  version: 1,
  waiting_version: 2,
  html: "<b>Sample</b>",
  use_for: "Last week",
};
const plan = { kind: "template", name: "plan", source: "builtin", group: "decisions", version: 1, use_for: "Choose what to do" };
function show(path = "", recent = [week], enabled = true, extra: Parameters<typeof makeServices>[0] = {}) {
  const { services, f } = makeServices({ "GET /api/v1/catalog": () => ({ body: { recent, items: [week, plan] } }), ...extra });
  heardFeatures(services.client, enabled ? ["templates"] : []);
  const match = matchRoute(ROUTES, "/templates" + path);
  expect(match?.route.name).toBe("templates");
  const Screen = match!.route.component;
  renderWith(
    <Suspense>
      <Screen params={match!.params} />
    </Suspense>,
    services,
  );
  return { ...f, toaster: services.toaster };
}
it("shows only recent samples, without scripts", async () => {
  show();
  expect(await screen.findByText("Weekly numbers")).toBeTruthy();
  expect(screen.queryByText("Plan")).toBeNull();
  expect(screen.getByText("Version 2 is ready")).toBeTruthy();
  await waitFor(() => expect(document.querySelector("iframe")?.getAttribute("sandbox")).toBe(""));
});
it("offers Browse even without history", async () => {
  show("", []);
  expect(await screen.findByText("Nothing used yet")).toBeTruthy();
  expect(screen.getByText("Browse all")).toBeTruthy();
});
it("says of a deleted block that it was added again", async () => {
  show("", [{ ...week, missing: week.name } as typeof week]);
  expect(await screen.findByText("Deleted, and added again")).toBeTruthy();
  expect(screen.queryByText("weekly-numbers is missing")).toBeNull();
});
it("counts yours only when there are some", async () => {
  show();
  expect((await screen.findByText(/^Browse all \d/)).textContent).toBe("Browse all 1 built in and 1 of yours →");
});
it("says nothing of yours in a new account", async () => {
  show("", [], true, { "GET /api/v1/catalog": () => ({ body: { recent: [], items: [plan] } }) });
  expect((await screen.findByText(/^Browse all \d/)).textContent).toBe("Browse all 1 built in →");
});
it("filters groups and searches descriptions locally", async () => {
  const f = show("/browse");
  const search = await screen.findByRole("searchbox");
  fireEvent.change(search, { target: { value: "choose" } });
  expect(screen.queryByText("Weekly numbers")).toBeNull();
  expect(screen.getByText("Plan")).toBeTruthy();
  expect(screen.getByText("Choose what to do")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Blocks" }));
  expect(screen.getByText("No matches")).toBeTruthy();
  expect(f.calls).toHaveLength(1);
});
it("lists a built-in template under its group and only blocks under Blocks", async () => {
  const report = { ...plan, name: "report", group: "reports" };
  const table = { ...plan, kind: "block", name: "table", group: "numbers" };
  show("/browse", [], true, { "GET /api/v1/catalog": () => ({ body: { recent: [], items: [report, table] } }) });
  await screen.findByRole("searchbox");
  const listed = [...document.querySelectorAll("section > h2")].map((h) => [
    h.firstChild?.textContent,
    ...[...h.parentElement!.querySelectorAll(".n")].map((n) => n.textContent),
  ]);
  expect(listed).toEqual([
    ["Built in · for reports", "Report"],
    ["Built in · blocks", "Table"],
  ]);
});
it("does not ask older servers for a catalog", async () => {
  const f = show("", [], false);
  expect(await screen.findByText("Templates need a newer server.")).toBeTruthy();
  expect(f.calls).toHaveLength(0);
});
const noConnection = () => {
  throw new TypeError("Failed to fetch");
};
const cantReach = "Can't reach the Cadenza server. Check your connection.";
/** The screen on a server that hasn't said yet what it can do. */
function showUnheard(version: () => { body: unknown } | Promise<{ body: unknown }>) {
  const { services } = makeServices({
    "GET /api/v1/catalog": () => ({ body: { recent: [week], items: [week] } }),
    "GET /api/v1/version": version,
  });
  const match = matchRoute(ROUTES, "/templates")!;
  const Screen = match.route.component;
  renderWith(
    <Suspense>
      <Screen params={match.params} />
    </Suspense>,
    services,
  );
}
it("says without a connection that the server can't be reached, not that it is old, and opens once it is back", async () => {
  let down = true;
  showUnheard(() => (down ? noConnection() : { body: { server: "0.3.15", features: ["templates"] } }));
  expect((await screen.findByText(/Can't reach|newer server/)).textContent).toContain(cantReach);
  down = false;
  fireEvent(window, new Event("online"));
  expect(await screen.findByText("Weekly numbers")).toBeTruthy();
});
it("says that the server is old only once it has said what it can do", async () => {
  let answer = () => {};
  const wait = new Promise<void>((r) => (answer = r));
  showUnheard(() => wait.then(() => ({ body: { server: "0.3.1" } })));
  expect((await screen.findByText(/Loading|newer server/)).textContent).toBe("Loading…");
  answer();
  expect(await screen.findByText("Templates need a newer server.")).toBeTruthy();
});
it.each(["hoà nhập", "hòa nhập", "hoa nhap", "HOÀ", "báo cáo", "cáo tuần"])(
  "finds %s in Browse however its accents are typed",
  async (q) => {
    const report = { ...week, name: "bao-cao", use_for: "Báo cáo tuần, hòa nhập" };
    show("/browse", [], true, { "GET /api/v1/catalog": () => ({ body: { recent: [], items: [report, plan] } }) });
    for (const form of ["NFC", "NFD"]) {
      fireEvent.change(await screen.findByRole("searchbox"), { target: { value: q.normalize(form) } });
      expect(screen.queryByText("No matches"), form).toBeNull();
      expect(screen.queryByText("Plan"), form).toBeNull();
    }
  },
);

const definition = {
  fields: [
    { name: "title", type: "text", required: true },
    { name: "week_of", type: "date" },
    { name: "numbers", type: "list", fields: [{ name: "value", type: "number" }] },
    { name: "status", type: "choice", choices: ["On track", "Behind"] },
    { name: "photo", type: "picture" },
  ],
  sample: { title: "Old title" },
};
const item = { entry: week, definition, versions: [], used_in: [] };
const details = { "GET /api/v1/catalog/block/weekly-numbers": () => ({ body: item }) };
it("starts empty and creates with the typed list, not the sample", async () => {
  const f = show("/new/block/weekly-numbers", [], true, {
    ...details,
    "POST /api/v1/artifacts/pages": () => ({ body: { artifact_id: "t_week" } }),
  });
  const title = await screen.findByRole<HTMLInputElement>("textbox", { name: "Title" }, { timeout: 1800 });
  expect(title.value).toBe("");
  const create = screen.getByText("Create") as HTMLButtonElement;
  expect(create.disabled).toBe(true);
  fireEvent.change(title, { target: { value: "Now" } });
  fireEvent.click(screen.getByText("+ Add a number"));
  fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "0" } });
  fireEvent.click(create);
  await waitFor(() => expect(f.calls.at(-1)?.body).toMatchObject({ template: week.name, data: { title: "Now", numbers: [{ value: 0 }] } }));
});
it.each(["owner", "level"] as const)("says that only you can see the page, and makes it so, with New notes on %s", async (start) => {
  notesStartPref.set(start);
  try {
    const f = show("/new/block/weekly-numbers", [], true, {
      ...details,
      "POST /api/v1/artifacts/pages": () => ({ body: { artifact_id: "t_week" } }),
    });
    fireEvent.change(await screen.findByRole("textbox", { name: "Title" }, { timeout: 1800 }), { target: { value: "Now" } });
    expect(screen.getByText(/Only you can see it\./)).toBeTruthy();
    fireEvent.click(screen.getByText("+ Add a number"));
    fireEvent.change(screen.getByRole("spinbutton"), { target: { value: "0" } });
    fireEvent.click(screen.getByText("Create"));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/pages")).toHaveLength(1));
    expect(f.of("POST", "/api/v1/artifacts/pages")[0]?.body).toMatchObject({ rule: "owner", hidden: true });
  } finally {
    notesStartPref.set("owner");
  }
});
it("switches to the Page tab and previews without creating", async () => {
  const f = show("/new/block/weekly-numbers", [], true, {
    ...details,
    "POST /api/v1/pages/preview": () => ({ body: { view: { slots: [{ name: "preview", block: "text", value: "Preview result" }] } } }),
  });
  const page = await screen.findByRole("tab", { name: "Page" }, { timeout: 1800 });
  // The fields load after the page around them.
  fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), { target: { value: "Report" } });
  fireEvent.click(page);
  expect(page.getAttribute("aria-selected")).toBe("true");
  expect(await screen.findByText("Preview result")).toBeTruthy();
  expect(f.calls.at(-1)?.body).toEqual({ template: week.name, data: { title: "Report" } });
});
it("says without a connection that the page can't be drawn, not that it may have been made, and draws it once back", async () => {
  let down = true;
  show("/new/block/weekly-numbers", [], true, {
    ...details,
    "POST /api/v1/pages/preview": () =>
      down ? noConnection() : { body: { view: { slots: [{ name: "preview", block: "text", value: "Preview result" }] } } },
  });
  fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), { target: { value: "Report" } });
  expect((await screen.findByRole("alert")).textContent).toBe(cantReach);
  down = false;
  fireEvent(window, new Event("online"));
  expect(await screen.findByText("Preview result")).toBeTruthy();
  expect(screen.queryByRole("alert")).toBeNull();
});
const forAgents = 'Slot "value" needs field "file". Pass {"file": {"sha256": "<hex>", "size": <bytes>}}';
const refused = { status: 400, body: { error: { kind: "invalid", message: forAgents, fix: "pass the file" } } };
it("never shows what the server tells agents, beside the form or after Create", async () => {
  show("/new/block/weekly-numbers", [], true, {
    ...details,
    "POST /api/v1/pages/preview": () => refused,
    "POST /api/v1/pages": () => refused,
  });
  fireEvent.change(await screen.findByRole("textbox", { name: "Title" }), { target: { value: "Report" } });
  const plain = "This page can't be shown yet. Check what you filled in.";
  expect((await screen.findByRole("alert")).textContent).toBe(plain);
  fireEvent.click(screen.getByRole("button", { name: "Create" }));
  await waitFor(() => expect(screen.getAllByRole("alert").map((a) => a.textContent)).toEqual([plain, plain]));
});
it("asks calmly for the picture when only its description is there", async () => {
  const image = { ...plan, kind: "block", name: "image" };
  const f = show("/new/block/image", [], true, {
    "GET /api/v1/catalog/block/image": () => ({ body: { ...item, entry: image, definition: { name: "image" } } }),
    "POST /api/v1/pages/preview": () => refused,
  });
  fireEvent.change(await screen.findByRole("textbox", { name: "Description" }), { target: { value: "The old town" } });
  expect(await screen.findByText("Add Picture to see the page.")).toBeTruthy();
  fireEvent.change(screen.getByRole("textbox", { name: /^Title/ }), { target: { value: "Hue" } });
  await new Promise((r) => setTimeout(r, 400));
  expect(screen.queryByRole("alert")).toBeNull();
  expect(f.of("POST", "/api/v1/pages/preview")).toHaveLength(0);
  expect((screen.getByRole("button", { name: "Create" }) as HTMLButtonElement).disabled).toBe(true);
});

const waiting = {
  ...item,
  versions: [{ version: 2, definition: { ...definition, name: week.name } }],
  used_in: [{ id: "t_123", title: "Weekly report" }],
};
const versions = {
  "GET /api/v1/catalog/block/weekly-numbers": () => ({ body: waiting }),
  "POST /api/v1/catalog/check": () => ({ body: { entry: { ...week, html: "<b>New sample</b>" } } }),
};
it("shows both samples and accepts exactly the waiting version", async () => {
  const f = show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "POST /api/v1/catalog/block/weekly-numbers/use": () => ({ body: {} }),
  });
  const use = await screen.findByText("Use version 2", {}, { timeout: 1700 });
  expect(screen.getByText("Weekly report").getAttribute("href")).toBe("/a/t_123");
  await waitFor(() => expect(document.querySelectorAll("iframe")).toHaveLength(2));
  fireEvent.click(use);
  await waitFor(() => expect(f.calls.find((c) => c.url.endsWith("/use"))?.body).toEqual({ version: 2 }));
});
it.each([true, undefined])("says when it lists only the newest uses: %s", async (used_in_more) => {
  show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "GET /api/v1/catalog/block/weekly-numbers": () => ({ body: { ...waiting, used_in_more } }),
  });
  await screen.findByText("Weekly report", {}, { timeout: 1700 });
  expect(screen.queryAllByText("Only the 100 used last are listed.")).toHaveLength(used_in_more ? 1 : 0);
});
it("goes back to an earlier version and says what keeps this one", async () => {
  const f = show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: {
        ...waiting,
        entry: { ...week, version: 3, waiting_version: 4 },
        versions: [4, 3, 2, 1].map((version) => ({ version, definition })),
      },
    }),
    "POST /api/v1/catalog/block/weekly-numbers/use": () => ({ body: {} }),
  });
  expect(await screen.findByText("Pages you made keep version 3, and so do templates made with it.", {}, { timeout: 1700 })).toBeTruthy();
  expect(screen.queryByText("Use version 3")).toBeNull();
  fireEvent.click(screen.getByText("Use version 1"));
  await waitFor(() => expect(f.calls.find((c) => c.url.endsWith("/use"))?.body).toEqual({ version: 1 }));
});
it("offers a deleted block that was added again, and nothing else to do with it", async () => {
  const f = show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "GET /api/v1/catalog/block/weekly-numbers": () => ({ body: { ...waiting, entry: { ...week, missing: week.name } } }),
    "POST /api/v1/catalog/block/weekly-numbers/use": () => ({ body: {} }),
  });
  expect(await screen.findByText(/You deleted this block. It was added again/, {}, { timeout: 1700 })).toBeTruthy();
  expect(screen.queryByText("Delete")).toBeNull();
  expect(screen.queryByRole("link", { name: "Use" })).toBeNull();
  fireEvent.click(screen.getByText("Use version 2"));
  await waitFor(() => expect(f.calls.find((c) => c.url.endsWith("/use"))?.body).toEqual({ version: 2 }));
});
it("goes back to Templates once the last of a deleted block is discarded", async () => {
  navigate("/templates/item/block/weekly-numbers");
  show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "GET /api/v1/catalog/block/weekly-numbers": () => ({ body: { ...waiting, entry: { ...week, missing: week.name } } }),
    "POST /api/v1/catalog/block/weekly-numbers/discard": () => ({ body: {} }),
  });
  fireEvent.click(await screen.findByText("Discard", {}, { timeout: 1700 }));
  await waitFor(() => expect(location.pathname).toBe("/templates"));
});
const dayReport = { kind: "template", name: "day-report", source: "agent", group: "yours", version: 1, use_for: "Reports" };
const keeps = {
  "GET /api/v1/catalog/template/day-report": () => ({
    body: {
      entry: dayReport,
      definition: { name: "day-report", slots: [{ name: "card", block: "weekly-numbers", required: true }] },
      versions: [{ version: 1 }],
      used_in: [],
      blocks: [{ name: "weekly-numbers", version: 1, in_use: 2 }],
    },
  }),
};
it("says which block version a template keeps, and saves it again for the newer one", async () => {
  const f = show("/item/template/day-report", [], true, {
    ...keeps,
    "POST /api/v1/catalog": () => ({ body: { name: "day-report", kind: "template" } }),
  });
  expect(await screen.findByText("Uses Weekly numbers version 1. Version 2 is in use now.", {}, { timeout: 1700 })).toBeTruthy();
  fireEvent.click(screen.getByText("Use the newer blocks"));
  await waitFor(() => expect(f.of("POST", "/api/v1/catalog")).toHaveLength(1));
});
it("says in plain words that a template doesn't fit the newer block", async () => {
  show("/item/template/day-report", [], true, {
    ...keeps,
    "POST /api/v1/catalog": () => ({
      status: 400,
      body: { error: { kind: "invalid", message: 'example: fill the required field "who"', fix: "check the fields of weekly-numbers" } },
    }),
  });
  fireEvent.click(await screen.findByText("Use the newer blocks", {}, { timeout: 1700 }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "This template doesn't fit Weekly numbers version 2. Ask an agent to change it.",
  );
});
it("doesn't call the blocks in use newer after going back to an earlier one", async () => {
  const body = keeps["GET /api/v1/catalog/template/day-report"]().body;
  show("/item/template/day-report", [], true, {
    "GET /api/v1/catalog/template/day-report": () => ({ body: { ...body, blocks: [{ name: "weekly-numbers", version: 2, in_use: 1 }] } }),
  });
  expect(await screen.findByText("Uses Weekly numbers version 2. Version 1 is in use now.", {}, { timeout: 1700 })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Use the blocks in use now" })).toBeTruthy();
  expect(screen.queryByText("Use the newer blocks")).toBeNull();
});
it("draws a template's sample with the block version it keeps", async () => {
  const look = (words: string) => ({ ...definition, html: `<p>${words} {{title}}</p>` });
  const template = keeps["GET /api/v1/catalog/template/day-report"]().body;
  show("/item/template/day-report", [], true, {
    "GET /api/v1/catalog/template/day-report": () => ({
      body: { ...template, definition: { ...template.definition, example: { card: { title: "Friday" } } } },
    }),
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: { ...item, definition: look("Newer"), versions: [{ version: 1, definition: look("Older") }] },
    }),
  });
  await waitFor(() => expect(document.querySelector("iframe")?.getAttribute("srcdoc")).toContain("<p>Older Friday</p>"), { timeout: 2000 });
});
it("keeps drawing the first version after two newer ones", async () => {
  const at = (time: string) => ({ ...definition, html: `<p>{{title}} ${time}</p>` });
  const template = keeps["GET /api/v1/catalog/template/day-report"]().body;
  const [first, second, third] = [at("19:30"), at("18:30"), at("20:00")];
  show("/item/template/day-report", [], true, {
    "GET /api/v1/catalog/template/day-report": () => ({
      body: {
        ...template,
        definition: { ...template.definition, example: { card: { title: "Da Nang" } } },
        blocks: [{ name: "weekly-numbers", version: 1, in_use: 3 }],
      },
    }),
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: {
        ...item,
        definition: third,
        versions: [
          { version: 3, definition: third },
          { version: 2, definition: second },
          { version: 1, definition: first },
        ],
      },
    }),
  });
  expect(await screen.findByText("Uses Weekly numbers version 1. Version 3 is in use now.", {}, { timeout: 2000 })).toBeTruthy();
  await waitFor(() => expect(document.querySelector("iframe")?.getAttribute("srcdoc")).toContain("<p>Da Nang 19:30</p>"), {
    timeout: 2000,
  });
});
it("asks for the fields of the block version the template keeps", async () => {
  const f = show("/new/template/day-report", [], true, {
    ...keeps,
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: {
        ...item,
        definition: { fields: [{ name: "who", type: "text" }] },
        versions: [{ version: 1, definition: { fields: [{ name: "day", type: "text" }] } }],
      },
    }),
  });
  expect(await screen.findByLabelText(/^Day/, {}, { timeout: 1800 })).toBeTruthy();
  expect(screen.queryByLabelText(/^Who/)).toBeNull();
  expect(f.calls.some((c) => c.url.endsWith("/block/weekly-numbers?version=1"))).toBe(true);
});
it("offers a copyable request and can discard a proposal", async () => {
  const f = show("/item/block/weekly-numbers", [], true, {
    ...versions,
    "POST /api/v1/catalog/block/weekly-numbers/discard": () => ({ body: {} }),
  });
  fireEvent.click(await screen.findByText("Ask an agent to change it", {}, { timeout: 1700 }));
  fireEvent.change(screen.getByRole("textbox"), { target: { value: "Add a total" } });
  expect(screen.getByText(/Change the block weekly-numbers: Add a total/)).toBeTruthy();
  fireEvent.click(screen.getByText("Discard"));
  await waitFor(() => expect(f.calls.some((c) => c.url.endsWith("/discard"))).toBe(true));
});
it("names a missing block instead of offering to use a broken template", async () => {
  show("/item/template/plan", [], true, {
    "GET /api/v1/catalog/template/plan": () => ({ body: { ...item, entry: { ...plan, missing: "gone-card" } } }),
  });
  expect(await screen.findByText(/gone-card is missing/, {}, { timeout: 1700 })).toBeTruthy();
  expect(screen.queryByRole("link", { name: "Use" })).toBeNull();
});

it("undo restores a deleted block", async () => {
  const f = show("/item/block/weekly-numbers", [], true, {
    ...details,
    "DELETE /api/v1/catalog/block/weekly-numbers": () => ({ body: {} }),
    "POST /api/v1/catalog/block/weekly-numbers/restore": () => ({ body: {} }),
  });
  fireEvent.click(await screen.findByText("Delete", {}, { timeout: 1700 }));
  await waitFor(() => expect(f.toaster.getState()?.undo).toBeTruthy());
  f.toaster.undo();
  await waitFor(() => expect(f.calls.some((c) => c.url.endsWith("/restore"))).toBe(true));
});

it("checks paste before save, shows warnings and sends the chosen name", async () => {
  const f = show("/paste", [], true, {
    "POST /api/v1/catalog/check": () => ({ body: { entry: week, definition, warnings: ["Would not load: example"] } }),
    "POST /api/v1/catalog": () => ({ body: { name: "deals", kind: "block" } }),
  });
  const editor = await screen.findByLabelText("Template", {}, { timeout: 1700 });
  const text = JSON.stringify(definition);
  fireEvent.change(editor, { target: { value: text } });
  expect(await screen.findByText("Would not load: example")).toBeTruthy();
  // The viewer's own script tells how high the sample is, from an origin of its own; the policy after it refuses every other script.
  await waitFor(() => expect(document.querySelector("iframe")?.getAttribute("sandbox")).toBe("allow-scripts"));
  expect(document.querySelector("iframe")?.getAttribute("srcdoc")).toMatch(/default-src 'none'.*<\/script><meta[^>]*script-src 'none'/s);
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "deals" } });
  fireEvent.click(screen.getByText("Save block"));
  await waitFor(() => expect(f.calls.at(-1)?.body).toEqual({ text, name: "deals" }));
});
it("checks a changed name before replacing a block", async () => {
  const f = show("/paste", [], true, {
    "POST /api/v1/catalog/check": (call) => ({
      body: { entry: week, definition, warnings: JSON.stringify(call.body).includes("deals") ? ["Replaces deals"] : [] },
    }),
    "POST /api/v1/catalog": () => ({ body: { name: "deals", kind: "block" } }),
  });
  fireEvent.change(await screen.findByLabelText("Template"), { target: { value: JSON.stringify(definition) } });
  await waitFor(() => expect(f.calls.some((call) => call.url.endsWith("/catalog/check"))).toBe(true));
  fireEvent.change(screen.getByLabelText("Name"), { target: { value: "deals" } });
  fireEvent.click(screen.getByText("Save block"));
  await waitFor(() => expect(f.calls.filter((c) => c.url.includes("/catalog")).length).toBe(2));
  expect(f.calls.at(-1)?.url).toMatch(/catalog\/check$/);
  expect(await screen.findByText("Replaces deals")).toBeTruthy();
  expect(f.calls.some((call) => call.url.endsWith("/catalog"))).toBe(false);
});

it("does not save a refused paste", async () => {
  show("/paste", [], true, { "POST /api/v1/catalog/check": () => ({ body: { problems: ["Check the sample"] } }) });
  fireEvent.change(await screen.findByLabelText("Template", {}, { timeout: 1700 }), { target: { value: "{}" } });
  expect((await screen.findByRole("alert")).textContent).toContain("Check the sample");
  expect(screen.queryByText("Save block")).toBeNull();
});

it("uses server tones and nests a custom slot under its name", async () => {
  const f = show("/new/template/plan", [], true, {
    ...details,
    "GET /api/v1/catalog/template/plan": () => ({
      body: {
        entry: plan,
        definition: {
          slots: [
            { name: "warning", block: "callout" },
            { name: "report", block: "weekly-numbers", required: true },
          ],
        },
      },
    }),
    "POST /api/v1/artifacts/pages": () => ({ body: { artifact_id: "t_plan" } }),
  });
  const tone = await screen.findByRole("combobox", { name: "Tone" });
  expect(Array.from((tone as HTMLSelectElement).options, (o) => o.value)).toEqual(["", "info", "success", "warning", "danger"]);
  fireEvent.change(tone, { target: { value: "warning" } });
  fireEvent.change(screen.getByRole("textbox", { name: "Text" }), { target: { value: "Review" } });
  fireEvent.change(screen.getByRole("textbox", { name: "Title needed" }), { target: { value: "My plan" } });
  fireEvent.change(screen.getByRole("textbox", { name: "Title" }), { target: { value: "This week" } });
  fireEvent.click(screen.getByText("Create"));
  await waitFor(() =>
    expect(f.calls.find((c) => c.url.endsWith("/artifacts/pages"))?.body).toMatchObject({
      title: "My plan",
      rule: "owner",
      hidden: true,
      data: { warning: { tone: "warning", text: "Review" }, report: { title: "This week" } },
    }),
  );
});

it("edits a filled block with the fields it used and leaves additions to the server", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: {
        entry: { ...week, version: 2 },
        definition: { fields: [{ name: "new_name", type: "date" }] },
        versions: [{ version: 1, definition: { fields: [{ name: "old_name", type: "text" }] } }],
      },
    }),
    "POST /api/v1/artifacts/t1/page": () => ({ body: { artifact_id: "t1", post_id: "p2", version: 2 } }),
  });
  heardFeatures(services.client, ["templates"]);
  const block = { name: week.name, version: 1, data: { old_name: "Monday" } };
  const slots = [
    { name: "intro", block: "text", value: { md: "*Hello*", html: "<em>Hello</em>" } },
    { name: "numbers", block: "webpage", value: { file: { block } } },
    { name: "extra", block: "text", value: "Keep", added: true },
  ];
  const post = {
    id: "p1",
    title: "Old page",
    created_at: 1,
    seq: 1,
    attachments: [{ index: 0, template: "weekly-update", data: { slots } }],
  };
  renderWith(
    <Suspense>
      <BlockButton id="t1" post={post} refresh={() => {}} />
    </Suspense>,
    services,
  );
  fireEvent.click(screen.getByText("Edit"));
  fireEvent.click(await screen.findByRole("button", { name: "Edit Numbers" }, { timeout: 1800 }));
  const input = await screen.findByDisplayValue("Monday");
  expect(f.of("GET", "/api/v1/catalog/block/weekly-numbers")[0]?.url).toContain("?version=1");
  fireEvent.change(input, { target: { value: "Tuesday" } });
  fireEvent.click(screen.getByText("Save version"));
  await waitFor(() =>
    expect(f.calls.at(-1)?.body).toEqual({
      save_id: expect.any(String),
      base_version: 1,
      data: { intro: "*Hello*", numbers: { old_name: "Tuesday" } },
    }),
  );
});

const server = (parts: [string, unknown][]) =>
  "<style>body{font:14px system-ui}</style>" +
  parts
    .map(
      ([label, v]) =>
        `<section><b>${label}</b><br>${(typeof v === "string" ? v : JSON.stringify(v, null, 2)).replaceAll('"', "&#34;")}</section>`,
    )
    .join("");
const report = {
  ...plan,
  html: server([
    ["Verdict", { tone: "danger", text: "**2 of 214** tests failed" }],
    ["Counts", [{ label: "Passed", value: 210 }]],
    ["Shots", { file: "./shots/before.png" }],
    ["Notes", "## Method\n- Ran `make test`"],
    ["Numbers", { title: "Week 51", week_of: "2026-12-14", numbers: [{ label: "Revenue", value: "₫412M", change: "+8%" }] }],
  ]),
};
const metrics = {
  kind: "block",
  name: "metrics",
  source: "builtin",
  group: "blocks",
  version: 1,
  html: server([["metrics", [{ label: "p95", value: 1, good: "down" }]]]),
};
const catalog = (items: object[]) => ({ "GET /api/v1/catalog": () => ({ body: { recent: [], items } }) });
const picture = (name: string) => screen.getByText(name).closest(".card")!.querySelector(".sample-card")!;

it("draws a template's card as it looks filled, without field names, JSON or Markdown signs", async () => {
  show("/browse", [], true, catalog([report, metrics]));
  await screen.findByText("Plan");
  await waitFor(() => expect(picture("Key numbers").childElementCount).toBe(1));
  expect(picture("Plan").querySelector("iframe")).toBeNull();
  const text = picture("Plan").textContent!;
  for (const word of ["Verdict", "2 of 214 tests failed", "Passed", "210", "Method", "Ran make test", "Week 51", "Revenue", "₫412M", "+8%"])
    expect(text).toContain(word);
  expect(picture("Plan").querySelector("b")?.textContent).toBe("2 of 214");
  expect(picture("Plan").querySelector("code")?.textContent).toBe("make test");
  expect(text).not.toMatch(/[{}[\]"`]|\*\*|##|tone|danger|week_of|file|\.\/shots/);
  expect(picture("Key numbers").textContent).toContain("12,840");
  expect(picture("Key numbers").textContent).not.toMatch(/[{}"]|good|before/);
});
it("draws nothing before a card is on the screen, and asks for nothing more", async () => {
  onScreen = (el) => el.closest(".card")!.textContent!.includes("Weekly numbers");
  const f = show("/browse", [], true, catalog([week, report]));
  await screen.findByText("Plan");
  await waitFor(() => expect(document.querySelectorAll("iframe")).toHaveLength(1));
  expect(picture("Weekly numbers").querySelector("iframe")).not.toBeNull();
  expect(picture("Plan").childElementCount).toBe(0);
  expect(f.calls).toHaveLength(1);
});
it("fills a template's own block with the template's words in its sample", async () => {
  show("/item/template/plan", [], true, {
    "GET /api/v1/catalog/template/plan": () => ({
      body: {
        ...item,
        entry: report,
        definition: {
          slots: [{ name: "report", label: "Report", block: "weekly-numbers", required: true }],
          example: { report: { title: "<Now>", numbers: [{ value: 7 }] } },
        },
      },
    }),
    "GET /api/v1/catalog/block/weekly-numbers": () => ({
      body: {
        ...item,
        definition: {
          ...definition,
          html: "<h1>{{title}}</h1>{{#numbers}}<i>{{value}}</i>{{/numbers}}{{^status}}none{{/status}}",
          css: "i{color:red}",
        },
      },
    }),
  });
  await waitFor(() =>
    expect(document.querySelector("iframe")?.getAttribute("srcdoc")).toContain(
      "<style>i{color:red}</style><h1>&lt;Now&gt;</h1><i>7</i>none",
    ),
  );
});
it("says what each field takes in plain words", async () => {
  show("/item/block/weekly-numbers", [], true, details);
  const row = (await screen.findByText("Title", {}, { timeout: 1700 })).closest(".row")!;
  expect(row.textContent).toBe("Title Text · needed");
  expect(screen.getByText("Numbers").closest(".row")!.textContent).toBe("Numbers List");
  expect(screen.getByText("Not used yet")).toBeTruthy();
});
it("names a template in words and says when a list is empty", async () => {
  show("/new/template/ui-change", [], true, {
    "GET /api/v1/catalog/template/ui-change": () => ({
      body: { ...item, entry: { ...plan, name: "ui-change" }, definition: { slots: [{ name: "next", block: "links" }] } },
    }),
  });
  expect(await screen.findByText("Nothing yet")).toBeTruthy();
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("New from UI change");
});
it("says an error as a sentence and can try again", async () => {
  let down = true;
  show("/browse", [], true, {
    "GET /api/v1/catalog": () =>
      down
        ? { status: 500, body: { error: { kind: "internal", message: "something went wrong on the server" } } }
        : { body: { recent: [], items: [plan] } },
  });
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toBe("Something went wrong on the server.Try again");
  down = false;
  fireEvent.click(screen.getByRole("button", { name: "Try again" }));
  expect(await screen.findByText("Plan")).toBeTruthy();
});
it("tells somebody who pasted a sentence what to do", async () => {
  show("/paste", [], true, { "POST /api/v1/catalog/check": () => ({ body: { problems: ["paste one JSON object up to 256 KB"] } }) });
  fireEvent.change(await screen.findByLabelText("Template"), { target: { value: "Here is your template" } });
  expect((await screen.findByRole("alert")).textContent).toBe("This isn't a template. Paste all of its text (up to 256 KB).");
});
it("has a pasted text of exactly 256 KB checked, and none that is a byte longer", async () => {
  const f = show("/paste", [], true, { "POST /api/v1/catalog/check": () => ({ body: { problems: ["no template"] } }) });
  const field = await screen.findByLabelText("Template");
  const checked = () => f.calls.filter((c) => c.url.endsWith("/catalog/check")).map((c) => (c.body as { text: string }).text.length);
  vi.useFakeTimers();
  try {
    for (const length of [262144, 262145]) {
      fireEvent.change(field, { target: { value: "x".repeat(length) } });
      await act(() => vi.advanceTimersByTimeAsync(1000));
    }
    expect(checked()).toEqual([262144]);
    expect(screen.getByText("Paste up to 256 KB.")).toBeTruthy();
  } finally {
    vi.useRealTimers();
  }
});
it("proposes a readable name and saves one the server takes", async () => {
  const f = show("/paste", [], true, {
    "POST /api/v1/catalog/check": () => ({ body: { entry: week, definition } }),
    "POST /api/v1/catalog": () => ({ body: { name: "bao-gia-dau-tuan", kind: "block" } }),
  });
  fireEvent.change(await screen.findByLabelText("Template"), { target: { value: JSON.stringify(definition) } });
  const name = await screen.findByLabelText<HTMLInputElement>("Name");
  expect(name.value).toBe("Weekly numbers");
  fireEvent.change(name, { target: { value: "Báo giá đầu tuần" } });
  fireEvent.click(screen.getByText("Save block"));
  await waitFor(() => expect(f.calls.at(-1)?.body).toMatchObject({ name: "bao-gia-dau-tuan" }));
});
it("lists an added block by its name", async () => {
  const { services } = makeServices({});
  heardFeatures(services.client, ["templates"]);
  const file = { block: { name: week.name, version: 1, data: {} } };
  const slots = [{ name: "added_1", block: "webpage", value: { file }, added: true }];
  const post = { id: "p1", title: "Page", created_at: 1, seq: 1, attachments: [{ index: 0, template: "plan", data: { slots } }] };
  renderWith(
    <Suspense>
      <BlockButton id="t1" post={post} refresh={() => {}} />
    </Suspense>,
    services,
  );
  fireEvent.click(screen.getByText("Edit"));
  expect(await screen.findByText("Weekly numbers")).toBeTruthy();
  expect(screen.queryByText(/added.1/i)).toBeNull();
});

const planForm = {
  "GET /api/v1/catalog/template/plan": () => ({
    body: {
      ...item,
      entry: plan,
      definition: {
        slots: [
          { name: "verdict", block: "text", required: true },
          { name: "counts", block: "text", required: true },
        ],
      },
    },
  }),
};
it("names only what is still missing once somebody types", async () => {
  show("/new/template/plan", [], true, planForm);
  fireEvent.change(await screen.findByRole("textbox", { name: "Verdict" }), { target: { value: "Good" } });
  expect(screen.getByText("Add Counts to see the page.")).toBeTruthy();
  expect(screen.queryByText(/Verdict: nothing yet/)).toBeNull();
});
it("lists what is wrong with a paste, each with what to do", async () => {
  const problem =
    'template "Hen" has 2 problems: (1) template name "Hen" is not allowed; (2) template has 0 slots (fix: (1) use lowercase letters; (2) add slots)';
  show("/paste", [], true, { "POST /api/v1/catalog/check": () => ({ body: { problems: [problem] } }) });
  fireEvent.change(await screen.findByLabelText("Template"), { target: { value: '{"name":"Hen","slots":[]}' } });
  const lines = [...(await screen.findByRole("alert")).querySelectorAll("p")].map((p) => p.textContent);
  expect(lines).toEqual(['Template name "Hen" is not allowed. Use lowercase letters.', "Template has 0 slots. Add slots."]);
});
it("says how to get a block when a note has none to add", async () => {
  const { services } = makeServices(catalog([plan]));
  heardFeatures(services.client, ["templates"]);
  renderWith(
    <Suspense>
      <BlockButton insert={() => {}} />
    </Suspense>,
    services,
  );
  fireEvent.click(screen.getByText("Add a block"));
  expect(await screen.findByText(/No custom blocks yet\. Ask an agent/)).toBeTruthy();
  expect(screen.queryByRole("searchbox")).toBeNull();
  expect(screen.queryByText("No matches")).toBeNull();
});

it.each([
  ["a block", "", "/item/block/weekly-numbers"],
  ["a form", "/pick", "/new/block/weekly-numbers"],
])("goes back from %s to the search it was found in", async (_what, pick, opened) => {
  history.replaceState(null, "", `/templates${pick}/browse`);
  show(`${pick}/browse`);
  fireEvent.change(await screen.findByRole("searchbox"), { target: { value: "last" } });
  fireEvent.click(screen.getByRole("button", { name: "Blocks" }));
  fireEvent.click(screen.getByRole("link", { name: /Weekly numbers/ }));
  expect(location.pathname).toBe("/templates" + opened);
  cleanup();
  show(opened, [week], true, details);
  fireEvent.click(await screen.findByRole("link", { name: "Back" }));
  await waitFor(() => expect(location.pathname + location.search).toBe(`/templates${pick}/browse?q=last`));
  cleanup();
  show(`${pick}/browse`);
  expect((await screen.findByRole<HTMLInputElement>("searchbox")).value).toBe("last");
  expect(screen.getByRole("button", { name: "Blocks" }).getAttribute("aria-pressed")).toBe("true");
  expect(screen.queryByText("Plan")).toBeNull();
});
it("goes back to Templates from a block that was just pasted", async () => {
  history.replaceState({ depth: 1, from: "/templates/paste" }, "", "/templates/item/block/weekly-numbers");
  show("/item/block/weekly-numbers", [week], true, details);
  fireEvent.click(await screen.findByRole("link", { name: "Back" }));
  expect(location.pathname).toBe("/templates");
});
it("keeps a search in a note's block picker out of the address", async () => {
  history.replaceState(null, "", "/new");
  const { services } = makeServices({ "GET /api/v1/catalog": () => ({ body: { recent: [], items: [week] } }) });
  heardFeatures(services.client, ["templates"]);
  renderWith(<BlockButton insert={() => {}} />, services);
  fireEvent.click(await screen.findByText("Add a block"));
  fireEvent.change(await screen.findByRole("searchbox"), { target: { value: "last" } });
  expect(location.search).toBe("");
});
