/** Screens that read for themselves and follow changes read again when changes may have been missed. */
import { act, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useArtifactAccess } from "../features/artifact/useArtifactAccess.ts";
import { useArtifactView } from "../features/artifact/useArtifactView.ts";
import { DevicesSection } from "../features/settings/DevicesSection.tsx";
import { useSettings } from "../features/settings/useSettings.ts";
import { ShareRequests } from "../features/sharing/ShareRequests.tsx";
import { DevicesPanel } from "../features/signin/DevicesPanel.tsx";
import { makeServices, renderWith, threadView } from "./test/helpers.tsx";

function Access() {
  useArtifactAccess("t1");
  return null;
}

function Artifact() {
  const { view } = useArtifactView("t1");
  return <p>{view?.thread.title}</p>;
}

function Unanswered() {
  const { error } = useArtifactView("t1");
  return <p>{error ? "no answer" : "reading"}</p>;
}

function Settings() {
  useSettings();
  return null;
}

const screens: [name: string, ui: ReactNode, path: string][] = [
  ["the agents that can read an artifact", <Access />, "/api/v1/artifacts/t1/access"],
  ["the settings", <Settings />, "/api/v1/machines"],
  ["the share requests", <ShareRequests />, "/api/v1/shared"],
  ["the signed-in devices", <DevicesPanel say={() => undefined} />, "/api/v1/auth/devices"],
  ["the approved devices", <DevicesSection say={() => undefined} />, "/api/v1/trusted-devices"],
];

describe("when changes may have been missed", () => {
  it.each(screens)("%s are read again", async (_, ui, path) => {
    const { services, f } = makeServices({});
    let missed = () => {};
    const onChange: typeof services.onChange = (tell) => {
      missed = tell;
      return () => {};
    };
    renderWith(ui, { ...services, onChange });
    await waitFor(() => expect(f.of("GET", path)).toHaveLength(1));
    act(() => missed());
    await waitFor(() => expect(f.of("GET", path)).toHaveLength(2));
  });

  it("an artifact whose first read got no answer is read again, once, and one that shows is not", async () => {
    let asked = 0;
    const { services, f } = makeServices({
      "GET /api/v1/threads/t1": () => {
        if (++asked === 1) throw new TypeError("Failed to fetch");
        return { body: threadView("t1") };
      },
      "POST /api/v1/threads/t1/read": () => ({ body: {} }),
    });
    const listeners = new Set<() => void>();
    const onChange: typeof services.onChange = (tell) => {
      listeners.add(tell);
      return () => listeners.delete(tell);
    };
    const missed = () => act(async () => listeners.forEach((tell) => tell()));
    renderWith(<Artifact />, { ...services, onChange });
    await waitFor(() => expect(listeners.size).toBe(1));
    await missed();
    expect(await screen.findByText("Thread t1")).toBeTruthy();
    await missed();
    expect(f.of("GET", "/api/v1/threads/t1")).toHaveLength(2);
  });

  it("an artifact that got no answer the second time either waits for Try again, whatever is missed after", async () => {
    const { services, f } = makeServices({
      "GET /api/v1/threads/t1": () => {
        throw new TypeError("Failed to fetch");
      },
    });
    const listeners = new Set<() => void>();
    const onChange: typeof services.onChange = (tell) => {
      listeners.add(tell);
      return () => listeners.delete(tell);
    };
    let opened = 0;
    const openThread: typeof services.sync.openThread = (id) => {
      opened++;
      return services.sync.openThread(id);
    };
    const missed = () => listeners.forEach((tell) => tell());
    renderWith(<Unanswered />, { ...services, sync: { ...services.sync, openThread }, onChange });
    await screen.findByText("no answer");
    // The words show a moment before the screen listens.
    await waitFor(() => expect(listeners.size).toBe(1));
    // Two rounds before the screen shows anything of the first.
    await act(async () => (missed(), missed()));
    expect(opened).toBe(2);
    await waitFor(() => expect(f.of("GET", "/api/v1/threads/t1")).toHaveLength(2));
    await screen.findByText("no answer");
    await act(async () => missed());
    expect(opened).toBe(2);
  });
});
