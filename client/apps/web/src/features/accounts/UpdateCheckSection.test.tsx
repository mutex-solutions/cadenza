import { fireEvent, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { UpdateCheckSection } from "./UpdateCheckSection.tsx";

const PATH = "/api/v1/admin/update-check";
const PAGE = "https://github.com/mutex-solutions/cadenza/releases/tag/v0.4.1";

describe("UpdateCheckSection", () => {
  it("names a newer version, shows the request, and turns the check off", async () => {
    const { services, f } = makeServices({
      [`GET ${PATH}`]: () => ({
        body: {
          state: "on",
          request: ["GET https://updates.example", "X-Client-Version: 0.4.0"],
          last_at: Date.now(),
          last_result: "ok",
          new_version: "0.4.1",
          new_version_url: PAGE,
        },
      }),
      [`POST ${PATH}`]: () => ({ body: { state: "off" } }),
    });
    renderWith(<UpdateCheckSection />, services);
    expect((await screen.findByRole("link", { name: /Version 0\.4\.1 is out/ })).getAttribute("href")).toBe(PAGE);
    expect(screen.getByText("Last request: now · answered")).toBeTruthy();
    expect(screen.getByText(/X-Client-Version: 0\.4\.0/)).toBeTruthy();
    fireEvent.click(screen.getByRole("switch", { name: "Ask for the newest version once a day" }));
    expect(await screen.findByText("No request yet")).toBeTruthy();
    expect(f.of("POST", PATH)[0]?.body).toEqual({ on: false });
    expect(screen.queryByText(/is out/)).toBeNull();
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("false");
  });

  it("says when the first request leaves, with the switch, until it left", async () => {
    let first = new Date(2099, 0, 5, 9, 5).getTime();
    const { services } = makeServices({ [`GET ${PATH}`]: () => ({ body: { state: "on", first_at: first, request: ["GET x"] } }) });
    const { unmount } = renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText("Begins on 5 Jan 2099, 09:05. Nothing has been sent yet.")).toBeTruthy();
    expect(screen.getByRole("switch").getAttribute("aria-checked")).toBe("true");
    unmount();
    first = Date.now() - 1000;
    renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText("Begins within minutes. Nothing has been sent yet.")).toBeTruthy();
  });

  it.each([
    ["Yes", true, "on"],
    ["No", false, "off"],
  ])("asks a server's admin first where it is off by default: %s", async (answer, on, state) => {
    const { services, f } = makeServices({
      [`GET ${PATH}`]: () => ({ body: { state: "ask" } }),
      [`POST ${PATH}`]: () => ({ body: { state } }),
    });
    renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText("Nothing is sent until an admin says yes.")).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: answer }));
    expect((await screen.findByRole("switch")).getAttribute("aria-checked")).toBe(String(on));
    expect(f.of("POST", PATH)[0]?.body).toEqual({ on });
    expect(screen.queryByRole("button", { name: answer })).toBeNull();
  });

  it.each([
    ["env_off", /CADENZA_UPDATE_CHECK or DO_NOT_TRACK/],
    ["log", /CADENZA_UPDATE_CHECK=log/],
    ["no_key", /This build never asks/],
  ])("has no switch in the state %s and says why", async (state, why) => {
    const { services } = makeServices({ [`GET ${PATH}`]: () => ({ body: { state } }) });
    renderWith(<UpdateCheckSection />, services);
    expect(await screen.findByText(why)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
