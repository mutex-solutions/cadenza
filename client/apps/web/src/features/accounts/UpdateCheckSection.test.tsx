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
