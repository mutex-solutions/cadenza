import { noteServer } from "@cadenza/app-state/test/notes";
import { screen, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { keepUnsentNote } from "../../../app/keptNotes.ts";
import { navigate } from "../../../app/router.tsx";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import EditScreen from "./EditScreen.tsx";
// Both editors, loaded with the file: their first load is not what a test here waits for.
import "./NotePage.tsx";
import "../editor/CanvasEditor.tsx";
import { made } from "./test/fakeEditor.ts";
import { noTyping } from "./typedAhead.ts";

vi.mock("./loadEditor.ts", () => ({ loadEditor: () => import("./test/fakeEditor.ts") }));

const other = { id: "other.example", name: "Other", url: "https://other.example", addedAt: 1 };

it("opens the note page on this server without waiting for what it can do", async () => {
  const server = noteServer();
  // The page asks whether drawings can go in; the answer never comes here.
  const { services } = makeServices(
    {},
    {
      fetch: (input, init) =>
        new URL(String(input), "http://x").pathname === "/api/v1/version" ? new Promise<never>(() => undefined) : server.fetch(input, init),
    },
  );
  const before = made.length;
  renderWith(<EditScreen />, services);
  await waitFor(() => expect(made.length).toBe(before + 1));
  expect(screen.queryByRole("button", { name: "Publish" })).toBeNull();
});

it("opens the note page on another source that keeps notes by itself", async () => {
  const server = noteServer();
  const { services } = makeServices({}, { fetch: server.fetch });
  const before = made.length;
  renderWith(<EditScreen />, { ...services, source: other });
  await waitFor(() => expect(made.length).toBe(before + 1));
});

it("keeps drafts and Publish for another source whose server is older: it would publish where a newer one keeps", async () => {
  const { services, f } = makeServices({
    "GET /api/v1/version": () => ({ body: { server: "0.3.4", features: ["editing"] } }),
    "GET /api/v1/access": () => ({ body: { level: 2, new_readers: 0 } }),
  });
  const before = made.length;
  renderWith(<EditScreen />, { ...services, source: other });
  expect(await screen.findByRole("button", { name: "Publish" })).toBeTruthy();
  expect(made.length).toBe(before);
  expect(f.calls.some((c) => c.url.includes("keep=true"))).toBe(false);
});

it("opens nothing while that source can't say what it can do, and asks again", async () => {
  let down = true;
  const { services } = makeServices({
    "GET /api/v1/version": () => {
      if (down) throw new TypeError("network");
      return { body: { server: "0.3.5", features: ["notes"] } };
    },
  });
  const before = made.length;
  renderWith(<EditScreen />, { ...services, source: other });
  expect(await screen.findByText(/Couldn't reach Other\./)).toBeTruthy();
  expect(made.length).toBe(before);
  down = false;
  screen.getByRole("button", { name: "Try again" }).click();
  await waitFor(() => expect(made.length).toBe(before + 1));
});

/** A note of other.example with words here that the server did not get. */
const wrote = (artifactId: string) =>
  keepUnsentNote("e1", {
    scope: other.id,
    note: `a:${artifactId}`,
    kept: {
      text: { title: "Plan", body: "words that wait", files: [] },
      state: { newId: "d_1", artifactId, revision: 0, baseVersion: 1, base: { title: "Plan", body: "", files: [] } },
    },
    at: 1,
  });

it("opens a note whose words wait here, while its source can't be reached", async () => {
  const sent: string[] = [];
  /** It answers what it is, and how often it was asked since. */
  const back = { on: false, asked: 0 };
  const { services } = makeServices(
    {},
    {
      fetch: async (input, init) => {
        const { pathname } = new URL(String(input), "http://x");
        if (init?.method && init.method !== "GET") sent.push(`${init.method} ${pathname}`);
        if (back.on && pathname === "/api/v1/version") {
          back.asked++;
          return Response.json({ server: "0.3.4", features: ["editing"] });
        }
        throw new TypeError("network");
      },
    },
  );
  expect(wrote("t1")).toBeTruthy();
  const before = made.length;
  renderWith(<EditScreen id="t1" />, { ...services, source: other });
  await waitFor(() => expect(made.length).toBe(before + 1));
  expect(made.at(-1)?.text()).toContain("words that wait");
  // It comes back as an older version, which would publish them.
  sent.length = 0;
  back.on = true;
  (await screen.findByRole("button", { name: /Try again/ })).click();
  await waitFor(() => expect(back.asked).toBeGreaterThan(0));
  expect(await screen.findByRole("button", { name: /Not saved/ })).toBeTruthy();
  expect(sent).toEqual([]);
  localStorage.clear();
});

it("asks to try again for another note of that source", async () => {
  const { services } = makeServices({
    "GET /api/v1/version": () => {
      throw new TypeError("network");
    },
  });
  wrote("t1");
  renderWith(<EditScreen id="t2" />, { ...services, source: other });
  expect(await screen.findByText(/Couldn't reach Other\./)).toBeTruthy();
  localStorage.clear();
});

const theirs = { role: "view", owner: { id: "", handle: "long", name: "Long", server: "" }, people: [], links: [], copies: [] };

it("opens somebody else's note to read, where its writing address was opened", async () => {
  history.replaceState(null, "", "/a/t1/edit");
  const server = noteServer();
  const { services } = makeServices(
    {},
    {
      fetch: async (input, init) => {
        const path = new URL(String(input), "http://x").pathname;
        if (path === "/api/v1/version") return Response.json({ features: ["share", "notes"] });
        if (path === "/api/v1/artifacts/t1/sharing") return Response.json(theirs);
        return server.fetch(input, init);
      },
    },
  );
  const before = made.length;
  renderWith(<EditScreen id="t1" />, services);
  await waitFor(() => expect(location.pathname).toBe("/a/t1"));
  expect(made.length).toBe(before);
  history.replaceState(null, "", "/");
});

it("gives the page's keys back when that source can't be reached, unless something was typed", async () => {
  const { services } = makeServices({
    "GET /api/v1/version": () => {
      throw new TypeError("network");
    },
  });
  const field = () => document.querySelector<HTMLTextAreaElement>("body > textarea");
  const at = (id: string) => {
    navigate(`/sources/other.example/a/${id}/edit`);
    expect(document.activeElement).toBe(field());
  };
  at("t_1");
  const first = renderWith(<EditScreen id="t_1" />, { ...services, source: other });
  expect(await screen.findByText(/Couldn't reach Other\./)).toBeTruthy();
  expect(field()).toBeNull();
  first.unmount();
  at("t_2");
  field()!.value = "words";
  renderWith(<EditScreen id="t_2" />, { ...services, source: other });
  expect(await screen.findByText(/Couldn't reach Other\./)).toBeTruthy();
  expect(field()?.value).toBe("words");
  noTyping();
});
