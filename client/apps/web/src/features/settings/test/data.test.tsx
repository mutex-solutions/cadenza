import { fireEvent, screen, waitFor, within } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import SettingsPage from "../SettingsPage.tsx";
import { settingsRoutes } from "./fixtures.ts";

describe("Settings → Data", () => {
  it("shows the retention setting and changes it", async () => {
    const { services, f } = makeServices(
      settingsRoutes({ "POST /api/v1/retention": (c) => ({ body: { ...(c.body as object), grace_days: 7 } }) }),
    );
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    const data = await screen.findByRole("radiogroup", { name: "Keep archived items" });
    const forever = within(data).getByRole("radio", { name: "Forever" });
    await screen.findByText(/deleted for good after 7 days/);
    await waitFor(() => expect(forever.getAttribute("aria-checked")).toBe("true"));
    fireEvent.click(within(data).getByRole("radio", { name: "30 days" }));
    expect(await screen.findByText("Archived artifacts are deleted after 30 days")).toBeTruthy();
    expect(within(data).getByRole("radio", { name: "30 days" }).getAttribute("aria-checked")).toBe("true");
    expect(f.calls.find((c) => c.url.endsWith("/api/v1/retention") && c.method === "POST")?.body).toEqual({ archived_days: 30 });
  });

  /** An account whose settings another browser changes: kept is what its server has. */
  function twoBrowsers() {
    const kept = { archived_days: 0, grace_days: 7, agents_archive_others: false };
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/retention": () => ({ body: { ...kept } }),
        "POST /api/v1/retention": (c) => ({ body: { ...Object.assign(kept, c.body) } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    const chosen = () => screen.getAllByRole("radio", { checked: true }).map((r) => r.textContent);
    return { kept, chosen, sent: () => f.of("POST", "/api/v1/retention").map((c) => c.body) };
  }

  it("shows what another browser chose when the tab is looked at again", async () => {
    const { kept, chosen } = twoBrowsers();
    await waitFor(() => expect(chosen()).toEqual(["Forever"]));
    Object.assign(kept, { archived_days: 30, agents_archive_others: true });
    fireEvent.focus(window);
    await waitFor(() => expect(chosen()).toEqual(["30 days"]));
    expect(screen.getByRole("switch", { name: "Archive each other's work" }).getAttribute("aria-checked")).toBe("true");
  });

  it("chooses the value it shows when another browser changed it, and says nothing when it is so already", async () => {
    const { kept, chosen, sent } = twoBrowsers();
    await waitFor(() => expect(chosen()).toEqual(["Forever"]));
    const forever = screen.getByRole("radio", { name: "Forever" });
    fireEvent.click(forever);
    await waitFor(() => expect(forever.closest("[aria-busy]")).toBeNull());
    expect(sent()).toEqual([]);
    kept.archived_days = 30;
    fireEvent.click(forever);
    expect(await screen.findByText("Archived artifacts are kept")).toBeTruthy();
    expect(sent()).toEqual([{ archived_days: 0 }]);
  });

  it("lets agents archive other agents' work, off until you turn it on", async () => {
    const { services, f } = makeServices(
      settingsRoutes({
        "GET /api/v1/retention": () => ({ body: { archived_days: 0, grace_days: 7, agents_archive_others: false } }),
        "POST /api/v1/retention": (c) => ({ body: { archived_days: 0, grace_days: 7, ...(c.body as object) } }),
      }),
    );
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    const agents = await screen.findByRole("switch", { name: "Archive each other's work" });
    expect(agents.getAttribute("aria-checked")).toBe("false");
    fireEvent.click(agents);
    await waitFor(() => expect(agents.getAttribute("aria-checked")).toBe("true"));
    expect(f.of("POST", "/api/v1/retention")[0]?.body).toEqual({ agents_archive_others: true });
  });

  it("has no such switch on a server that can't do it", async () => {
    const { services } = makeServices(settingsRoutes({ "GET /api/v1/retention": () => ({ body: { archived_days: 0, grace_days: 7 } }) }));
    renderWith(<SettingsPage params={{ "*": "server" }} />, services);
    await waitFor(() => expect(screen.getByRole("radio", { name: "Forever" }).getAttribute("aria-checked")).toBe("true"));
    expect(screen.queryByRole("switch", { name: /Archive each other's/ })).toBeNull();
  });
});
