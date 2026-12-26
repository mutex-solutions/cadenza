import { screen, waitFor } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import LicencesPage from "./LicencesPage.tsx";
import SettingsPage from "./SettingsPage.tsx";
import { settingsRoutes } from "./test/fixtures.ts";

const inMode = (mode: string) =>
  makeServices(
    settingsRoutes({
      "GET /api/v1/version": () => ({
        body: { server: "1.2.3", api: 1, min_cli_version: "1", min_app_version: "1", setup_needed: false, mode },
      }),
    }),
  ).services;

describe("Open-source licences", () => {
  it("has a row under About that opens them", async () => {
    renderWith(<SettingsPage params={{ "*": "server" }} />, inMode("local"));
    const row = await screen.findByRole("link", { name: /^Open-source licences/ });
    expect(row.getAttribute("href")).toBe("/settings/licences");
    // The row above it spells the word the same way.
    expect(screen.getByText("Licence", { exact: true })).toBeTruthy();
  });

  it("shows THIRD_PARTY_LICENSES as it is", () => {
    renderWith(<LicencesPage />, inMode("local"));
    expect(screen.getByRole("heading", { level: 1, name: "Open-source licences" })).toBeTruthy();
    const text = document.querySelector(".set-licences")?.textContent ?? "";
    expect(text).toMatch(/^Third-party software and fonts in Cadenza\n/);
    expect(text).toContain("\nnpm react-dom@");
    expect(text).toContain("Permission is hereby granted, free of charge");
  });

  it.each([
    ["local", "/settings/server"],
    ["public", "/settings/account"],
  ])("goes back to the section with About in %s mode", async (mode, to) => {
    renderWith(<LicencesPage />, inMode(mode));
    await waitFor(() => expect(screen.getByRole("link", { name: "Settings" }).getAttribute("href")).toBe(to));
  });
});
