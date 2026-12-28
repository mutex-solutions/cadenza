import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { beforeAll, beforeEach, describe, expect, it } from "vitest";
import type { LibraryCounts } from "@cadenza/app-transport/api";
import { libItem, libPage, makeServices, renderWith } from "../../app/test/helpers.tsx";
import "../../app/test/screens.ts";
import LibraryPage from "./LibraryPage.tsx";
import { loadLate } from "./lazy.tsx";

beforeAll(async () => void (await loadLate()));
beforeEach(() => {
  localStorage.clear();
  history.replaceState(null, "", "/");
});

const NAMED: Partial<LibraryCounts> = { agents: ["opencode", "codex", "claude-code"] };
/** A server before 0.3.18: it doesn't name its agents. */
const OLDER: Partial<LibraryCounts> = { agents: undefined };

/** The library with the menu open; `answer` gives the rows of a query, all others are empty. */
async function open(counts: Partial<LibraryCounts>, work?: Partial<LibraryCounts>) {
  const answer = (call: { url: string }) => {
    const { host, searchParams: q } = new URL(call.url, "http://home");
    const [c, id] = host === "home" ? [counts, "t1"] : [work, "w1"];
    const one = !!q.get("agent") || !!q.get("also");
    return libPage(one ? [] : [libItem(id)], { ...c, total: 3, matching: one ? 0 : 3 });
  };
  if (work) {
    localStorage.setItem(
      "cadenza.sources",
      JSON.stringify([{ id: "work.example", name: "Work", url: "https://work.example", addedAt: 1 }]),
    );
    localStorage.setItem("cadenza.source-token.work.example", "ref1");
  }
  const { services, f } = makeServices({
    "GET /api/v1/library": answer,
    "GET /api/v1/shared": () => ({ body: { items: [] } }),
    "POST /api/v1/auth/app/token": () => ({ body: { access_token: "acc", refresh_token: "ref2", expires: 9e12 } }),
  });
  if (work)
    act(() => {
      services.sources.setEnabled(true, "local");
      services.sources.start();
    });
  renderWith(<LibraryPage />, services);
  await screen.findByRole("link", { name: /^Artifact t1/ });
  if (work) await screen.findByRole("link", { name: /^Artifact w1/ });
  fireEvent.click(screen.getByRole("button", { name: /^Filter/ }));
  await screen.findByRole("menuitemradio", { name: "From agents" });
  const asked = (host = "") =>
    f.calls.filter((c) => c.url.startsWith(`${host}/api/v1/library`)).map((c) => new URL(c.url, "http://x").searchParams);
  return { services, asked };
}

const rows = (group: string) =>
  [...screen.getByRole("group", { name: group }).querySelectorAll("[aria-checked]")].map(
    (r) => r.getAttribute("aria-label") ?? r.querySelector(".mi-tx")!.firstChild!.textContent,
  );
const pick = (name: string | RegExp) =>
  fireEvent.click(screen.queryByRole("menuitemradio", { name }) ?? screen.getByRole("menuitemcheckbox", { name }));
const heard = () => document.querySelector(".chips [aria-live]")!.textContent;
const checked = () =>
  [...document.querySelectorAll('.menu [aria-checked="true"] .mi-tx')].map((r) => r.firstChild!.textContent).filter((t) => t !== "All");

describe("the Filter menu", () => {
  it("names the agents under From agents, and shows who can open it in a group of its own", async () => {
    const { asked } = await open(NAMED);
    expect(rows("Who")).toEqual([
      "All",
      "Yours",
      "Shared with you",
      "From agents",
      "Claude Code, agent",
      "Codex, agent",
      "OpenCode, agent",
    ]);
    expect(rows("Access")).toEqual(["Only you", "Agents can read", "Public"]);
    expect(rows("Also")).toEqual(["Approved", "Archived"]);
    pick("Codex, agent");
    await waitFor(() => expect(asked().at(-1)?.get("agent")).toBe("codex"));
    expect(checked()).toEqual(["Codex"]);
    const line = document.querySelector(".lt-sub")!;
    await waitFor(() => expect(line.textContent).toBe("0 of 3 · Codex×Clear"));
    expect((await screen.findByText("Nothing from Codex.")).nextElementSibling?.textContent).toBe("Try another filter.");
    pick("From agents");
    expect(checked()).toEqual(["From agents"]);
  });

  it("lets the last choice win, says what that turned off, and keeps the agent's name", async () => {
    const { asked } = await open(NAMED);
    pick("Codex, agent");
    pick(/^Agents can read/);
    pick(/^Public/);
    expect(heard()).toBe("");
    pick(/^Only you/);
    expect(heard()).toBe("Agents can read and Public are off.");
    expect(checked()).toEqual(["Codex", "Only you"]);
    await waitFor(() => expect(asked().at(-1)?.get("also")).toBe("only_you"));
    expect(await screen.findByText("Nothing found.")).toBeTruthy();
    pick("Shared with you");
    expect(heard()).toBe("Only you is off.");
    pick("Yours");
    expect(heard()).toBe("");
  });

  it("drops the computer for Yours, which is on none", async () => {
    const { asked } = await open(NAMED);
    pick("vm0");
    await waitFor(() => expect(asked().at(-1)?.get("machine")).toBe("m1"));
    pick("Yours");
    await waitFor(() => expect([asked().at(-1)?.get("who"), asked().at(-1)?.get("machine")]).toEqual(["yours", null]));
  });

  it("names no agent when there is only one", async () => {
    await open({ agents: ["codex"] });
    expect(rows("Who")).toHaveLength(4);
    expect(rows("Access")).toHaveLength(3);
  });

  it("offers neither filter where no server knows them", async () => {
    await open(OLDER);
    expect(rows("Who")).toHaveLength(4);
    expect(rows("Access")).toEqual(["Agents can read", "Public"]);
  });

  it("says of an older server beside a newer one that it can't, and never sends it the filter", async () => {
    const { services, asked } = await open(NAMED, OLDER);
    pick("Codex, agent");
    const work = screen.getByRole("region", { name: "Work" });
    expect(await within(work).findByText("This filter needs a newer server.")).toBeTruthy();
    expect(asked("https://work.example").some((q) => q.has("agent"))).toBe(false);
    // Its library isn't counted either.
    await waitFor(() => expect(document.querySelector(".lt-sub .cnt")?.textContent).toBe("0 of 3"));
    services.sources.stop();
  });

  it("names the agents of every server", async () => {
    const { services, asked } = await open({ agents: ["codex"] }, { agents: ["gemini"] });
    expect(rows("Who").slice(4)).toEqual(["Codex, agent", "Gemini, agent"]);
    pick(/^Only you/);
    await waitFor(() => expect(asked("https://work.example").at(-1)?.get("also")).toBe("only_you"));
    services.sources.stop();
  });
});
