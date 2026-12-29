// A renewal of notifications waits for the server, the relay and the phone. Whoever signs in meanwhile has nothing to do
// with it: the real store, connection and registration, with the sign-in changing at each of those waits.
import { afterEach, describe, expect, it, vi } from "vitest";
import { ensurePushRegistration, type PushRegistrationDeps } from "../lib/pushRegistration";
import { createSourceStore, devicesOf, type SourceToken } from "../lib/sourceStore";
import { fakeDisk } from "../test/disk";
import { CFG, T0 } from "../test/pushServer";
import { connect } from "./connections";

const HOME = { id: "home", name: "Home", url: "https://home.example.com", addedAt: 1 };
const DUE = { deviceId: "d-old", route: "relay" as const, relayServer: CFG.relay_server, registeredAt: T0, expiresAt: T0 + 1 };

afterEach(() => {
  vi.unstubAllGlobals();
});

async function phone() {
  const data = new Map<string, string>();
  const store = createSourceStore({
    getItemAsync: async (k) => data.get(k) ?? null,
    setItemAsync: async (k, v) => void data.set(k, v),
    deleteItemAsync: async (k) => void data.delete(k),
  });
  await store.signedInAs("home", "ana", false);
  await store.setDevice("home", DUE);
  const now: { person: number; token: SourceToken | null } = { person: 1, token: { kind: "password", token: "ana" } };
  const asked: string[] = [];
  const during: Record<string, () => Promise<void> | void> = {};
  const reached = async (step: string) => {
    const f = during[step];
    delete during[step];
    await f?.();
  };
  const answers: Record<string, unknown> = {
    "GET devices": { devices: [{ id: "d-old", provider: "relay" }] },
    "GET push/config": CFG,
    "POST devices": { device_id: "d-new" },
  };
  vi.stubGlobal("fetch", async (at: string, init?: RequestInit) => {
    const call = `${init?.method} ${new URL(at).pathname.replace("/api/v1/", "")}`;
    const key = new Headers(init?.headers).get("Authorization")?.replace("Bearer ", "");
    asked.push(`${call} ${key ?? "-"}`);
    await reached(call);
    return Response.json(answers[call] ?? {});
  });
  const conn = connect(HOME, {
    token: () => now.token,
    person: () => now.person,
    saveToken: async () => undefined,
    onSignedOut: () => undefined,
    onOwn: () => undefined,
    onChange: () => undefined,
    onResync: () => undefined,
    disk: () => fakeDisk(),
  });
  /** As the app does it: the store first, then the token. */
  const signsIn = async (who: string) => {
    if (await store.signedInAs("home", who, true)) now.person++;
    now.token = { kind: "password", token: `${who} again` };
  };
  const renew = () => {
    const d: PushRegistrationDeps = {
      ...{ client: conn.client, devices: devicesOf(store, "home"), now: () => T0, os: "android", hasExpoProject: false },
      ...{ deviceName: "Phone", askPermission: async () => undefined, hasPermission: async () => true },
      fetch: async () => (await reached("relay"), Response.json({ handle: "sealed" })),
      nativeToken: async () => (await reached("native"), "native"),
    };
    return ensurePushRegistration(d).then(
      () => "done",
      (e: Error) => e.message,
    );
  };
  return { store, now, asked, during, signsIn, renew, kept: () => data.get("cadenza.device.home") };
}

describe("a renewal whose sign-in ends", () => {
  it.each(["GET devices", "GET push/config", "native", "relay"])(
    "sends nothing more once the same person signed in again (%s)",
    async (step) => {
      const p = await phone();
      p.during[step] = () => p.signsIn("ana");
      expect(await p.renew()).toMatch("You signed out");
      expect(p.asked.filter((a) => !a.endsWith(" ana"))).toEqual([]);
      expect(p.asked.filter((a) => a.startsWith("POST"))).toEqual([]);
    },
  );

  it("keeps nothing for the next person of one that began while they were signing in", async () => {
    const p = await phone();
    let renewed: Promise<string> | undefined;
    const signedIn = p.store.onLeft(async () => {
      // The app comes back to the front: the sign-in is noted, its token is not there yet.
      let answer = () => {};
      p.during["POST devices"] = () => new Promise<void>((done) => (answer = done));
      renewed = p.renew();
      await vi.waitFor(() => expect(p.asked.some((a) => a.startsWith("POST"))).toBe(true));
      late = answer;
    });
    let late = () => {};
    await p.signsIn("ben");
    late();
    const said = await renewed;
    signedIn();
    expect(p.kept()).toBeUndefined();
    expect(said).toMatch("You signed out");
    expect(p.asked.filter((a) => a.includes("ben"))).toEqual([]);
  });

  it("takes back what it just registered while its own key is still in use, and never with another", async () => {
    const p = await phone();
    // Noted as ended, the token not replaced yet.
    p.during["POST devices"] = async () => void (await p.store.signedInAs("home", "ana", true));
    expect(await p.renew()).toMatch("You signed out");
    expect(p.asked.slice(-2)).toEqual(["POST devices ana", "DELETE devices/d-new ana"]);

    for (const next of [
      (q: typeof p) => q.signsIn("ana"),
      (q: typeof p) => q.signsIn("ben"),
      async (q: typeof p) => void ((q.now.token = null), await q.store.signOut("home")),
    ]) {
      const q = await phone();
      q.during["POST devices"] = () => next(q);
      expect(await q.renew()).toMatch("You signed out");
      expect(q.asked.at(-1)).toBe("POST devices ana");
    }
  });

  it("registers and drops the old one while the sign-in stays", async () => {
    const p = await phone();
    expect(await p.renew()).toBe("done");
    expect(p.asked.slice(-2)).toEqual(["POST devices ana", "DELETE devices/d-old ana"]);
    expect(p.kept()).toContain("d-new");
  });
});
