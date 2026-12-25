// An earlier version put back from the version list, on your canvases and agents' work.
import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { ThreadView } from "@cadenza/app-transport/api";
import type { Routes } from "../../../app/test/helpers.tsx";
import { openArtifact, ownView, threadView } from "./setup.tsx";

vi.mock("@cadenza/viewer", () => ({
  loadThrough: () => undefined,
  renderPost: (el: HTMLElement) => ({ element: el, pickSpot: async () => null, cancelPick() {}, setMarkers() {}, show() {}, destroy() {} }),
}));

const PATH = "/api/v1/artifacts/t1/put-back";
const can: Routes = { "GET /api/v1/version": () => ({ body: { features: ["put-back"] } }) };

function versions(view: ThreadView, n: number): ThreadView {
  const post = view.posts[0]!;
  const posts = Array.from({ length: n }, (_, i) => ({ ...post, id: `p_${i + 1}`, seq: i + 1, title: view.thread.title, attachments: [] }));
  return { ...view, posts, thread: { ...view.thread, posts: n } };
}
const tab = (name: string) => screen.getByRole("tab", { name });
const button = () => screen.queryByRole("button", { name: "Put this version back" });

describe("Put this version back", () => {
  it.each([
    ["your canvas", ownView("canvas")],
    ["an agent's artifact", threadView("t1")],
  ])("adds the earlier version of %s as a new one and shows it", async (_, base) => {
    const { f, update } = openArtifact(versions(base, 2), {
      ...can,
      [`POST ${PATH}`]: () => {
        const after = versions(base, 3);
        after.posts[2]!.restored_from = 1;
        update(after);
        return { body: { artifact_id: "t1", post_id: "p_3", version: 3 } };
      },
    });
    await screen.findByRole("tablist", { name: "Versions" });
    expect(screen.queryByText("This is an older version.")).toBeNull();
    fireEvent.click(tab("Version 1"));
    fireEvent.click(await screen.findByRole("button", { name: "Put this version back" }));
    const back = await screen.findByRole("tab", { name: "Version 3 · restored from version 1" });
    expect(back.getAttribute("aria-selected")).toBe("true");
    expect(f.of("POST", PATH).map((c) => c.body)).toEqual([{ version: 1, base_version: 2 }]);
    expect(await screen.findByText("Version 1 is back as version 3")).toBeTruthy();
    expect(button()).toBeNull();
    expect(screen.getAllByRole("tab")).toHaveLength(3);
  });

  it("changes nothing when something newer came meanwhile, says so and shows it in the list", async () => {
    const view = ownView("canvas");
    const { update } = openArtifact(versions(view, 2), {
      ...can,
      [`POST ${PATH}`]: () => {
        update(versions(view, 3));
        return { status: 409, body: { error: { kind: "conflict", message: "newer", artifact_id: "t1" } } };
      },
    });
    await screen.findByRole("tablist", { name: "Versions" });
    fireEvent.click(tab("Version 1"));
    fireEvent.click(await screen.findByRole("button", { name: "Put this version back" }));
    expect((await screen.findByRole("alert")).textContent).toContain("Something newer was added meanwhile");
    await waitFor(() => expect(tab("Version 3")).toBeTruthy());
    expect(tab("Version 1").getAttribute("aria-selected")).toBe("true");
    fireEvent.click(tab("Version 2"));
    await waitFor(() => expect(screen.queryByRole("alert")).toBeNull());
  });

  it("is counted without the questions between, under the title as in the tabs", async () => {
    const view = versions(threadView("t1"), 4);
    view.posts[1] = { ...view.posts[1]!, title: "Blue or green?", question_only: true };
    view.posts[3]!.restored_from = 1;
    openArtifact(view, can);
    await screen.findByRole("tab", { name: "Version 3 · restored from version 1" });
    const line = () => document.querySelector(".cz-tempo")?.textContent;
    expect(line()).toMatch(/version 3( of 3)? ·/i);
    fireEvent.click(tab("? Blue or green?"));
    expect(line()).toMatch(/version 1 of 3 ·/i);
    fireEvent.click(tab("Version 1"));
    expect(line()).toMatch(/version 1 of 3 ·/i);
  });

  it("is not offered by a server that can't", async () => {
    const { f } = openArtifact(versions(ownView("canvas"), 2), { "GET /api/v1/version": () => ({ body: {} }) });
    await screen.findByRole("tablist", { name: "Versions" });
    fireEvent.click(tab("Version 1"));
    expect(screen.getByText("This is an older version.")).toBeTruthy();
    await waitFor(() => expect(f.of("GET", "/api/v1/version")).not.toHaveLength(0));
    expect(button()).toBeNull();
  });
});
