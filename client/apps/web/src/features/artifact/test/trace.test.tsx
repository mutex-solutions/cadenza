// The trace of an artifact: its row in the ⋯ menu for the owner only, and the dialog with its lines.
import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { traceWords } from "@cadenza/app-state";
import type { ArtifactSharing, Trace, TraceLine } from "@cadenza/app-transport/api";
import domain from "../../../../../../../internal/domain/librarydomain/trace.go?raw";
import type { Routes } from "../../../app/test/helpers.tsx";
import { openArtifact, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => import("./idleViewer.ts"));

const TRACE = "/api/v1/artifacts/t1/trace";
const VERSION = "GET /api/v1/version";
const long = { id: "long", handle: "long", name: "Long", server: "c.test" };
const mai = { id: "mai", handle: "mai", name: "Mai", server: "c.test" };
const sharing: ArtifactSharing = { role: "owner", owner: long, people: [], copies: [], links: [] };
const line = (seq: number, extra: Partial<TraceLine> = {}): TraceLine => ({
  seq,
  at: Date.now(),
  by_kind: "person",
  person: mai,
  action: "commented",
  ...extra,
});

function routes(page: (before: string | null) => { status?: number; body?: Trace }): Routes {
  return {
    [VERSION]: () => ({ body: { features: ["share"] } }),
    [`GET ${TRACE}`]: ({ url }) => page(new URL(url, "http://x").searchParams.get("before")),
    "GET /api/v1/artifacts/t1/sharing": () => ({ body: sharing }),
  };
}

async function menu() {
  fireEvent.click(await screen.findByRole("button", { name: "More" }));
  return screen.findByRole("menu", { name: "More" });
}
const row = () => screen.queryByRole("menuitem", { name: /^Trace/ });
async function openTrace() {
  await menu();
  await waitFor(() => expect(row()).toBeTruthy());
  fireEvent.click(row()!);
  return screen.findByRole("dialog", { name: /^Trace of/ });
}

describe("the row in the menu", () => {
  it("is not there on a server that doesn't name sharing, which isn't asked for a trace", async () => {
    const { f } = openArtifact(threadView("t1"), { ...routes(() => ({ body: { lines: [] } })), [VERSION]: () => ({ body: {} }) });
    await menu();
    await waitFor(() => expect(f.of("GET", "/api/v1/version")).not.toHaveLength(0));
    await new Promise((done) => setTimeout(done));
    expect(row()).toBeNull();
    expect(f.of("GET", TRACE)).toHaveLength(0);
  });

  it("is not there for somebody the artifact is shared with: the server finds them no trace", async () => {
    const { f } = openArtifact(
      threadView("t1"),
      routes(() => ({ status: 404 })),
    );
    await menu();
    await waitFor(() => expect(f.of("GET", TRACE)).toHaveLength(1));
    await new Promise((done) => setTimeout(done));
    expect(row()).toBeNull();
  });
});

describe("the trace", () => {
  it("names the invited person's agent when it opened the artifact", async () => {
    openArtifact(
      threadView("t1"),
      routes(() => ({ body: { lines: [line(1, { by_kind: "agent", agent: "Codex", action: "opened" })] } })),
    );
    expect((await within(await openTrace()).findByRole("listitem")).textContent).toMatch(/Codex.*agent of Mai.*opened it/);
  });
  it("shows who did what, with the time, and calls you You", async () => {
    openArtifact(
      threadView("t1"),
      routes(() => ({ body: { lines: [line(2), line(1, { person: long, action: "person_removed", about: mai })] } })),
    );
    const dialog = await openTrace();
    const items = await within(dialog).findAllByRole("listitem");
    expect(items.map((i) => i.textContent?.replace(/^\d\d:\d\d/, "at "))).toEqual(["at Mai commented", "at You removed Mai"]);
    expect(within(dialog).getByRole("heading", { level: 3 }).textContent).toMatch(/^Today, /);
    expect(within(dialog).queryByRole("button", { name: "Show earlier" })).toBeNull();
  });

  it("reads earlier lines on a press and goes on from the first of them", async () => {
    let fail = true;
    openArtifact(
      threadView("t1"),
      routes((before) => {
        if (!before) return { body: { lines: [line(9)], next: 9 } };
        expect(before).toBe("9");
        if (fail) return { status: 500 };
        return { body: { lines: [line(8, { action: "renamed" }), line(7)] } };
      }),
    );
    const dialog = await openTrace();
    fireEvent.click(await within(dialog).findByRole("button", { name: "Show earlier" }));
    expect(await within(dialog).findByRole("alert")).toBeTruthy();
    expect(within(dialog).getAllByRole("listitem")).toHaveLength(1);
    fail = false;
    fireEvent.click(within(dialog).getByRole("button", { name: "Show earlier" }));
    await waitFor(() => expect(within(dialog).getAllByRole("listitem")).toHaveLength(3));
    expect(document.activeElement?.getAttribute("data-seq")).toBe("8");
    expect(within(dialog).queryByRole("button", { name: "Show earlier" })).toBeNull();
    expect(within(dialog).queryByRole("alert")).toBeNull();
  });

  it("says when it can't be read, and Try again reads it", async () => {
    let calls = 0;
    openArtifact(
      threadView("t1"),
      // The first call is the row's.
      routes(() => (++calls === 2 ? { status: 500 } : { body: { lines: [] } })),
    );
    const dialog = await openTrace();
    fireEvent.click(await within(dialog).findByRole("button", { name: "Try again" }));
    expect(await within(dialog).findByText(/^No activity yet/)).toBeTruthy();
  });

  it("has words for every action the server records", () => {
    const actions = [...domain.matchAll(/^\tTrace\w+\s+= "(\w+)"/gm)].map((m) => m[1]!);
    expect(actions.length).toBeGreaterThan(30);
    const say = traceWords({ sharing, posts: [], lines: [] });
    expect(actions.filter((action) => say(line(1, { action })).what.includes("no words for"))).toEqual([]);
  });
});
