import { fireEvent, screen, waitFor, within } from "@testing-library/react";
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
    expect((await choice("Smaller files")).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(await choice("Keep sharp"));
    expect(await screen.findByText("New PNG pictures stay sharp")).toBeTruthy();
    expect((await choice("Keep sharp")).getAttribute("aria-checked")).toBe("true");
    expect(f.of("POST", "/api/v1/pictures")[0]?.body).toEqual({ keep_sharp: true });
  });

  it("holds for an upload that can't ask, over what the last upload heard", async () => {
    let answer: () => { status?: number; body: unknown } = () => ({ body: { keep_sharp: false } });
    const { client } = open({ "GET /api/v1/pictures": () => answer(), "POST /api/v1/pictures": (c) => ({ body: c.body }) });
    const shot = () => new File([pngBytes(pngChunk("IHDR"), pngChunk("IDAT"), pngChunk("IEND"))], "a.png", { type: "image/png" });
    expect((await toUploadItems([shot()], fakeConverter, client))[0]!.type).toBe("image/webp");
    await screen.findByText(/Small text can get blurry/);
    fireEvent.click(await choice("Keep sharp"));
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
    expect((await choice("Keep sharp")).getAttribute("aria-checked")).toBe("true");
  });

  it("keeps the old choice when saving fails, and says why", async () => {
    open({
      "GET /api/v1/pictures": () => ({ body: { keep_sharp: true } }),
      "POST /api/v1/pictures": () => ({ status: 503, body: { error: { kind: "unavailable", message: "The database is busy" } } }),
    });
    await screen.findByText(/stay as sharp as they are/);
    fireEvent.click(await choice("Smaller files"));
    expect(await screen.findByText(/The database is busy/)).toBeTruthy();
    expect((await choice("Keep sharp")).getAttribute("aria-checked")).toBe("true");
  });

  it("isn't listed on a server from before the choice", async () => {
    const { services, f } = makeServices(settingsRoutes(version()));
    renderWith(<SettingsPage params={{}} />, services);
    await waitFor(() => expect(f.of("GET", "/api/v1/version")).not.toHaveLength(0));
    expect(await screen.findByRole("link", { name: /^Sharing/ })).toBeTruthy();
    expect(screen.queryByRole("link", { name: /^Pictures/ })).toBeNull();
  });
});
