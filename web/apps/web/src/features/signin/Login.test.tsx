import { screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { Login } from "./Login.tsx";

describe("password sign-in page", () => {
  it("says Sign in on the heading and button", () => {
    const { services } = makeServices({});
    renderWith(<Login setup={false} onDone={() => {}} />, services);
    expect(screen.getByRole("heading", { name: "Sign in" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Sign in" })).toBeTruthy();
  });
});
