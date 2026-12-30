import { fireEvent, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { AppConsent } from "./AppConsent.tsx";

describe("AppConsent", () => {
  it("names the server and signs the app in only when the person agrees", async () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza%3A%2F%2Fsignin");
    const go = vi.fn();
    const { services, f } = makeServices({ "POST /api/v1/auth/app/code": () => ({ body: { url: "cadenza://signin?code=k" } }) });
    renderWith(<AppConsent go={go} onCancel={() => {}} />, services);
    expect(screen.getByText(location.host)).toBeTruthy();
    expect(screen.getByText("the Cadenza app on this device")).toBeTruthy();
    expect(f.of("POST", "/api/v1/auth/app/code")).toHaveLength(0);
    fireEvent.click(screen.getByRole("button", { name: "Sign in the app" }));
    await waitFor(() => expect(go).toHaveBeenCalledWith("cadenza://signin?code=k"));
    expect(f.of("POST", "/api/v1/auth/app/code")[0]!.body).toEqual({ challenge: "ch", redirect: "cadenza://signin" });
  });

  it("says so when the development app asked", () => {
    history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=cadenza-dev%3A%2F%2Fsignin%3Fstate%3Ds");
    const { services } = makeServices({});
    renderWith(<AppConsent go={() => {}} onCancel={() => {}} />, services);
    expect(screen.getByText("the Cadenza Dev app on this device")).toBeTruthy();
  });

  it("names the web app's origin when a web app on another origin asked", async () => {
    history.replaceState(
      null,
      "",
      "/signin?app_challenge=ch&app_redirect=" + encodeURIComponent("https://web.example.org/sources/callback?state=s"),
    );
    const { services } = makeServices({});
    renderWith(<AppConsent go={() => {}} onCancel={() => {}} />, services);
    expect(screen.getByRole("heading").textContent).toBe("Use this server from https://web.example.org?");
    expect(screen.getAllByText("https://web.example.org").length).toBeGreaterThan(0);
  });

  it("names a web app on this host too, but not this server's own link to the phone app", () => {
    const { services } = makeServices({});
    const heading = (redirect: string) => {
      history.replaceState(null, "", "/signin?app_challenge=ch&app_redirect=" + encodeURIComponent(redirect));
      const { unmount } = renderWith(<AppConsent go={() => {}} onCancel={() => {}} />, services);
      const said = screen.getByRole("heading").textContent;
      unmount();
      return said;
    };
    const { host, origin } = location;
    expect(heading(`${origin}/sources/callback?state=s`)).toBe(`Use this server from ${origin}?`);
    expect(heading(`https://${host}/sources/callback?state=s`)).toBe(`Use this server from https://${host}?`);
    expect(heading(`${origin}/app/signin?state=s`)).toBe("Sign in the app?");
  });
});
