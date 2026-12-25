/** Screens that read for themselves and follow changes read again when changes may have been missed. */
import { act, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import { useArtifactAccess } from "../features/artifact/useArtifactAccess.ts";
import { DevicesSection } from "../features/settings/DevicesSection.tsx";
import { useSettings } from "../features/settings/useSettings.ts";
import { ShareRequests } from "../features/sharing/ShareRequests.tsx";
import { DevicesPanel } from "../features/signin/DevicesPanel.tsx";
import { makeServices, renderWith } from "./test/helpers.tsx";

function Access() {
  useArtifactAccess("t1");
  return null;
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
});
