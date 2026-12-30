// Keeps the library's card about notifications: looks again when a source signs in, when the library shows and when the
// app comes back, and does what its buttons say. It lives above the screens, so the card is there at once on Back.
import { useEffect, useMemo, useState, useSyncExternalStore } from "react";
import { sourceWords } from "@cadenza/app-state";
import { AppState } from "react-native";
import { S } from "@cadenza/strings";
import { ApiError, type Client } from "@cadenza/app-transport";
import { errorText } from "../context";
import { NotAllowed, pickNotifyCard, stoppedBy, type NotifyCard, type NotifyFault, type Stopped } from "../lib/notifyAsk";
import { missingPushSetup } from "../lib/push";
import { devicesOf, type DeviceStore, type SourceStore } from "../lib/sourceStore";
import { canNotify, enableNotifications, ensureNotifications, openPhoneSettings, pushProblem, systemLimit } from "../native/notifications";
import { PHONE_SYSTEM } from "../native/phoneSystem";
import type { SourceConn } from "./connections";
import type { Sources } from "./useSources";

/** What the card says. */
interface Said {
  card: NotifyCard | null;
  /** The source asked about, when several are signed in. */
  name?: string;
  busy?: boolean;
  /** Why turning on didn't work; refused: only the phone's settings help. */
  problem?: { text: string; refused: boolean };
}

export interface NotifyAsk extends Said {
  look: () => void;
  turnOn: () => void;
  notNow: () => void;
  openSettings: () => void;
}

const NOTHING: Said = { card: null };

type Store = DeviceStore & Pick<SourceStore, "notifyKept" | "setNotifyAnswer">;

const isBlocked = async () => stoppedBy(await systemLimit());

class NotifyAsker {
  /** The signed-in sources, in the order of the list. */
  signedIn: SourceConn[] = [];
  list: Sources["list"] = [];
  private said = NOTHING;
  private readonly listeners = new Set<() => void>();
  /** What each source said about sending; asked again when the app comes back. */
  private sends = new WeakMap<Client, Promise<boolean>>();
  /** Answered since the app came to the front: the next source waits for the next time. */
  private answered = false;
  /** The newest look wins; none does while an answer is carried out. */
  private turn = 0;
  /** The source whose Turn on Android or iOS refused. */
  private refusedFor: string | null = null;

  constructor(
    private readonly store: Store,
    private readonly toast: (text: string) => void,
  ) {}

  readonly getState = () => this.said;
  readonly subscribe = (f: () => void) => {
    this.listeners.add(f);
    return () => void this.listeners.delete(f);
  };

  /** The whole app hangs on this value: the same words again draw nothing again. */
  private say(next: Said): void {
    if (JSON.stringify(next) === JSON.stringify(this.said)) return;
    this.said = next;
    this.listeners.forEach((f) => f());
  }

  /** What the phone can't read, it doesn't ask about. */
  readonly look = () => void this.find().catch(() => undefined);

  private async find(): Promise<void> {
    if (this.said.busy) return;
    const mine = ++this.turn;
    if (await this.store.notificationsOff()) return mine === this.turn ? this.say(NOTHING) : undefined;
    const blocked = await isBlocked();
    const next = await pickNotifyCard(await Promise.all(this.signedIn.map((c) => this.known(c, blocked))), blocked);
    if (mine !== this.turn) return;
    if (next?.kind === "fault") return this.say({ card: next, ...this.named(next.source) });
    if (next?.kind !== "ask") return this.say({ card: next });
    if (next.source === this.refusedFor) return;
    if (this.answered) return this.say(NOTHING);
    this.say({ card: next, ...this.named(next.source) });
  }

  /** A source's name, when there are several. */
  private named(id: string): Pick<Said, "name"> {
    const conn = this.signedIn[1] && this.signedIn.find((c) => c.source.id === id);
    if (!conn) return {};
    return { name: sourceWords(this.list, conn.source) };
  }

  /** Waits for the renewal that starts with the app, and says why this phone still isn't registered. */
  private async fault(id: string, client: Client): Promise<NotifyFault | null> {
    const failed = await ensureNotifications(client, devicesOf(this.store, id)).then(
      () => null,
      (e: unknown) => ({ answered: e instanceof ApiError && e.status > 0 }),
    );
    if ((await this.store.notifyKept(id)).record !== "wanted") return null;
    // A server out of reach for the moment says so itself in the library.
    return (await pushProblem(client)) ?? (failed?.answered ? "disconnected" : null);
  }

  private async known({ source: { id }, client }: SourceConn, blocked: Stopped) {
    const kept = await this.store.notifyKept(id);
    // Allowed again: should the system stop them once more, that is news.
    if (!blocked && kept.answer === "told") await this.store.setNotifyAnswer(id, null);
    const canSend = () => {
      const said = this.sends.get(client) ?? canNotify(client);
      this.sends.set(client, said);
      return said;
    };
    return { ...kept, id, canSend, fault: () => this.fault(id, client) };
  }

  readonly turnOn = () => void this.enable().catch(() => undefined);

  private async enable(): Promise<void> {
    const { card, name, busy } = this.said;
    const conn = card?.kind === "ask" || card?.kind === "fault" ? this.signedIn.find((c) => c.source.id === card.source) : undefined;
    if (!conn || busy) return;
    const { id } = conn.source;
    const asking = { card, ...(name ? { name } : {}) };
    this.turn++;
    this.refusedFor = null;
    this.say({ ...asking, busy: true });
    try {
      await enableNotifications(conn.client, devicesOf(this.store, id));
      this.answered = true;
      if (card?.kind === "fault") return this.say({ card: { kind: "mended", source: id }, ...(name ? { name } : {}) });
      this.say(NOTHING);
      this.toast(name ? S.notifications.onFor(name) : S.notifications.on);
    } catch (e) {
      const refused = e instanceof NotAllowed;
      if (refused) this.refusedFor = id;
      const text = missingPushSetup(e) ? S.notifications.noSetup : errorText(e, S.notifications.failed);
      this.say({ ...asking, problem: { text, refused } });
    }
  }

  /** The app came to the front. */
  async back(): Promise<void> {
    if (this.said.busy) return;
    this.sends = new WeakMap();
    this.answered = false;
    // They pressed Turn on, then allowed it in the phone's settings: finish what they asked for.
    if (this.refusedFor && !(await isBlocked())) await this.enable();
    else await this.find();
  }

  readonly notNow = () => {
    const { card, busy } = this.said;
    if (!card || card.kind === "fault" || card.kind === "mended" || busy) return;
    this.turn++;
    this.answered = true;
    this.refusedFor = null;
    this.say(NOTHING);
    const ids = card.kind === "ask" ? [card.source] : card.sources;
    for (const id of ids) void this.store.setNotifyAnswer(id, card.kind === "ask" ? "later" : "told").catch(() => undefined);
  };

  readonly openSettings = () => {
    // Told once. A refusal while turning on stays, to go on from when they come back.
    if (this.said.card?.kind === "blocked") this.notNow();
    void openPhoneSettings().catch(() => this.toast(S.notifications.cantOpenSettings(PHONE_SYSTEM)));
  };
}

export function useNotifyAsk({ conns, list }: Pick<Sources, "conns" | "list">, store: Store, toast: (text: string) => void): NotifyAsk {
  const [asker] = useState(() => new NotifyAsker(store, toast));
  const said = useSyncExternalStore(asker.subscribe, asker.getState);
  useEffect(() => {
    asker.list = list;
    asker.signedIn = (list ?? []).flatMap((s) => {
      const conn = conns[s.id];
      return conn?.signedIn ? [conn] : [];
    });
    asker.look();
  }, [asker, conns, list]);
  useEffect(() => {
    const sub = AppState.addEventListener("change", (state) => {
      if (state === "active") void asker.back().catch(() => undefined);
    });
    return () => sub.remove();
  }, [asker]);
  return useMemo(
    () => ({ ...said, look: asker.look, turnOn: asker.turnOn, notNow: asker.notNow, openSettings: asker.openSettings }),
    [said, asker],
  );
}
