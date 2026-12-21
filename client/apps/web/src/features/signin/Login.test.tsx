import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { Login } from "./Login.tsx";
import { onServerComputer } from "./where.ts";

describe("password sign-in page", () => {
  it("says Sign in on the heading and button", () => {
    const { services } = makeServices({});
    renderWith(<Login setup={false} onDone={() => {}} />, services);
    expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
  });
});

describe("first-run setup page", () => {
  it("says the length up front and where the setup token is", () => {
    const { services } = makeServices({});
    renderWith(<Login setup onDone={() => {}} />, services);
    expect(screen.getByText("At least 10 characters.")).toBeTruthy();
    // Tests run at localhost: the server's own computer.
    expect(screen.getByText(/Not needed here/)).toBeTruthy();
  });

  it("knows the server's own computer by its loopback address", () => {
    expect(onServerComputer("localhost")).toBe(true);
    expect(onServerComputer("127.0.0.1")).toBe(true);
    expect(onServerComputer("192.168.1.20")).toBe(false);
    expect(onServerComputer("studio.local")).toBe(false);
  });
});
