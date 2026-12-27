import { fireEvent, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { RowMenu } from "./RowMenu.tsx";

const item = (author: string) => ({ id: "c_1", title: "Plan", author, status: "active", kind: "post" }) as unknown as LibraryItem;

afterEach(() => history.replaceState(null, "", "/"));

describe("a row's menu", () => {
  it("reports a copy someone sent you, through Shared with you", async () => {
    renderWith(<RowMenu item={item("shared")} />, makeServices({}).services);
    fireEvent.click(screen.getByRole("button"));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Report" }));
    expect(location.pathname + location.search).toBe("/shared?report=c_1");
  });

  it("takes a copy someone sent you out of the library, with Undo", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/version": () => ({ body: { features: ["remove-received"] } }),
      "DELETE /api/v1/shared/c_1": () => ({ body: {} }),
      "POST /api/v1/shared/c_1/undo": () => ({ body: {} }),
    });
    renderWith(<RowMenu item={item("shared")} />, services);
    fireEvent.click(screen.getByRole("button"));
    fireEvent.click(await screen.findByRole("menuitem", { name: "Remove from my library" }));
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("Removed “Plan” from your library"));
    expect(f.of("DELETE", "/api/v1/shared/c_1")).toHaveLength(1);
    services.toaster.undo();
    await waitFor(() => expect(services.toaster.getState()?.text).toBe("“Plan” is back"));
    expect(f.of("POST", "/api/v1/shared/c_1/undo")).toHaveLength(1);
  });

  it("lets you star and leave somebody else's artifact, and nothing only its owner does", async () => {
    const { services, f } = makeServices({ "POST /api/v1/artifacts/c_1/star": () => ({ body: {} }) });
    const theirs = { ...item("shared"), role: "edit", from: { id: "o_mai", handle: "mai", name: "Mai", server: "c.test" } };
    renderWith(<RowMenu item={theirs as LibraryItem} />, services);
    const open = async () => {
      fireEvent.click(screen.getByRole("button"));
      return (await screen.findAllByRole("menuitem")).map((m) => m.textContent);
    };
    const names = (await open()).join("|");
    expect(names).toMatch(/Star.*Copy link.*For people who already have access.*Leave/);
    expect(names).not.toMatch(/Share|Who can|Copy id|Archive|Report|Remove|Delete/);
    fireEvent.click(screen.getByRole("menuitem", { name: /^Star/ }));
    await waitFor(() => expect(f.of("POST", "/api/v1/artifacts/c_1/star")).toHaveLength(1));
    await open();
    fireEvent.click(screen.getByRole("menuitem", { name: "Leave" }));
    expect(location.pathname + location.search).toBe("/a/c_1?do=leave");
  });

  it("shows a person beside Only you and another sign once agents are allowed", async () => {
    const { services } = makeServices({});
    const drawn: string[] = [];
    for (const access of [
      { mode: "only_you", grants: 0, title_only: false },
      { mode: "only_you", grants: 0, title_only: true },
      { mode: "all", grants: 0 },
    ]) {
      const view = renderWith(<RowMenu item={{ ...item("owner"), kind: "canvas", canvas_version: 1, access } as LibraryItem} />, services);
      fireEvent.click(screen.getByRole("button"));
      const line = await screen.findByRole("menuitem", { name: /Agent access|Who can|Which agents/ });
      drawn.push(line.querySelector("svg")!.innerHTML);
      view.unmount();
    }
    expect(drawn[1]).toBe(drawn[2]);
    expect(drawn[0]).not.toBe(drawn[1]);
  });

  it("gives each action a sign of its own", async () => {
    const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { features: ["remove-received"] } }) });
    for (const [author, last] of [
      ["owner", /^Delete/],
      ["shared", /^Remove/],
    ] as const) {
      const view = renderWith(<RowMenu item={{ ...item(author), kind: "canvas" } as LibraryItem} />, services);
      fireEvent.click(screen.getByRole("button"));
      await screen.findByRole("menuitem", { name: last });
      const signs = screen.getAllByRole("menuitem").map((el) => el.querySelector("path")?.getAttribute("d"));
      expect(new Set(signs).size).toBe(signs.length);
      view.unmount();
    }
  });

  it("offers no Remove from my library on a server that can't, nor on your own work", async () => {
    for (const [author, features] of [
      ["shared", []],
      ["owner", ["remove-received"]],
    ] as const) {
      const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { features } }) });
      const asked = vi.spyOn(services.client, "call");
      const view = renderWith(<RowMenu item={item(author)} />, services);
      fireEvent.click(screen.getByRole("button"));
      await screen.findByRole("menuitem", { name: /Copy link/ });
      if (author === "shared") await waitFor(() => expect(asked).toHaveBeenCalledWith("version"));
      await Promise.all(asked.mock.results.map((r) => r.value as Promise<unknown>));
      await waitFor(() => expect(screen.queryByRole("menuitem", { name: "Remove from my library" })).toBeNull());
      view.unmount();
    }
  });

  it("offers no Report on your own work", async () => {
    renderWith(<RowMenu item={item("owner")} />, makeServices({}).services);
    fireEvent.click(screen.getByRole("button"));
    await screen.findByRole("menuitem", { name: /Copy link/ });
    expect(screen.queryByRole("menuitem", { name: "Report" })).toBeNull();
  });
});
