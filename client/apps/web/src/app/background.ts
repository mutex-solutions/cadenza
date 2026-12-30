// What runs behind the screens while someone is signed in. It loads after the first screen, outside the first bundle.
import type { Client, Output } from "@cadenza/app-transport";
import { ACCOUNT_KEY, read, SIGNED_IN } from "./kept.ts";
import { noteSession } from "./useOwedSignOut.ts";
import { sendKeptShows } from "./notificationShows.ts";
import { restWhenHidden } from "./restWhenHidden.ts";
import { sendKeptNotes } from "./sendKeptNotes.ts";
import type { Services } from "./services.tsx";
import { closeSettledQuestions } from "./settledQuestions.ts";
import { startSettingsSync } from "./settingsSync.ts";
import { quietly } from "./staleChunks.ts";
import { behind, hasUnsaved, HOME, isAnother, noteServer, onUnsaved } from "./unsentWords.ts";

/** The earlier canvas editor also leaves unsaved words when the page closes. */
function sendCanvases(services: Services): () => void {
  let stop: (() => void) | undefined;
  let live = true;
  const load = () => {
    off();
    void quietly(() => import("../features/artifact/editor/saveUnsavedDrafts.ts")).then((m) => {
      if (live) stop = m.saveUnsavedDrafts(services);
    });
  };
  const off = onUnsaved(load);
  if (hasUnsaved()) load();
  return () => {
    live = false;
    off();
    stop?.();
  };
}

/** Note text a closed editor left in this browser is sent; what the server refuses is named. */
function sendNotes(client: Client, { sources, sync, toaster }: Services): () => void {
  return sendKeptNotes(sync, async () => {
    const m = await quietly(() => import("../features/artifact/note/noteSending.ts"));
    if (!(await m.stillHere(client, HOME))) return;
    return m.sendAllUnsentNotes(client, sources, (message) => toaster.show(message));
  });
}

interface Reconnect {
  caughtUp: { current: boolean };
  later: boolean;
  turn: { current: number };
  hear: ((current: () => boolean) => Promise<unknown>) | undefined;
  check: () => Promise<void>;
  setUnheard: (value: boolean) => void;
  setMe: (me: Output<"me">) => void;
}

/** The first connection follows the sign-in check. Check again on return, including an online event while still live. */
function onReconnect(sync: Services["sync"], back: () => void): () => void {
  let last = sync.getState().connection;
  let first = last === "connecting";
  return sync.subscribe(({ connection }) => {
    if (connection === last) return;
    last = connection;
    if (connection === "connecting") return;
    if (!first && connection !== "offline") back();
    first = false;
  });
}

function checkOnReturn(services: Services, { turn, hear, check, setUnheard, setMe, caughtUp }: Reconnect) {
  const mine = turn.current;
  let live = true;
  let checking = false;
  const reconnect = async () => {
    const mark = read(SIGNED_IN);
    if (!mark || checking) return;
    const current = () => live && mine === turn.current && mark === read(SIGNED_IN);
    checking = true;
    try {
      if (hear) await hear(current);
      if (!current()) return;
      const me = await services.client.call("me");
      if (!current()) return;
      // Reconnecting checks the existing sign-in. Only a full check may start another one.
      if (me.owner_id !== read(ACCOUNT_KEY) || isAnother(HOME, me.server_id) || behind(HOME, me.server_id)) return void check();
      noteServer(HOME, me.server_id);
      services.sources.setAccount(me.owner_id);
      setMe(me);
      noteSession(me);
      setUnheard(false);
    } catch {
      // The next change tries again.
    } finally {
      checking = false;
    }
  };
  const stop = hear ? services.onChange(reconnect) : onReconnect(services.sync, reconnect);
  const stopResting = restWhenHidden(services.sync);
  if (hear && caughtUp.current) void reconnect();
  caughtUp.current = false;
  window.addEventListener("online", reconnect);
  return () => {
    live = false;
    window.removeEventListener("online", reconnect);
    stopResting();
    stop();
  };
}

export function startBackground(client: Client, services: Services, reconnect?: Reconnect): () => void {
  const off = reconnect ? checkOnReturn(services, reconnect) : () => {};
  if (reconnect && !reconnect.later) return off;
  // At hand: another server at this address has not the files of the page that is open.
  quietly(() => import("./forgetAccount.ts")).catch(() => undefined);
  const stops = [
    off,
    sendNotes(client, services),
    sendCanvases(services),
    startSettingsSync(client, services.sources),
    sendKeptShows(client),
    closeSettledQuestions(client, services.onChange),
  ];
  return () => stops.forEach((stop) => stop());
}
