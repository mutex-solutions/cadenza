import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AppConsent } from "./AppConsent.tsx";

describe("AppConsent", () => {
  it("names the server and signs the app in only when the person agrees", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const go = vi.fn();
    const { services, f } = makeServices({ "POST /v1/auth/app/code": () => ({ body: { url: "cadenza://signin?code=k" } }) });
    renderWith(<AppConsent go={go} onCancel={() => {}} />, services);
    expect(screen.getByText(location.host)).toBeTruthy();
    expect(screen.getByText("the Cadenza app on this device")).toBeTruthy();
    expect(f.of("POST", "/v1/auth/app/code")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Sign in the app" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("cadenza://signin?code=k"));
    expect(f.of("POST", "/v1/auth/app/code")[0]!.body).toEqual({ challenge: "ch", redirect: "cadenza://signin" });
  });
});
