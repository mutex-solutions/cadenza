/** What Settings and Who can read show on the phone is read again when changes may have been missed. */
import { describe, expect, it } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import type { ReactNode } from "react";
import { fakeLibrary, shellWith, sourceLib } from "../../test/library";
import { fakeClient, InSource } from "../../test/source";
import { AccessSheet } from "../artifact/AccessSheet";
import { AccessSection } from "./AccessSection";
import { MachinesSection } from "./MachinesSection";
import { MutedRequestsSection } from "./MutedRequestsSection";
import { PermissionsSheet } from "./PermissionsSheet";
import { SignedInDevices } from "./SignedInDevices";

const machine = { id: "m1", name: "New one", created_at: 1, last_seen_at: 0, sessions: 0 };
const grant = { id: "g1", artifact_id: "t1", scope: "machine", subject_id: "m1", origin: "owner", created_at: 1 };
const before: Record<string, unknown> = {
  access: { level: 2 },
  "artifact-access": { artifact_id: "t1", rule: "follow", hidden: false, grants: [], readers: 0 },
  "access-requests": { requests: [] },
  grants: { grants: [] },
  library: { items: [], as_of: 0 },
  machines: { machines: [] },
  mutes: { mutes: [] },
  sessions: { sessions: [] },
  "signin-devices": { devices: [] },
};

async function show(ui: ReactNode) {
  const answers: Record<string, unknown> = {};
  /** Answers held back, by endpoint: the next read of it waits until its function is called. */
  const held: Record<string, () => void> = {};
  const hold = new Set<string>();
  const { client, call } = fakeClient(
    Object.fromEntries(
      Object.keys(before).map((name) => [
        name,
        () => {
          const answer = answers[name] ?? before[name];
          if (!hold.delete(name)) return answer;
          return new Promise((go) => (held[name] = () => go(answer)));
        },
      ]),
    ),
  );
  const { Wrapper, change } = shellWith(fakeLibrary({ libs: [sourceLib("home", []), sourceLib("work", [])] }));
  const start = () =>
    render(
      <Wrapper>
        <InSource client={client}>{ui}</InSource>
      </Wrapper>,
    );
  return { answers, held, hold, call, start, tell: (id: string, kind?: string) => act(async () => change(id, kind)) };
}

const nothing = () => undefined;
const screens: [name: string, ui: ReactNode, kind: string, after: Record<string, unknown>, shows: RegExp][] = [
  [
    "signed-in devices",
    <SignedInDevices />,
    "device.signed_in",
    { "signin-devices": { devices: [{ id: "d1", name: "New one", kind: "browser", last_used_at: 1 }] } },
    /New one/,
  ],
  ["paired CLIs", <MachinesSection source="Home" />, "machine.changed", { machines: { machines: [machine] } }, /New one/],
  [
    "muted requests",
    <MutedRequestsSection title="Muted" />,
    "access.changed",
    { machines: { machines: [machine] }, mutes: { mutes: [{ id: "x1", scope: "machine", subject_id: "m1", created_at: 1 }] } },
    /New one/,
  ],
  [
    "all permissions",
    <PermissionsSheet visible onClose={nothing} />,
    "access.granted",
    { machines: { machines: [machine] }, grants: { grants: [grant] } },
    /New one/,
  ],
  [
    "who can read an artifact",
    <AccessSheet id="t1" onClose={nothing} />,
    "machine.changed",
    { machines: { machines: [machine] } },
    /New one/,
  ],
];

describe("on the phone", () => {
  it.each(screens)("%s are read again when changes may have been missed", async (_, ui, _kind, after, shows) => {
    const s = await show(ui);
    await s.start();
    Object.assign(s.answers, after);
    await s.tell("work");
    expect(screen.queryAllByText(shows)).toHaveLength(0);
    await s.tell("home");
    expect((await screen.findAllByText(shows)).length).toBeGreaterThan(0);
  });

  it.each(screens)("%s are read again on their own change, not on others", async (_, ui, kind, after, shows) => {
    const s = await show(ui);
    await s.start();
    Object.assign(s.answers, after);
    await s.tell("home", "post.added");
    expect(screen.queryAllByText(shows)).toHaveLength(0);
    await s.tell("home", kind);
    expect((await screen.findAllByText(shows)).length).toBeGreaterThan(0);
  });

  it.each(screens)("%s keep the newer answer when an older one comes last", async (_, ui, _kind, after, shows) => {
    const s = await show(ui);
    const [slow] = Object.keys(after) as [string];
    s.hold.add(slow);
    await s.start();
    Object.assign(s.answers, after);
    await s.tell("home");
    await act(async () => s.held[slow]!());
    expect((await screen.findAllByText(shows)).length).toBeGreaterThan(0);
  });

  it("the access level is read again", async () => {
    const s = await show(<AccessSection title="Access" />);
    await s.start();
    s.answers.access = { level: 3 };
    await s.tell("home");
    expect(screen.getByRole("radio", { name: /^3\./ }).props.accessibilityState.checked).toBe(true);
  });
});
