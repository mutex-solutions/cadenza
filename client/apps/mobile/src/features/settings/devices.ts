// What a source's page Devices lists: phones and browsers, CLIs, agent sessions and what gets notifications, each with the one way to end it.
import { agentLabel, askVersion, capabilitiesOf, deviceKind, sessionName, whenShort } from "@cadenza/app-state";
import { goneIsDone, type Client } from "@cadenza/app-transport";
import type { Device } from "@cadenza/app-transport/api";
import { S } from "@cadenza/strings";

const W = S.phoneSettings;

export interface Thing {
  id: string;
  name: string;
  /** Last seen or reached, or when a session started; 0 when it never was. */
  at: number;
  /** What the time says. */
  fact: string;
  endRefused?: boolean;
  verb: string;
  ask: string;
  end: () => Promise<unknown>;
  /** What to say once it is ended. */
  done: string;
  /** Gets notifications, and the last one didn't arrive. */
  failed?: boolean;
  /** An agent session's short id. */
  code?: string;
}

export interface Devices {
  local: boolean;
  /** This phone's name, once the source lists it. */
  here?: string;
  others: Thing[];
  clis: Thing[];
  sessions: Thing[];
  /** This phone gets notifications from this source: whether the last one failed. */
  notifiesHere?: { failed: boolean };
  /** The other devices that get them. */
  notified: Thing[];
  /** This phone may sign the others out: one approved by a code can't, the server refuses it. */
  endOthers: boolean;
}

const seen = (at: number) => ({ at, fact: W.lastSeen });

async function phonesAndBrowsers(client: Client, local: boolean, me: string | undefined) {
  if (local) {
    const { devices } = await client.call("trusted-devices");
    return {
      here: devices.find((d) => d.id === me)?.name,
      endOthers: false,
      others: devices
        .filter((d) => d.id !== me)
        .map((d) => ({
          id: d.id,
          endRefused: d.end_refused,
          name: d.name,
          ...seen(d.last_seen_at),
          verb: W.remove,
          ask: W.removeAsk(d.name),
          end: () => goneIsDone(client.call("trusted-device-remove", { params: { id: d.id } })),
          done: `${d.name} is signed out`,
        })),
    };
  }
  const { devices, end_others_refused } = await client.call("signin-devices");
  const mine = devices.find((d) => d.current);
  return {
    here: mine && (mine.name || W.thisPhone),
    endOthers: devices.some((d) => !d.current) && !(end_others_refused ?? mine?.approved_by),
    others: devices
      .filter((d) => !d.current)
      .map((d) => {
        const name = d.name || W.aDevice;
        return {
          id: d.id,
          endRefused: d.end_refused,
          name,
          ...seen(d.last_used_at),
          verb: W.signOut,
          ask: W.signOutAsk(name),
          end: () => client.call("signin-device-end", { params: { id: d.id } }),
          done: `${name} is signed out`,
        };
      }),
  };
}

/** Who gets this source's notifications. pushId: this phone's registration there. */
async function notifiedDevices(client: Client, pushId: string | undefined): Promise<Pick<Devices, "notifiesHere" | "notified">> {
  const [{ devices }, log] = await Promise.all([
    client.call("devices"),
    client.call("notifications").then(
      (r) => r.items,
      () => [],
    ),
  ]);
  // Newest first: the last one to it failed, and nothing got through since.
  const failed = (d: Device) => {
    const last = log.find((n) => n.device === d.id);
    return last?.status === "failed" && last.created_at >= d.last_ok_at;
  };
  const here = devices.find((d) => d.id === pushId);
  return {
    notifiesHere: here && { failed: failed(here) },
    notified: devices
      .filter((d) => d !== here)
      .map((d) => {
        const name = d.name || deviceKind(d.provider);
        return {
          id: `push-${d.id}`,
          name,
          at: d.last_ok_at,
          fact: W.lastDelivered,
          failed: failed(d),
          verb: W.turnOff,
          ask: W.notifyOffAsk(name),
          end: () => goneIsDone(client.call("device-remove", { params: { id: d.id } })),
          done: W.notifyOff(name),
        };
      }),
  };
}

export async function readDevices(client: Client, me: string | undefined, pushId: string | undefined): Promise<Devices> {
  const local = capabilitiesOf(await askVersion(client)).mode !== "public";
  const [people, { machines }, sessions, notifies] = await Promise.all([
    phonesAndBrowsers(client, local, me),
    client.call("machines"),
    client.call("sessions").then(
      (r) => r?.sessions ?? [],
      () => [],
    ),
    notifiedDevices(client, pushId).catch(() => ({ notified: [] })),
  ]);
  return {
    local,
    ...people,
    ...notifies,
    clis: machines.map((m) => ({
      id: m.id,
      endRefused: m.end_refused,
      name: m.name,
      ...seen(m.last_seen_at),
      verb: W.remove,
      ask: W.removeAsk(m.name),
      end: () => client.call("machine-remove", { params: { id: m.id } }),
      done: `Removed ${m.name}. Its agents lost all access`,
    })),
    sessions: sessions.map((x) => {
      const called = sessionName({ machines: [], sessions }, x.id);
      const name = x.machine ? `${agentLabel(x.agent)} · ${x.machine}` : called;
      return {
        id: x.id,
        endRefused: x.end_refused,
        name,
        at: x.created_at,
        fact: W.started,
        // An access request names a session by this; the list has no room for it.
        code: called.split(" · ").at(-1),
        verb: W.revoke,
        ask: W.revokeAsk(name),
        end: () => client.call("session-revoke", { params: { id: x.id } }),
        done: `${called} can't read anything now`,
      };
    }),
  };
}

/** "2 h", or in a sheet of its own "2 h ago"; nothing for what was never seen. */
export const thingAge = (thing: Pick<Thing, "at">, ago = false): string | undefined => (thing.at ? whenShort(thing.at, ago) : undefined);
