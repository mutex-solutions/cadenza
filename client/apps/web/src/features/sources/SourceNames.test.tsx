// Matching names in a stored source list, including this browser's server.
import { fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { SYNC_OFF } from "@cadenza/app-state";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { setSyncChoice } from "../../app/settingsSync.ts";
import { RecentList } from "../library/RecentList.tsx";
import { SettingsSyncSection } from "../settings/SettingsSyncSection.tsx";
import { SourceBand } from "./SourceBand.tsx";
import { SourceList } from "./SourceList.tsx";
import { viewOf } from "./sourceModel.ts";

const other = { id: "now.test:9090", name: "Home", url: "https://now.test:9090", addedAt: 1 };
const work = { id: "work.test", url: "https://work.test", name: "Work", addedAt: 2 };
afterEach(() => setSyncChoice(SYNC_OFF));
function fixture() {
  const { services } = makeServices({});
  vi.spyOn(services.sources, "getState").mockReturnValue({
    ...services.sources.getState(),
    enabled: true,
    homeName: "Home",
    hostedOff: true,
    sources: [viewOf(other, { signedIn: false }), viewOf(work, { signedIn: true })],
  });
  return services;
}
it("names both recent links even in compact mode without changing their targets", () => {
  const services = fixture();
  for (const source of ["", other.id])
    services.recent.opened({
      kind: "artifact",
      title: "Plan",
      where: "Home",
      id: "a",
      source,
      url: `${source ? other.url : location.origin}/a/a`,
    });
  renderWith(<RecentList compact q="" />, services);
  expect(screen.getByRole("link", { name: /Home.*now.test:9090/ }).getAttribute("href")).toBe("/sources/now.test%3A9090/a/a");
  expect(screen.getByText(/now.test:9090/)).toBeTruthy();
  expect(screen.getByRole("link", { name: (s) => s.includes(location.host) })).toBeTruthy();
});
it("distinguishes sidebar choices", () => {
  renderWith(<SourceList />, fixture());
  expect(screen.getByRole("button", { name: /Home.*now.test:9090/ })).toBeTruthy();
});
it("keeps the signed-out address and status outside the narrow sync selector", () => {
  setSyncChoice({ ...SYNC_OFF, through: other.url });
  renderWith(<SettingsSyncSection say={() => {}} />, fixture());
  expect(screen.getByText(/now.test:9090.*signed out/, { selector: "small" })).toBeTruthy();
});

it("includes the host in a source band's fold button", () => {
  renderWith(
    <SourceBand id="home" name="Home" line={{ host: location.host, status: "ok", needs: 0, total: 0 }} onRetry={() => {}}>
      {() => null}
    </SourceBand>,
    fixture(),
  );
  expect(screen.getByRole("button", { name: (s) => s.includes(location.host) })).toBeTruthy();
});

it("keeps the same sync control when a keyboard choice no longer needs a hint", () => {
  setSyncChoice(SYNC_OFF);
  renderWith(<SettingsSyncSection say={() => {}} />, fixture());
  const pick = screen.getByLabelText<HTMLSelectElement>("Sync through");
  pick.focus();
  fireEvent.change(pick, { target: { value: work.url } });
  expect(screen.getByLabelText("Sync through")).toBe(pick);
  expect(document.activeElement).toBe(pick);
  expect(pick.value).toBe(work.url);
  expect(screen.queryByText(location.host, { selector: "small" })).toBeNull();
});

it("gives this server's row in the sidebar its address too", () => {
  renderWith(<SourceList />, fixture());
  expect(screen.getByRole("button", { name: (s) => s.startsWith("Home") && s.includes(location.host) })).toBeTruthy();
});

it("names the address on the button that removes a namesake's recent entry", () => {
  const services = fixture();
  services.recent.opened({ kind: "artifact", title: "Plan", where: "Home", id: "a", source: other.id, url: `${other.url}/a/a` });
  renderWith(<RecentList compact={false} q="" />, services);
  expect(screen.getByRole("button", { name: (s) => s.includes("Plan, Home (now.test:9090)") })).toBeTruthy();
});

it("names the address on a source band's Retry and Sign in buttons", () => {
  const band = (id: string, status: "offline" | "signed-out") => (
    <SourceBand id={id} name="Home" line={{ host: "now.test:9090", status, needs: 0, total: 0 }} onRetry={() => {}}>
      {() => null}
    </SourceBand>
  );
  const { unmount } = renderWith(band("home", "offline"), fixture());
  expect(screen.getAllByRole("button", { name: (s) => s.includes(location.host) })).toHaveLength(2);
  unmount();
  renderWith(band(other.id, "signed-out"), fixture());
  expect(screen.getByRole("button", { name: "Sign in to Home (now.test:9090)" })).toBeTruthy();
});
