import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { pngBytes, pngChunk } from "@cadenza/app-state/test/png";
import { describe, expect, it } from "vitest";
import { toUploadItems } from "../../../app/uploads.ts";
import { fakeConverter, makeServices, renderWith, type Routes } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

const version = (features?: string[]): Routes => ({
  "GET /api/v1/version": () => ({
    body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, features },
  }),
});
const open = (routes: Routes) => {
  const { services, f } = makeServices(settingsRoutes({ ...version(["pictures"]), ...routes }));
  renderWith(<SettingsPage params={{ "*": "pictures" }} />, services);
  return Object.assign(f, { client: services.client });
};
const choice = async (name: string) => within(await screen.findByRole("radiogroup", { name: "Pictures" })).getByRole("radio", { name });

describe("Settings → Pictures", () => {
  it("shows the account's choice and saves another", async () => {
    const f = open({
      "GET /api/v1/pictures": () => ({ body: { keep_sharp: false } }),
      "POST /api/v1/pictures": (c) => ({ body: c.body }),
    });
    await screen.findByText(/Small text can get blurry/);
    expect((await choice("Smaller")).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(await choice("Sharper"));
    expect(await screen.findByText("New PNG pictures stay sharp")).toBeTruthy();
    expect((await choice("Sharper")).getAttribute("aria-checked")).toBe("true");
    expect(f.of("POST", "/api/v1/pictures")[0]?.body).toEqual({ keep_sharp: true });
  });

  it("keeps focus without assuming a choice or writing when the answer arrives", async () => {
    const initial = Promise.withResolvers<void>();
    const f = open({
      "GET /api/v1/pictures": async () => {
        await initial.promise;
        return { body: { keep_sharp: true } };
      },
    });
    const small = await choice("Smaller");
    const sharp = await choice("Sharper");
    small.focus();
    expect(document.activeElement).toBe(small);
    expect([small.tabIndex, sharp.tabIndex]).toEqual([0, -1]);
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();
    await act(async () => initial.resolve());
    expect(sharp.getAttribute("aria-checked")).toBe("true");
    expect(document.activeElement).toBe(small);
    fireEvent.keyDown(small, { key: "ArrowRight" });
    expect(document.activeElement).toBe(sharp);
    expect(f.of("POST", "/api/v1/pictures")).toEqual([]);
  });

  it("doesn't save an early choice the account already has", async () => {
    const initial = Promise.withResolvers<void>();
    const f = open({
      "GET /api/v1/pictures": async () => {
        await initial.promise;
        return { body: { keep_sharp: false } };
      },
    });
    const small = await choice("Smaller");
    fireEvent.click(await choice("Sharper"));
    fireEvent.click(small);
    expect(small.getAttribute("aria-checked")).toBe("true");
    await act(async () => initial.resolve());
    expect(small.getAttribute("aria-checked")).toBe("true");
    expect(screen.getByRole("radiogroup", { name: "Pictures" }).hasAttribute("aria-busy")).toBe(false);
    expect(f.of("POST", "/api/v1/pictures")).toEqual([]);
  });

  it("drops an early choice if the read fails and offers a fresh read", async () => {
    const initial = Promise.withResolvers<void>();
    let reads = 0;
    const f = open({
      "GET /api/v1/pictures": async () => {
        await initial.promise;
        if (++reads > 1) return { body: { keep_sharp: false } };
        return { status: 503, body: { error: { kind: "unavailable", message: "The database is busy" } } };
      },
    });
    const sharp = await choice("Sharper");
    fireEvent.click(sharp);
    expect(sharp.getAttribute("aria-checked")).toBe("true");
    await act(async () => initial.resolve());
    expect(screen.getByText(/The database is busy/)).toBeTruthy();
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "Try again" }));
    await screen.findByText(/Small text can get blurry/);
    expect(f.of("POST", "/api/v1/pictures")).toEqual([]);
  });

  it("takes the opposite arrow while the first save waits, and sends only one choice at a time", async () => {
    const initial = Promise.withResolvers<void>();
    const refresh = Promise.withResolvers<void>();
    const first = Promise.withResolvers<void>();
    const last = Promise.withResolvers<void>();
    let reads = 0;
    const writes: unknown[] = [];
    open({
      "GET /api/v1/pictures": async () => {
        const stale = ++reads > 1;
        await (stale ? refresh : initial).promise;
        return { body: { keep_sharp: stale } };
      },
      "POST /api/v1/pictures": async ({ body }) => {
        writes.push(body);
        await (writes.length === 1 ? first : last).promise;
        return { body };
      },
    });
    const small = await choice("Smaller");
    const sharp = await choice("Sharper");
    const group = screen.getByRole("radiogroup", { name: "Pictures" });
    expect(small.hasAttribute("disabled")).toBe(false);
    expect(group.getAttribute("aria-busy")).toBe("true");
    await act(async () => initial.resolve());
    fireEvent.focus(window);
    small.focus();
    fireEvent.keyDown(small, { key: "ArrowRight" });
    expect(document.activeElement).toBe(sharp);
    expect(sharp.getAttribute("aria-checked")).toBe("true");
    expect(group.getAttribute("aria-busy")).toBe("true");
    expect([small, sharp].some((r) => r.hasAttribute("disabled"))).toBe(false);
    fireEvent.keyDown(sharp, { key: "ArrowLeft" });
    expect(document.activeElement).toBe(small);
    expect(small.getAttribute("aria-checked")).toBe("true");
    await act(async () => refresh.resolve());
    expect(reads).toBe(2);
    expect(small.getAttribute("aria-checked")).toBe("true");
    expect(writes).toEqual([{ keep_sharp: true }]);
    await act(async () => first.resolve());
    expect(writes).toEqual([{ keep_sharp: true }, { keep_sharp: false }]);
    expect(screen.queryByText("New PNG pictures stay sharp")).toBeNull();
    expect(group.getAttribute("aria-busy")).toBe("true");
    expect(small.getAttribute("aria-checked")).toBe("true");
    await act(async () => last.resolve());
    expect(screen.getByText("New pictures are made smaller")).toBeTruthy();
    expect(group.hasAttribute("aria-busy")).toBe(false);
    expect(small.getAttribute("aria-checked")).toBe("true");
    expect([small.tabIndex, sharp.tabIndex]).toEqual([0, -1]);
    expect(document.activeElement).toBe(small);
  });

  it("returns to the last confirmed choice if the queued save fails", async () => {
    const first = Promise.withResolvers<void>();
    let writes = 0;
    open({
      "GET /api/v1/pictures": () => ({ body: { keep_sharp: false } }),
      "POST /api/v1/pictures": async ({ body }) => {
        if (++writes === 1) {
          await first.promise;
          return { body };
        }
        return { status: 503, body: { error: { kind: "unavailable", message: "The database is busy" } } };
      },
    });
    await screen.findByText(/Small text can get blurry/);
    fireEvent.click(await choice("Sharper"));
    fireEvent.click(await choice("Smaller"));
    await act(async () => first.resolve());
    expect(writes).toBe(2);
    expect(screen.getByText(/The database is busy/)).toBeTruthy();
    expect((await choice("Sharper")).getAttribute("aria-checked")).toBe("true");
  });

  it("holds for an upload that can't ask, over what the last upload heard", async () => {
    let answer: () => { status?: number; body: unknown } = () => ({ body: { keep_sharp: false } });
    const { client } = open({ "GET /api/v1/pictures": () => answer(), "POST /api/v1/pictures": (c) => ({ body: c.body }) });
    const shot = () => new File([pngBytes(pngChunk("IHDR"), pngChunk("IDAT"), pngChunk("IEND"))], "a.png", { type: "image/png" });
    expect((await toUploadItems([shot()], fakeConverter, client))[0]!.type).toBe("image/webp");
    await screen.findByText(/Small text can get blurry/);
    fireEvent.click(await choice("Sharper"));
    await screen.findByText("New PNG pictures stay sharp");
    answer = () => ({ status: 503, body: { error: { kind: "unavailable", message: "busy" } } });
    expect((await toUploadItems([shot()], fakeConverter, client))[0]!.type).toBe("image/png");
  });

  it("shows a choice made elsewhere when you come back to the tab", async () => {
    let keep_sharp = false;
    open({ "GET /api/v1/pictures": () => ({ body: { keep_sharp } }) });
    await screen.findByText(/Small text can get blurry/);
    keep_sharp = true;
    fireEvent.focus(window);
    await screen.findByText(/stay as sharp as they are/);
    expect((await choice("Sharper")).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps the old choice when saving fails, and says why", async () => {
    open({
      "GET /api/v1/pictures": () => ({ body: { keep_sharp: true } }),
      "POST /api/v1/pictures": () => ({ status: 503, body: { error: { kind: "unavailable", message: "The database is busy" } } }),
    });
    await screen.findByText(/stay as sharp as they are/);
    fireEvent.click(await choice("Smaller"));
    expect(await screen.findByText(/The database is busy/)).toBeTruthy();
    expect((await choice("Sharper")).getAttribute("aria-checked")).toBe("true");
  });

  it("isn't listed on a server from before the choice", async () => {
    const { services, f } = makeServices(settingsRoutes(version()));
    renderWith(<SettingsPage params={{}} />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/version")).not.toHaveLength(0));
    expect(await screen.findByRole("link", { name: /^Sharing/ })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^Pictures/ })).toBeNull();
  });
});
