/** The Share sheet while answers are late or lost, other pages come and go, and the place changes. */
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SentCopy } from "@cadenza/app-transport/api";
import { shareDestPref, shareTabPref } from "../../app/prefs.ts";
import { makeServices, renderWith, type Routes } from "../../app/test/helpers.tsx";
import { host, mai, sent } from "./fixtures.ts";
import { ShareDialog } from "./ShareDialog.tsx";

const mutex = host({ id: "h1", name: "Mutex", url: "https://mutex.test" });
const can = (x = {}) => ({ body: { set_pages: true, tell: true, match_email: true, ...x } });
const refused = { status: 409, body: { error: { kind: "conflict", message: "not now" } } };
const clipboard = vi.fn(async (_: string) => undefined);
const PUBLISH = "POST /api/v1/artifacts/t_1/copies";
const COPIES = "GET /api/v1/artifacts/t_1/copies";
const HOSTS = "GET /api/v1/share-hosts";
const GONE = "The server you chose is not connected any more. Choose another one.";
const CAN = "GET /api/v1/share-hosts/h1/can";

/** `copies` is what the server lists, and may change; `changed` is the event that has it read again. */
function open(routes: Routes = {}, { copies = [] as SentCopy[], mode = "local" } = {}) {
  const made = makeServices({
    [HOSTS]: () => ({ body: { hosts: [mutex] } }),
    [CAN]: () => can(),
    [COPIES]: () => ({ body: { copies: [...copies] } }),
    "GET /api/v1/version": () => ({ body: { version: "1", api: "1", mode, features: ["several-links", "give"] } }),
    "GET /api/v1/people": () => ({
      body: { handle: "long", name: "", who_can_send: "approve", contacts: [], blocked: [], sent_to: [mai] },
    }),
    ...routes,
  });
  const follow = vi.spyOn(made.services.sync, "onChange");
  renderWith(<ShareDialog id="t_1" title="Plan" link="http://c.test/a/t_1" version={4} latest={4} onClose={vi.fn()} />, made.services);
  const changed = () => act(async () => follow.mock.calls[0]?.[0]({ seq: 1, at: 1, kind: "copy.changed", thread: "t_1" }));
  return { ...made, copies, changed };
}

const button = (name: string | RegExp) => screen.getByRole("button", { name });
const click = (name: string | RegExp) => fireEvent.click(button(name));
/** As a person does: once the button can be pressed. What the server answers is drawn later: wait for that too. */
const press = async (name: string | RegExp) => {
  await waitFor(() => expect((button(name) as HTMLButtonElement).disabled).toBe(false));
  await act(async () => click(name));
};
const shown = (name: string | RegExp) => screen.queryByRole("button", { name }) !== null;
const type = (el: HTMLElement, value: string) => fireEvent.change(el, { target: { value } });
const publishTab = async () => fireEvent.click(await screen.findByRole("radio", { name: "Publish" }));
const tell = async () => {
  if (!screen.queryByRole("dialog", { name: "Change" })) await publishTab();
  return screen.findByRole("combobox", { name: "Tell people: email or @name" });
};
const send = () => screen.findByRole("combobox", { name: "Email or @name" });
const change = () => click("Change the end and more");
const choose = async (name: string) => {
  const option = screen.getByRole("radio", { name }) as HTMLButtonElement;
  await waitFor(() => expect(option.disabled).toBe(false));
  fireEvent.click(option);
};

beforeEach(() => {
  shareTabPref.set("copy");
  clipboard.mockClear();
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: clipboard } });
});
afterEach(() => {
  shareTabPref.set("copy");
  shareDestPref.set("");
});

describe("the end of a page", () => {
  it("keeps a newer expiry when an earlier publish finishes", async () => {
    const gate = Promise.withResolvers<{ body: SentCopy }>();
    const { f } = open({ [PUBLISH]: () => gate.promise });
    await tell();
    await press("Publish and copy link");
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(1));
    await choose("Send a copy");
    await send();
    await tell();
    change();
    await choose("7 days");
    click("Done");
    await screen.findByText("Expires in 7 days");
    await act(async () => gate.resolve({ body: sent() }));
    expect(screen.queryByText("Expires in 7 days")).toBeTruthy();
  });

  it("stays as chosen when Change is opened again and Done comes before the host's answer", async () => {
    let slow = false;
    const { f } = open({
      [CAN]: () => (slow ? new Promise<never>(() => undefined) : can()),
      [PUBLISH]: () => ({ body: sent() }),
    });
    await tell();
    change();
    await choose("7 days");
    click("Done");
    await screen.findByText("Expires in 7 days");
    slow = true;
    change();
    type(within(screen.getByRole("dialog", { name: "Change" })).getByRole("textbox"), "Lan");
    await press("Done");
    expect(screen.getByText(/“Lan”/)).toBeTruthy();
    expect(screen.getByText("Expires in 7 days")).toBeTruthy();
    await press("Publish and copy link");
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toMatchObject({ name: "Lan", ends_at: expect.any(Number) });
  });

  it("is put right by the next Done when only a part was saved", async () => {
    const page = sent();
    open(
      {
        "POST /api/v1/copies/sc1": ({ body }) => ({ body: Object.assign(page, body) }),
        "POST /api/v1/copies/sc1/sync": () => refused,
      },
      { copies: [page] },
    );
    await tell();
    change();
    await choose("7 days");
    fireEvent.click(screen.getByRole("switch", { name: "Keep up to date" }));
    await press("Done");
    await waitFor(() => expect(page.ends_at).toBeGreaterThan(0));
    await screen.findByRole("alert");
    await choose("Never");
    fireEvent.click(screen.getByRole("switch", { name: "Keep up to date" }));
    await press("Done");
    await waitFor(() => expect(page.ends_at).toBe(0));
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Change" })).toBeNull());
  });

  it("is sent again when it isn't known whether it was saved", async () => {
    let lost = true;
    const { f } = open(
      {
        "POST /api/v1/copies/sc1": () =>
          lost ? { status: 503, body: { error: { kind: "unavailable", message: "gone" } } } : { body: sent() },
      },
      { copies: [sent()] },
    );
    await tell();
    change();
    await choose("7 days");
    await press("Done");
    await screen.findByRole("alert");
    lost = false;
    await choose("Never");
    await press("Done");
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1").at(-1)?.body).toEqual({ ends_at: 0, ends_in_days: 0 }));
  });

  it("takes the page out of what is public at that moment", async () => {
    vi.useFakeTimers({ shouldAdvanceTime: true });
    try {
      open({}, { copies: [sent({ version: 4, ends_at: Date.now() + 60_000 })] });
      await publishTab();
      expect(await screen.findByText("Version 4 is public")).toBeTruthy();
      await act(() => vi.advanceTimersByTimeAsync(60_001));
      expect(screen.queryByText("Version 4 is public")).toBeNull();
      expect(shown("Publish and copy link")).toBe(true);
      expect(button(/^Public pages/).textContent?.replaceAll("\u00a0", " ")).toContain("None active · 1 inactive");
    } finally {
      vi.useRealTimers();
    }
  });

  it("keeps the ended address from being copied, and that press publishes nothing", async () => {
    const now = Date.now();
    const clock = vi.spyOn(Date, "now").mockReturnValue(now);
    try {
      const { f } = open({}, { copies: [sent({ ends_at: now + 60_000 })] });
      await tell();
      // The computer slept through the end: no timer ran.
      clock.mockReturnValue(now + 61_000);
      await press("Copy link");
      expect(clipboard).not.toHaveBeenCalled();
      expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(0);
      expect(shown("Publish and copy link")).toBe(true);
    } finally {
      clock.mockRestore();
    }
  });
});

describe("another page meanwhile", () => {
  it("doesn't get what was chosen for the one Change was opened for", async () => {
    const s = open(
      { "POST /api/v1/copies/a": () => ({ body: sent({ id: "a" }) }), "POST /api/v1/copies/b": () => ({ body: sent({ id: "b" }) }) },
      { copies: [sent({ id: "a", name: "A" })] },
    );
    await tell();
    change();
    await choose("7 days");
    s.copies.push(sent({ id: "b", name: "B", created_at: 2 }));
    await s.changed();
    expect(await screen.findByText("“B”")).toBeTruthy();
    await press("Done");
    await waitFor(() => expect(s.f.of("POST", "/api/v1/copies/a")).toHaveLength(1));
    expect(s.f.of("POST", "/api/v1/copies/b")).toHaveLength(0);
    expect(s.f.of("POST", "/api/v1/copies/a")[0]?.body).toEqual({ ends_at: expect.any(Number), ends_in_days: expect.any(Number) });
  });

  it("closes Change when its page was unpublished elsewhere", async () => {
    const s = open({}, { copies: [sent({ id: "a" })] });
    await tell();
    change();
    s.copies.length = 0;
    await s.changed();
    await waitFor(() => expect(screen.queryByRole("dialog", { name: "Change" })).toBeNull());
  });

  it("is finished first when it is as unconfirmed and has the same name", async () => {
    const copies = [1, 2].map((n) => sent({ id: `p${n}`, version: n, created_at: n, state: "unconfirmed", link: "" }));
    const s = open({ [PUBLISH]: () => ({ body: sent() }) }, { copies });
    await tell();
    click(/^Public pages/);
    click(/version 1/);
    expect(shown("Try again")).toBe(false);
    expect(screen.getByText(/^A newer page with the same name/)).toBeTruthy();
    click("Back");
    click(/version 2/);
    copies[1] = sent({ id: "p2", version: 2, created_at: 2 });
    await press("Try again");
    await waitFor(() => expect(s.f.of("POST", "/api/v1/artifacts/t_1/copies")[0]?.body).toMatchObject({ version: 2 }));
    click("Back");
    click(/version 1/);
    await waitFor(() => expect(shown("Try again")).toBe(true));
  });
});

describe("telling people", () => {
  it("publishes nothing when nobody in the field can be told, and marks what is wrong", async () => {
    const { f } = open({ [PUBLISH]: () => ({ body: sent() }) });
    type(await tell(), "lan khach hang");
    await press("Publish and send");
    expect(shown(/^Change lan khach hang/)).toBe(true);
    expect(f.of("POST", "/api/v1/artifacts/t_1/copies")).toHaveLength(0);
  });

  it("tells those who were in the field at the press, not who is typed while it publishes", async () => {
    const gate = Promise.withResolvers<{ body: SentCopy }>();
    const { f } = open({ [PUBLISH]: () => gate.promise, "POST /api/v1/copies/sc1/tell": () => ({ body: { state: "sent" } }) });
    const field = await tell();
    type(field, "@mai");
    await press("Publish and send");
    expect((button("Publish and copy link") as HTMLButtonElement).disabled).toBe(true);
    type(field, "@bao");
    await act(async () => gate.resolve({ body: sent() }));
    await waitFor(() => expect(f.of("POST", "/api/v1/copies/sc1/tell").map((c) => c.body)).toEqual([{ to: "@mai" }]));
    expect((field as HTMLInputElement).value).toBe("@bao");
  });

  it.each([location.origin, "https://public.test"])("keeps the field and both buttons for the first page here at %s", async (url) => {
    const hosts: ReturnType<typeof host>[] = [];
    const pending = () => new Promise<never>(() => undefined);
    const asked = vi.fn(pending);
    const s = open(
      {
        [HOSTS]: () => (hosts.length && url !== location.origin ? pending() : { body: { hosts: [...hosts] } }),
        "GET /api/v1/share-hosts/h_self/can": asked,
        "POST /api/v1/share-hosts/here": () => {
          hosts.push(host({ id: "h_self", here: true, url }));
          return { body: hosts[0]! };
        },
        [PUBLISH]: () => {
          s.copies.push(sent({ host_id: "h_self", link: `${url}/p/x` }));
          return { body: s.copies[0]! };
        },
      },
      { mode: "public" },
    );
    const field = await tell();
    await press("Publish and copy link");
    expect(await screen.findByText("Version 1 is public")).toBeTruthy();
    expect(asked).toHaveBeenCalled();
    expect(shown("Send")).toBe(true);
    expect(await tell()).toBe(field);
  });

  it("offers the people of this server only for a page on this server", async () => {
    open({}, { mode: "public", copies: [sent()] });
    await tell();
    await act(async () => undefined);
    expect(shown("Add @mai")).toBe(false);
  });

  it("has each @name looked at again when the page will be on another server", async () => {
    open({}, { mode: "public" });
    await tell();
    fireEvent.click(await screen.findByRole("button", { name: "Add @mai" }));
    change();
    type(screen.getByRole("combobox", { name: "Where it lives" }), "h1");
    await press("Done");
    expect((await screen.findByRole("button", { name: "Change @mai" })).parentElement?.textContent).toBe(
      "@maiOn Mutex this could be someone else. Press to check.",
    );
    expect((button("Publish and send") as HTMLButtonElement).disabled).toBe(true);
  });

  it("says before sending when more are in the field than can still be told here", async () => {
    open(
      { [HOSTS]: () => ({ body: { hosts: [] } }), [COPIES]: () => ({ body: { copies: [], left: { copies: 1, invites: 9 } } }) },
      { mode: "public" },
    );
    type(await tell(), "@mai, @bao,");
    expect(screen.getByText(/^You can send 1 more this hour/)).toBeTruthy();
  });
});

describe("your @name in the sheet", () => {
  const me = (more = {}) => ({
    body: { handle: "", suggested: "long.dinh", suggested_from: "email", people_field: "everybody", contacts: [], blocked: [], ...more },
  });
  const bao = { id: "o_bao", handle: "bao.tran", name: "Bao Tran", server: "c.test" };
  const own = {
    "GET /api/v1/people": () => me(),
    "GET /api/v1/people/find": () => ({ body: { people: [bao] } }),
  };

  it("is shown before a copy goes out, goes with it, and people are offered while you type", async () => {
    shareTabPref.set("copy");
    const { f } = open({ ...own, "POST /api/v1/artifacts/t_1/send": () => ({ body: sent({ audience: "person" }) }) }, { mode: "public" });
    expect((await screen.findByText("@long.dinh")).closest("p")?.textContent).toContain(
      "They will see you as @long.dinh on localhost:3000",
    );
    const field = await send();
    fireEvent.focus(field);
    type(field, "ba");
    fireEvent.click(await screen.findByRole("option", { name: /Bao Tran/ }));
    await press("Send");
    expect(f.of("POST", "/api/v1/artifacts/t_1/send")[0]?.body).toMatchObject({ to: "@bao.tran", as: "long.dinh" });
    // It is live now, so the line has done its work.
    await waitFor(() => expect(screen.queryByText("@long.dinh")).toBeNull());
  });

  it("is the one of the source the page is on when people are told about it", async () => {
    const { f } = open(
      {
        ...own,
        "GET /api/v1/share-hosts/h1/handle": () => ({ body: { suggested: "long.two", server: "mutex.test" } }),
        "POST /api/v1/copies/sc1/tell": () => ({ body: { to: "@mai", state: "told" } }),
      },
      { mode: "public", copies: [sent()] },
    );
    type(await tell(), "@mai");
    expect((await screen.findByText("@long.two")).closest("p")?.textContent).toContain("on mutex.test");
    expect(screen.queryByText("@long.dinh")).toBeNull();
    await press("Send");
    expect(f.of("POST", "/api/v1/copies/sc1/tell").map((c) => c.body)).toEqual([{ to: "@mai", as: "long.two" }]);
  });

  it("is looked at again when the server refuses it, and nothing is marked in the field", async () => {
    let now = me();
    open(
      {
        ...own,
        "GET /api/v1/people": () => now,
        [HOSTS]: () => ({ body: { hosts: [host({ id: "h_self", url: location.origin })] } }),
        "GET /api/v1/share-hosts/h_self/can": () => can(),
        "POST /api/v1/copies/sc1/tell": () => {
          now = me({ suggested: "long.3" });
          return { status: 409, body: { error: { kind: "conflict", message: "not yours", reason: "handle_changed" } } };
        },
      },
      { mode: "public", copies: [sent({ host_id: "h_self", link: `${location.origin}/p/x` })] },
    );
    await screen.findByText("@long.dinh");
    const field = await tell();
    fireEvent.focus(field);
    type(field, "ba");
    fireEvent.click(await screen.findByRole("option", { name: /Bao Tran/ }));
    await press("Send");
    expect(await screen.findByText(/^@long.dinh is not yours any more/)).toBeTruthy();
    expect(screen.getByText("@long.3")).toBeTruthy();
    expect(shown("Change @bao.tran")).toBe(false);
    // Said once, at the name.
    expect(screen.queryByText(/^Not sent to/)).toBeNull();
  });
});

describe("sending a copy", () => {
  beforeEach(() => shareTabPref.set("copy"));

  it("waits with an email until the other server said who can open an invite, and warns when anybody can", async () => {
    const gate = Promise.withResolvers<ReturnType<typeof can>>();
    open({ [CAN]: () => gate.promise });
    const field = await send();
    type(field, "@mai");
    // Not at once: the line that says how they will see you comes first.
    await waitFor(() => expect((button("Send") as HTMLButtonElement).disabled).toBe(false));
    type(field, "mai@example.com");
    expect((button("Send") as HTMLButtonElement).disabled).toBe(true);
    await act(async () => gate.resolve(can({ match_email: false })));
    expect(await screen.findByText(/^Mutex is an older server: anyone with the invite link/)).toBeTruthy();
    expect((button("Send") as HTMLButtonElement).disabled).toBe(false);
  });

  it("says nothing of it for a server whose invites are for one address", async () => {
    open();
    type(await send(), "mai@example.com");
    await waitFor(() => expect((button("Send") as HTMLButtonElement).disabled).toBe(false));
    expect(screen.queryByText(/older server/)).toBeNull();
  });

  it("says when no email went out", async () => {
    open({ "POST /api/v1/artifacts/t_1/send": () => ({ body: { ...sent({ audience: "person" }), no_mail: true } }) }, { mode: "public" });
    type(await send(), "@mai");
    await press("Send");
    expect(await screen.findByText("Sent to @mai. No email sent: this server doesn't send email")).toBeTruthy();
  });

  it("has each @name looked at again when it goes through another server", async () => {
    open({}, { mode: "public" });
    fireEvent.click(await screen.findByRole("button", { name: "Add @mai" }));
    type(screen.getByRole("combobox", { name: "Via" }), "h1");
    expect(button("Change @mai").parentElement?.textContent).toBe("@maiOn Mutex this could be someone else. Press to check.");
    expect((button("Send") as HTMLButtonElement).disabled).toBe(true);
  });

  it("has a typed @name looked at again when its server goes away, not when you choose another one", async () => {
    const club = host({ id: "h2", name: "Club", url: "https://club.test" });
    let hosts = [mutex, club];
    const s = open({ [HOSTS]: () => ({ body: { hosts } }) });
    type(await send(), "@mai");
    type(screen.getByRole("combobox", { name: "Via" }), "h2");
    expect(((await send()) as HTMLInputElement).value).toBe("@mai");
    hosts = [mutex];
    await s.changed();
    // Nothing goes another way until you choose it.
    expect(await screen.findByText(GONE)).toBeTruthy();
    expect((button("Send") as HTMLButtonElement).disabled).toBe(true);
    fireEvent.submit(await send());
    type(screen.getByRole("combobox", { name: "Via" }), "h1");
    expect(screen.queryByText(GONE)).toBeNull();
    expect((button("Send") as HTMLButtonElement).disabled).toBe(false);
    expect(s.f.of("POST", "/api/v1/artifacts/t_1/send")).toHaveLength(0);
  });
});

describe("a copy goes through the server Via began on", () => {
  const club = host({ id: "h2", name: "Club", url: "https://club.test" });
  const SEND = "/api/v1/artifacts/t_1/send";
  const via = () => screen.getByRole("combobox", { name: "Via" }) as HTMLSelectElement;
  const disabled = () => (button("Send") as HTMLButtonElement).disabled;
  const world = (routes: Routes = {}) => {
    const now = { hosts: [mutex, club] };
    const s = open({ [HOSTS]: () => ({ body: { hosts: now.hosts } }), "GET /api/v1/share-hosts/h2/can": () => can(), ...routes });
    const connected = async (...hosts: ReturnType<typeof host>[]) => {
      now.hosts = hosts;
      await s.changed();
    };
    return { ...s, connected, to: () => s.f.of("POST", SEND).map((c) => c.body as { to: string; host_id: string }) };
  };

  it("stops telling people when the page server disappears between replies", async () => {
    const gate = Promise.withResolvers<void>();
    const path = "/api/v1/copies/sc1/tell";
    const s = world({
      [PUBLISH]: () => ({ body: sent() }),
      ["POST " + path]: async () => {
        await gate.promise;
        return { body: { state: "sent" } };
      },
    });
    type(await tell(), "@mai, @bao,");
    await press("Publish and send");
    await waitFor(() => expect(s.f.of("POST", path)).toHaveLength(1));
    await s.connected(club);
    await screen.findByText(GONE);
    await act(async () => gate.resolve());
    expect(s.f.of("POST", path).map((c) => c.body)).toEqual([{ to: "@mai" }]);
  });

  it("checks remaining handles when Via is replaced before the first reply", async () => {
    const gate = Promise.withResolvers<void>();
    const s = world({ ["POST " + SEND]: () => gate.promise.then(() => ({ body: sent() })) as never });
    type(await send(), "@mai, @bao,");
    await press("Send to 2");
    await waitFor(() => expect(s.to()).toHaveLength(1));
    await s.connected(club);
    await screen.findByText(GONE);
    type(via(), "h2");
    await act(async () => gate.resolve());
    await screen.findByText("Sent to @mai");
    await act(async () => fireEvent.submit(await send()));
    expect(s.to().map((b) => b.to)).toEqual(["@mai"]);
    expect(button("Change @bao").parentElement?.textContent).toContain("On Club this could be someone else");
  });

  it.each([false, true])("waits for a choice even when Via returns (chosen: %s)", async (chosen) => {
    const s = world();
    type(await send(), "mai@example.com");
    if (chosen) type(via(), "h2");
    await s.connected(chosen ? mutex : club);
    expect(await screen.findByText(GONE)).toBeTruthy();
    await s.connected(mutex, club);
    await screen.findByRole("option", { name: chosen ? "Club" : "Mutex" });
    expect(screen.getByText(GONE)).toBeTruthy();
    fireEvent.submit(await send());
    expect(s.to()).toEqual([]);
    const id = chosen ? "h2" : "h1";
    type(via(), id);
    await press("Send");
    await waitFor(() => expect(s.to().map((b) => b.host_id)).toEqual([id]));
  });

  it("asks when that one goes before anybody is typed", async () => {
    const s = world();
    await send();
    await s.connected(club);
    expect(await screen.findByText(GONE)).toBeTruthy();
    type(await send(), "mai@example.com");
    expect(disabled()).toBe(true);
    fireEvent.submit(await send());
    expect(s.to()).toEqual([]);
    type(via(), "h2");
    expect(screen.queryByText(GONE)).toBeNull();
    await press("Send");
    await waitFor(() => expect(s.to()).toEqual([expect.objectContaining({ to: "mai@example.com", host_id: "h2" })]));
  });

  it("asks when that one goes while people are typed, and has each @name looked at again on the next", async () => {
    const s = world();
    type(await send(), "@mai, @b");
    await s.connected({ ...mutex, disconnected: true }, club);
    expect(await screen.findByText(GONE)).toBeTruthy();
    expect(disabled()).toBe(true);
    fireEvent.submit(await send());
    expect(s.to()).toEqual([]);
    type(via(), "h2");
    expect(button("Change @mai").parentElement?.textContent).toBe("@maiOn Club this could be someone else. Press to check.");
  });

  it("stops after the copy already on its way when Via disappears", async () => {
    const gate = Promise.withResolvers<void>();
    const s = world({ ["POST " + SEND]: () => gate.promise.then(() => ({ body: sent() })) as never });
    type(await send(), "a@example.com, b@example.com,");
    await press("Send to 2");
    await waitFor(() => expect(s.to()).toHaveLength(1));
    await s.connected(club);
    expect(await screen.findByText(GONE)).toBeTruthy();
    await act(async () => gate.resolve());
    await waitFor(() => expect(via().disabled).toBe(false));
    expect(s.to().map((b) => [b.to, b.host_id])).toEqual([["a@example.com", "h1"]]);
    expect(screen.getByText("Sent to a@example.com")).toBeTruthy();
    expect(button("Remove b@example.com")).toBeTruthy();
    expect(disabled()).toBe(true);
    fireEvent.submit(await send());
    expect(s.to()).toHaveLength(1);
  });

  it("stays on it when another server comes before it", async () => {
    const s = world();
    type(await send(), "mai@example.com");
    await s.connected(club, mutex);
    await press("Send");
    await waitFor(() => expect(s.to()).toEqual([expect.objectContaining({ host_id: "h1" })]));
  });
});

describe("a new page goes where it was meant to go", () => {
  const club = host({ id: "h2", name: "Club", url: "https://club.test" });
  const places = () => screen.getByRole("combobox", { name: "Where it lives" });
  const world = (start: ReturnType<typeof host>[]) => {
    const now = { hosts: start };
    const s = open({
      [HOSTS]: () => ({ body: { hosts: now.hosts } }),
      "GET /api/v1/share-hosts/h2/can": () => can(),
      [PUBLISH]: () => ({ body: sent({ host_id: "h2" }) }),
    });
    const connected = async (...hosts: ReturnType<typeof host>[]) => {
      now.hosts = hosts;
      await s.changed();
    };
    return { ...s, connected, published: () => s.f.of("POST", "/api/v1/artifacts/t_1/copies").map((c) => c.body) };
  };

  it("asks when its server is gone, also when that is back, and publishes on the one you choose", async () => {
    const s = world([mutex, club]);
    await tell();
    await s.connected(club);
    expect(await screen.findByText(GONE)).toBeTruthy();
    expect(shown("Publish and copy link")).toBe(false);
    await s.connected(mutex, club);
    expect(shown("Publish and copy link")).toBe(false);
    type(places(), "h2");
    await press("Publish and copy link");
    await waitFor(() => expect(s.published()).toEqual([expect.objectContaining({ host_id: "h2" })]));
  });

  it("asks when the server you chose is gone", async () => {
    const s = world([mutex, club]);
    await tell();
    change();
    type(places(), "h2");
    await press("Done");
    await s.connected(mutex);
    expect(await screen.findByText(GONE)).toBeTruthy();
    expect(shown("Publish and copy link")).toBe(false);
  });

  it("stays where it is when another server comes before it", async () => {
    const s = world([mutex]);
    await tell();
    await s.connected(club, mutex);
    await press("Publish and copy link");
    await waitFor(() => expect(s.published()).toEqual([expect.objectContaining({ host_id: "h1" })]));
  });
});

describe("late and lost answers", () => {
  it("shows the new link at once, and nowhere the old one", async () => {
    const gate = Promise.withResolvers<{ body: { copies: SentCopy[] } }>();
    let moved = false;
    open({
      [COPIES]: () => (moved ? gate.promise : { body: { copies: [sent()] } }),
      "POST /api/v1/copies/sc1/renew": () => ((moved = true), { body: sent({ link: "https://mutex.test/p/new" }) }),
    });
    await tell();
    click(/^Public pages/);
    click(/^Page on/);
    fireEvent.click(await screen.findByRole("button", { name: /^Reset link/ }));
    const ask = within(screen.getByRole("dialog", { name: "Reset this link?" }));
    await act(async () => fireEvent.click(ask.getByRole("button", { name: "Reset link" })));
    await waitFor(() => expect((screen.getByRole("textbox", { name: "Link" }) as HTMLInputElement).value).toBe("https://mutex.test/p/new"));
    click("Back");
    await press(/^Copy the link of/);
    expect(clipboard).toHaveBeenCalledWith("https://mutex.test/p/new");
  });

  it("keeps who is in the field when the server can't be asked again what it can do", async () => {
    shareTabPref.set("copy");
    let fails = false;
    const s = open({
      "GET /api/v1/version": () =>
        fails
          ? { status: 400, body: { error: { kind: "invalid", message: "no" } } }
          : { body: { mode: "local", features: ["several-links"] } },
    });
    type(await send(), "@mai,");
    fails = true;
    await s.changed();
    expect(shown("Remove @mai")).toBe(true);
  });

  it("does not offer the personal link while Send a copy loads", async () => {
    shareTabPref.set("copy");
    open({ [HOSTS]: () => new Promise<never>(() => undefined) });
    expect(await screen.findByText("Loading…")).toBeTruthy();
    expect(screen.queryByRole("button", { name: "Copy: Link for people with access" })).toBeNull();
  });

  it("has no link for people with access while Publish loads", async () => {
    open({ [HOSTS]: () => new Promise<never>(() => undefined) });
    expect(await screen.findByText("Loading…")).toBeTruthy();
    expect(screen.queryByText("Link for people with access")).toBeNull();
  });

  it("shows why one person may not have a copy once, beside the name, and an unread list right under the tabs", async () => {
    shareTabPref.set("copy");
    let down = false;
    const gone = () => Promise.reject(new TypeError("Failed to fetch")) as never;
    open({
      [COPIES]: () => (down ? gone() : { body: { copies: [] } }),
      "POST /api/v1/artifacts/t_1/send": gone,
      "GET /api/v1/version": () => ({ body: { mode: "local", features: ["several-links", "give", "send-once"] } }),
    });
    type(await send(), "@mai,");
    down = true;
    await press("Send");
    const line = await screen.findByText(/^It may have reached @mai/);
    // Said to a screen reader, which hears nothing of the reason in the box.
    expect([line.getAttribute("role"), !!line.closest(".sr-only")]).toEqual(["alert", true]);
    const unread = await screen.findByText(/^Can't reach the Cadenza server/);
    expect(unread.previousElementSibling?.getAttribute("role")).toBe("radiogroup");
  });

  it("says once that there is no connection", async () => {
    let down = false;
    const gone = () => ({ status: 503, body: { error: { kind: "unavailable", message: "No connection" } } });
    open({ [COPIES]: () => (down ? gone() : { body: { copies: [] } }), [PUBLISH]: gone });
    await tell();
    down = true;
    await press("Publish and copy link");
    await screen.findAllByText(/No connection/);
    expect(screen.getAllByText(/No connection/)).toHaveLength(1);
  });
});
