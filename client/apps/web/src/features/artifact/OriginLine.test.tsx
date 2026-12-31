import { act, fireEvent, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, onTestFinished, vi } from "vitest";
import { makeServices, renderWith, threadView, type Routes } from "../../app/test/helpers.tsx";
import { OriginLine } from "./OriginLine.tsx";

const WORK = "https://work.example";
const ORIGINAL = `${WORK}/api/v1/threads/t_o`;
const copy = { sender: "Me", fingerprint: "f", title: "Plan", version: 3, opened_at: 1, source: WORK, artifact_id: "t_o" };
const post = (seq: number, question_only = false) => ({ id: `p${seq}`, seq, title: "", attachments: [], created_at: 1, question_only });
/** The original with n posts; `asked` is a question between its versions. */
const at = (n: number, asked = 0) => ({
  body: threadView("t_o", { posts: Array.from({ length: n }, (_, i) => post(i + 1, i + 1 === asked)) }),
});

/** Shows the line with Work and Other in the list, Other signed in and Work signed in or not. */
function show(origin: Parameters<typeof OriginLine>[0]["origin"], routes: Routes = {}, signedIn = true) {
  const added = (name: string) => ({ id: `${name.toLowerCase()}.example`, name, url: `https://${name.toLowerCase()}.example`, addedAt: 1 });
  localStorage.setItem("cadenza.sources", JSON.stringify([added("Work"), added("Other")]));
  localStorage.setItem("cadenza.source-token.other.example", "ref-other");
  if (signedIn) localStorage.setItem("cadenza.source-token.work.example", "ref-work");
  const made = makeServices({
    "GET /api/v1/version": () => ({ body: { mode: "public" } }),
    [`POST ${WORK}/api/v1/auth/app/token`]: () => ({ body: { access_token: "for-work", refresh_token: "r", expires: 9e12 } }),
    "POST https://other.example/api/v1/auth/app/token": () => ({ body: { access_token: "for-other", refresh_token: "r", expires: 9e12 } }),
    ...routes,
  });
  onTestFinished(() => {
    made.services.sources.stop();
    expect(made.services.sources.scope("other.example")).toBeUndefined();
  });
  act(() => {
    made.services.sources.setEnabled(true, "local");
    made.services.sources.start();
  });
  renderWith(<OriginLine origin={origin} />, made.services);
  return { ...made, asked: () => made.f.calls.filter((c) => c.url.includes("/api/v1/threads/")) };
}

beforeEach(() => {
  localStorage.clear();
  history.replaceState(null, "", "/a/t_copy");
});

describe("where an opened artifact came from", () => {
  it("says the original's version now, asked on its own source with that source's sign-in only", async () => {
    const { asked } = show(copy, { [`GET ${ORIGINAL}`]: () => at(5, 2) });
    // Numbered like the original's own tabs: the question is no version.
    expect(await screen.findByText(/Copy from Work · v2, original now v4/)).toBeTruthy();
    expect(asked().map((c) => c.url)).toEqual([ORIGINAL]);
    expect(new Headers(asked()[0]?.headers).get("Authorization")).toBe("Bearer for-work");
    fireEvent.click(screen.getByRole("button", { name: "Open original" }));
    expect(location.pathname).toBe("/sources/work.example/a/t_o");
  });

  it("says when the original is gone, with nothing to open", async () => {
    show(copy, { [`GET ${ORIGINAL}`]: () => ({ status: 404, body: { error: { kind: "not_found", message: "no artifact" } } }) });
    expect(await screen.findByText("Copy from Work · v3 · original no longer available")).toBeTruthy();
    expect(screen.queryByRole("button")).toBeNull();
  });

  it("asks nobody while its source is signed out, and offers to sign in", async () => {
    const { services, asked } = show(copy, {}, false);
    const signIn = vi.spyOn(services.sources.full, "signIn").mockResolvedValue();
    fireEvent.click(await screen.findByRole("button", { name: "Sign in to Work to open the original" }));
    expect(signIn).toHaveBeenCalledWith("work.example");
    expect(asked()).toEqual([]);
  });

  it("asks nobody about a source that isn't in your list", async () => {
    const { asked } = show({ ...copy, source: "https://gone.example" });
    expect(await screen.findByText("Copy from gone.example · v3")).toBeTruthy();
    await waitFor(() => expect(screen.queryByRole("button")).toBeNull());
    expect(asked()).toEqual([]);
  });

  it("finds an original on this server itself", async () => {
    show({ ...copy, source: location.origin }, { "GET /api/v1/threads/t_o": () => at(4) });
    expect(await screen.findByText(/Copy from Home · v3, original now v4/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Open original" }));
    expect(location.pathname).toBe("/a/t_o");
  });
});
