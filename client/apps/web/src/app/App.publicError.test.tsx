import { screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { App } from "./App.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";

vi.mock("../features/hosted/ReportPage.tsx", () => ({
  default: () => {
    throw new Error("Failed to fetch dynamically imported module");
  },
}));

vi.mock("../features/hosted/CounterPage.tsx", () => ({
  default: () => {
    throw new Error("Failed to fetch dynamically imported module");
  },
}));

describe("public lazy routes", () => {
  it.each(["/report", "/report/counter"])("stay inside the error boundary at %s", async (path) => {
    history.replaceState(null, "", path);
    const error = vi.spyOn(console, "error").mockImplementation(() => undefined);
    renderWith(<App />, makeServices({}).services);
    expect(await screen.findByText("This page didn't load. Check your connection, then reload.")).toBeTruthy();
    expect(screen.getByRole("button", { name: "Reload" })).toBeTruthy();
    error.mockRestore();
  });
});
