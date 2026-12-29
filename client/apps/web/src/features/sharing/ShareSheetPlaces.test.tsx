/** Where things go from Share, whatever the order of choosing a server, losing it, looking at another tab and coming back. */
import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { SentCopy, ShareHost } from "@cadenza/app-transport/api";
import { shareDestPref, shareTabPref } from "../../app/prefs.ts";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { host, sent } from "./fixtures.ts";
import { fakeSharing } from "./original/test/fakeSharing.ts";
import { ShareDialog } from "./ShareDialog.tsx";

const GONE = "The server you chose is not connected any more. Choose another one.";
const ARTIFACT = "/api/v1/artifacts/t_1";
const PUBLISH = "Publish and copy link";
const mutex = host({ id: "h1", name: "Mutex", url: "https://mutex.test" });
const club = host({ id: "h2", name: "Club", url: "https://club.test" });
/** Connected again: another server, or another account, at the address Club had. */
const again = { ...club, id: "h3" };

/** Share on a Public server that is connected to Mutex and Club. */
async function open(copies: SentCopy[] = []) {
  const now = { hosts: [mutex, club] };
  const can = () => ({ body: { set_pages: true, tell: true, match_email: true, copy_links: true } });
  const page = ({ body }: { body: { host_id: string } }) => ({
    body: sent({ host_id: body.host_id, link: `https://p.test/${body.host_id}` }),
  });
  const made = makeServices({
    ...fakeSharing().routes,
    "GET /api/v1/share-hosts": () => ({ body: { hosts: now.hosts } }),
    "GET /api/v1/share-hosts/h1/can": can,
    "GET /api/v1/share-hosts/h2/can": can,
    "GET /api/v1/share-hosts/h3/can": can,
    [`GET ${ARTIFACT}/copies`]: () => ({ body: { copies } }),
    [`POST ${ARTIFACT}/copies`]: page as never,
    [`POST ${ARTIFACT}/copy-links`]: page as never,
    [`POST ${ARTIFACT}/send`]: () => ({ body: sent({ audience: "person" }) }),
  });
  const follow = vi.spyOn(made.services.sync, "onChange");
  renderWith(<ShareDialog id="t_1" title="Plan" link="http://c.test/a/t_1" version={4} latest={4} onClose={vi.fn()} />, made.services);
  await screen.findByRole("radio", { name: "Publish" });
  return {
    connected: async (...hosts: ShareHost[]) => {
      now.hosts = hosts;
      await act(async () => {
        for (const [tell] of follow.mock.calls) tell({ seq: 1, at: 1, kind: "copy.changed", thread: "t_1" });
      });
    },
    /** What left this browser, and for which server. */
    left: () =>
      made.f.calls
        .filter((c) => c.method === "POST" && c.url.startsWith(ARTIFACT))
        .map((c) => [c.url.slice(ARTIFACT.length + 1), (c.body as { host_id?: string }).host_id]),
  };
}
type World = Awaited<ReturnType<typeof open>>;

const button = (name: string) => screen.queryByRole<HTMLButtonElement>("button", { name });
const press = async (name: string) => {
  await waitFor(() => expect(button(name)?.disabled).toBe(false));
  await act(async () => fireEvent.click(button(name)!));
};
const tab = (name: string) => act(async () => void fireEvent.click(screen.getByRole("radio", { name })));
const select = (name: string) => screen.queryByRole<HTMLSelectElement>("combobox", { name });
const pick = (name: string, id: string) => act(async () => void fireEvent.change(select(name)!, { target: { value: id } }));
const type = (label: string, value: string) => fireEvent.change(screen.getByRole("combobox", { name: label }), { target: { value } });

const PANES = {
  Publish: {
    tab: "Publish",
    choose: async () => {
      await press("Change the end and more");
      await pick("Where it lives", "h2");
      await press("Done");
    },
    choices: "Where it lives",
    go: () => press(PUBLISH),
    blocked: () => expect([button(PUBLISH), button("Publish and send")]).toEqual([null, null]),
    path: "copies",
  },
  Send: {
    tab: "Send a copy",
    choose: () => pick("Via", "h2"),
    choices: "Via",
    go: async () => {
      type("Email or @name", "mai@example.com");
      await press("Send");
    },
    blocked: () => {
      type("Email or @name", "mai@example.com");
      expect(button("Send")?.disabled).toBe(true);
      fireEvent.submit(screen.getByRole("combobox", { name: "Email or @name" }));
    },
    path: "send",
  },
  Links: {
    tab: "Send a copy",
    choose: () => pick("Via", "h2"),
    choices: "Via",
    go: () => press("Copy link"),
    blocked: () => expect(button("Copy link")).toBeNull(),
    path: "copy-links",
  },
};

const goes = (s: World) => s.connected(mutex);
const ORDERS: Record<string, (s: World, look: () => Promise<void>, back: () => Promise<void>) => Promise<void>> = {
  "it goes, then a look at another tab": async (s, look, back) => {
    await goes(s);
    await look();
    await back();
  },
  "it goes during a look at another tab": async (s, look, back) => {
    await look();
    await goes(s);
    await back();
  },
  "it goes after a look at another tab": async (s, look, back) => {
    await look();
    await back();
    await goes(s);
  },
  "it disconnects this server": async (s, look, back) => {
    await s.connected(mutex, { ...club, disconnected: true });
    await look();
    await back();
  },
  "another one comes under its address during the look": async (s, look, back) => {
    await look();
    await s.connected(mutex, again);
    await back();
  },
  "another one comes under its address after the look": async (s, look, back) => {
    await goes(s);
    await look();
    await back();
    await s.connected(mutex, again);
  },
};

beforeEach(() => {
  shareTabPref.set("share");
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText: vi.fn(async () => undefined) } });
});
afterEach(() => {
  shareTabPref.set("");
  shareDestPref.set("");
});

describe.each(Object.entries(PANES))("%s, with a server chosen", (_, pane) => {
  const others = ["Share", "Send a copy", "Publish"].filter((t) => t !== pane.tab);

  it.each(others)("goes there after a look at %s", async (other) => {
    const s = await open();
    await tab(pane.tab);
    await pane.choose();
    await tab(other);
    await tab(pane.tab);
    await pane.go();
    await waitFor(() => expect(s.left()).toEqual([[pane.path, "h2"]]));
  });

  it.each(others.flatMap((other) => Object.keys(ORDERS).map((order) => [order, other] as const)))(
    "asks and sends nothing when %s (%s)",
    async (order, other) => {
      const s = await open();
      await tab(pane.tab);
      await pane.choose();
      await ORDERS[order]!(
        s,
        () => tab(other),
        () => tab(pane.tab),
      );
      expect(screen.getByText(GONE)).toBeTruthy();
      pane.blocked();
      expect(s.left()).toEqual([]);
      // What the person chooses then is where it goes.
      await pick(pane.choices, "h1");
      expect(screen.queryByText(GONE)).toBeNull();
      await pane.go();
      await waitFor(() => expect(s.left()).toEqual([[pane.path, "h1"]]));
    },
  );
});

describe("Publish", () => {
  it("keeps the end chosen for the page to come during a look at another tab", async () => {
    await open();
    await tab("Publish");
    await press("Change the end and more");
    const week = screen.getByRole<HTMLButtonElement>("radio", { name: "7 days" });
    await waitFor(() => expect(week.disabled).toBe(false));
    fireEvent.click(week);
    await press("Done");
    await tab("Share");
    await tab("Publish");
    expect(screen.getByText("Expires in 7 days")).toBeTruthy();
  });

  it("asks also for one more page", async () => {
    const s = await open([sent({ host_id: "h1" })]);
    const newPage = async () => {
      await act(async () => fireEvent.click(screen.getByRole("button", { name: /^Public pages/ })));
      await press("New page");
    };
    await tab("Publish");
    await newPage();
    await PANES.Publish.choose();
    await press("Back");
    await goes(s);
    await press("New page");
    expect(screen.getByText(GONE)).toBeTruthy();
    PANES.Publish.blocked();
    expect(s.left()).toEqual([]);
  });

  it("has an @name looked at again when another server comes under the same address", async () => {
    const s = await open();
    await tab("Publish");
    await PANES.Publish.choose();
    await waitFor(() => expect(select("Tell people: email or @name")).toBeTruthy());
    type("Tell people: email or @name", "@mai,");
    await s.connected(mutex, again);
    await pick("Where it lives", "h3");
    expect(button("Change @mai")?.parentElement?.textContent).toBe("@maiOn Club this could be someone else. Press to check.");
    expect(s.left()).toEqual([]);
  });
});

describe.each(["people", "links"])("Share: %s", (path) => {
  it.each(Object.keys(ORDERS))("uses this server when %s", async (order) => {
    const s = await open();
    for (const pane of [PANES.Send, PANES.Publish]) {
      await tab(pane.tab);
      await pane.choose();
    }
    await tab("Share");
    await ORDERS[order]!(
      s,
      () => tab("Send a copy"),
      () => tab("Share"),
    );
    expect(screen.queryByText(GONE)).toBeNull();
    if (path === "people") type("Email or @name", "@mai");
    await press(path === "people" ? "Send" : "Copy link");
    await waitFor(() => expect(s.left()).toEqual([[path, undefined]]));
  });
});
