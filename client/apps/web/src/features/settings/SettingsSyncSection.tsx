/**
 * Settings → This browser → Settings sync: off until turned on; sign-ins never sync. The person chooses the source to
 * sync through: this server, or another source this browser is signed in to, Cadenza Hosted included. The first
 * time, when that source already holds settings, it asks whose to keep. Stopping deletes what the source
 * keeps; other devices still on send their settings again when they next sync.
 */
import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import { Button, Confirm, Dialog, ErrorText, Select, SwitchRow, useAction } from "@cadenza/ui-web";
import { HOSTED_LINK_HOST, HOSTED_URL, sourceId, timeAgo, type JoinMode } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import {
  addCategory,
  dropLater,
  join,
  setSyncChoice,
  syncClient,
  syncThrough,
  takeSyncSource,
  turnOn,
  useSyncChoice,
} from "../../app/settingsSync.ts";
import { savesMore, showsSending } from "../../app/notificationShows.ts";
import type { Category } from "../../app/settingsHere.ts";
import { rememberAlso } from "../sources/also.ts";
import { sourceNames } from "../sources/sourceNames.ts";
import { useSources } from "../sources/useSources.ts";
import type { Say } from "./Notice.tsx";
import { useSignedInThere, useSomebodyElse } from "./useSignedInThere.ts";
import "../sources/registry.ts";

const WHAT: { category: Category; label: string; hint: string }[] = [
  { category: "appearance", label: "Appearance", hint: "Theme, style, colours, font and text size." },
  { category: "notifications", label: "Notifications", hint: "Which kinds notify you, what they show and quiet hours." },
  { category: "notes", label: "Notes", hint: "Who can read a new note. Needs a server on 0.3.7 or newer." },
];

export function SettingsSyncSection({ say }: { say: Say }) {
  const { client, sources } = useServices();
  const st = useSources();
  const { choice: confirmed, last, completed, later, settled, unnamed, stoppedAt } = useSyncChoice();
  const [proposal, setProposal] = useState<typeof confirmed>();
  const choice = proposal ?? confirmed;
  const shows = showsSending(client);
  const saving = savesMore(useSyncExternalStore(shows.subscribe, shows.getState)) && choice.categories.includes("notifications");
  const [stopping, setStopping] = useState(false);
  /** "empty": the source holds no settings of the account there yet. */
  const [asking, setAsking] = useState<boolean | "empty">(false);
  /** The category being turned back on: it joins the others only once it is known whose settings to keep. */
  const [adding, setAdding] = useState<Category>();
  const [error, setError] = useState("");
  const here = typeof location === "undefined" ? "this server" : location.host;
  const signedIn = st.sources.filter((v) => v.status !== "signed-out");
  const chosen = st.sources.find((v) => v.source.url === choice.through)?.source;
  const { hint } = sourceNames(st);
  const host = choice.through ? chosen && hint(chosen.id) : hint("");
  // Where the settings are kept: the source's address, with its name when it has one of its own.
  const hereLabel = `${st.homeName} (${here})`;
  const local = host ? hereLabel : here;
  const placeOf = (through: string) => {
    const source = st.sources.find((v) => v.source.url === through)?.source;
    return source && source.name !== source.id ? `${source.name} (${sourceId(source.url)})` : sourceId(through);
  };
  const where = choice.through ? placeOf(choice.through) : local;
  const via = syncClient(client, sources, choice.through);
  const who = useSignedInThere(via, choice.through, choice.on);
  const options = [
    { value: "", label: hereLabel },
    ...signedIn.map(({ source }) => ({ value: source.url, label: `${source.name} (${sourceId(source.url)})` })),
  ];
  const signedOut = !options.some((o) => o.value === choice.through);
  if (signedOut) options.push({ value: choice.through, label: `${where}, signed out` });
  const offerHosted = st.enabled && !st.hostedOff && here !== HOSTED_LINK_HOST && !st.sources.some((v) => v.source.url === HOSTED_URL);

  const turn = useAction(async (on: boolean, through: string = choice.through) => {
    if (!on) {
      setSyncChoice({ ...choice, on: false });
      return;
    }
    const to = syncClient(client, sources, through);
    if (!to) return;
    setProposal({ ...confirmed, on: true, through, joined: false });
    let ask: typeof asking = false;
    try {
      ask = await turnOn(client, to, through);
    } finally {
      if (!ask) setProposal(undefined);
    }
    if (ask) setAsking(ask);
  });
  // A source chosen while adding it still needs its first-time answer here.
  const resume = useRef(choice.on && !choice.joined);
  const { run } = turn;
  useEffect(() => {
    const offered = takeSyncSource();
    if (offered) return void run(true, offered);
    if (!resume.current || !via) return;
    resume.current = false;
    void run(true);
  }, [via, run]);
  const pending = useRef<{ id: symbol; mode: JoinMode } | null>(null);
  const answer = useAction(async (mode: JoinMode) => {
    if (!via) return;
    const id = Symbol();
    pending.current = { id, mode };
    await join(client, via, mode, id, adding, choice.through);
  });
  // Focus can finish this answer after the original request failed.
  const { setError: clearAnswerError } = answer;
  useEffect(() => {
    if (!pending.current || pending.current.id !== completed) return;
    const { mode } = pending.current;
    pending.current = null;
    clearAnswerError(null);
    setProposal(undefined);
    setAsking(false);
    setAdding(undefined);
    say(mode === "theirs" ? "This browser now uses your synced settings" : "Your other devices will use this browser's settings");
  }, [completed, clearAnswerError, say]);
  // A category turned back on asks again whose settings to keep. The others go on syncing meanwhile.
  const add = useAction(async (c: Category) => {
    const to = syncClient(client, sources);
    // Paused: it is chosen, and syncs with the others once this browser is signed in there again.
    if (!to && settled && !later.length) return setSyncChoice({ ...choice, categories: [...choice.categories, c] });
    setAdding(c);
    let ask = false;
    try {
      ask = await addCategory(client, to, c);
    } finally {
      if (!ask) setAdding(undefined);
    }
    if (ask) setAsking(true);
  });
  // Chosen while an earlier answer waited: its question comes now, one at a time.
  const { run: runAdd, busy: addBusy } = add;
  const next = settled && via && !unnamed && !asking && !adding && !addBusy ? later[0] : undefined;
  useEffect(() => {
    if (next) void runAdd(next);
  }, [next, runAdd]);
  const toggle = (c: Category) => {
    if (later.includes(c)) dropLater(c);
    else if (choice.categories.includes(c)) setSyncChoice({ ...choice, categories: choice.categories.filter((x) => x !== c) });
    else if (choice.joined) void add.run(c);
    else {
      setSyncChoice({ ...choice, categories: [...choice.categories, c] });
      void turn.run(true);
    }
  };
  const close = () => {
    pending.current = null;
    answer.setError(null);
    setProposal(undefined);
    setAsking(false);
    setAdding(undefined);
    if (proposal && proposal.through !== confirmed.through) return;
    if (!adding) setSyncChoice({ ...choice, on: false, joined: false });
    // Answered already, but the source could not be reached: that category goes again, and the others stay.
    else if (choice.categories.includes(adding)) toggle(adding);
  };
  useSomebodyElse(via, choice.through, !!asking, close);
  const choose = (through: string) => {
    if (choice.on) void turn.run(true, through);
    else syncThrough(through);
  };
  const hosted = () => {
    const r = sources.full.add(HOSTED_URL);
    if (!r.ok) return setError(r.error);
    rememberAlso(r.source.id, { sync: true, publish: false });
    void sources.full.signIn(r.source.id);
  };
  return (
    <section className="set-section" aria-labelledby="set-sync">
      <h2 id="set-sync" className="set-lbl">
        Settings sync
      </h2>
      {/* Its room is kept, so that the switch stays where it is when the name comes. */}
      {choice.through && via && <p className="set-note">{who ? `Signed in at ${where} as ${who}` : "\u00a0"}</p>}
      <div className="set-cells set-after">
        <SwitchRow
          label="Sync this browser's settings"
          hint={`${choice.on ? "Your" : "Off. When on, your"} settings are kept on ${where} and nowhere else. Your other phones and browsers that sync through it get the same settings.`}
          on={choice.on}
          disabled={turn.busy}
          onToggle={() => void turn.run(!choice.on)}
        />
        {choice.on &&
          WHAT.map((w) => (
            <SwitchRow
              key={w.category}
              label={w.label}
              hint={w.hint}
              on={choice.categories.includes(w.category) || adding === w.category || later.includes(w.category)}
              disabled={turn.busy || add.busy}
              onToggle={() => toggle(w.category)}
            />
          ))}
      </div>
      {!choice.on && stoppedAt && (
        <p className="set-note" role="status">
          Off since somebody else signed in at {placeOf(stoppedAt)}.
        </p>
      )}
      {options.length > 1 && (
        <div className="set-form">
          <div className="sync-source">
            <Select label="Sync through" options={options} value={choice.through} onChange={choose} disabled={turn.busy} />
            {host && <span aria-hidden="true">{chosen?.name ?? st.homeName}</span>}
          </div>
          {host && (
            <small className="set-hint">
              {host}
              {signedOut ? ", signed out" : ""}
            </small>
          )}
        </div>
      )}
      <ErrorText error={turn.error ?? add.error} />
      {error && (
        <p className="set-note" role="alert">
          {error}
        </p>
      )}
      {choice.on && !via && (
        <p className="set-note" role="status">
          Sync is paused: this browser isn't signed in to {where}. Sign in under Settings → Sources, or choose another source.
        </p>
      )}
      {choice.on && via && unnamed && (
        <p className="set-note" role="status">
          Sync waits until you sign out of {where} and in again under Settings → Sources.
        </p>
      )}
      <p className="set-note">
        {choice.on && choice.joined && via && last && !unnamed && !saving
          ? `Synced through ${where} ${timeAgo(last) === "now" ? "just now" : `${timeAgo(last)} ago`}. `
          : ""}
        {offerHosted ? `Cadenza Hosted keeps your settings on ${HOSTED_LINK_HOST}: you sign in there once in this browser. ` : ""}
        {st.enabled ? "Any source this browser is signed in to can be the one. " : ""}
        Choose the same source on every phone and browser. Never synced: sign-ins, approvals and keys. Each phone and browser signs in to
        each source itself. The phone app also syncs your list of sources.
      </p>
      {(offerHosted || (choice.on && via)) && (
        <div className="btn-row">
          {offerHosted && <Button onClick={hosted}>Sync through Cadenza Hosted</Button>}
          {choice.on && via && <Button onClick={() => setStopping(true)}>Stop here and delete synced settings</Button>}
        </div>
      )}
      {asking && who !== undefined && (
        <Dialog title="Which settings?" onClose={close}>
          <p className="dlg-hint">
            {where}
            {who && `, signed in as ${who},`} has {asking === "empty" ? "no settings yet" : "settings from another device"}.
          </p>
          <ErrorText error={answer.error} />
          <div className="dlg-actions stack">
            <Button busy={answer.busy} onClick={() => void answer.run("mine")}>
              Use this browser's
            </Button>
            {asking !== "empty" && (
              <Button variant="pri" busy={answer.busy} onClick={() => void answer.run("theirs")}>
                Use synced settings
              </Button>
            )}
          </div>
        </Dialog>
      )}
      {stopping && via && (
        <Confirm
          title="Stop settings sync?"
          confirmLabel="Stop and delete"
          danger
          onClose={() => setStopping(false)}
          onConfirm={async () => {
            await via.call("synced-settings-clear");
            setSyncChoice({ ...choice, on: false, joined: false });
            say("Settings sync is off in this browser, and the synced settings are deleted");
          }}
        >
          <p>
            Sync turns off in this browser, and the settings kept on {where} are deleted. Your other phones and browsers keep their
            settings; any that still sync send their settings again the next time they sync, so turn it off there too.
          </p>
        </Confirm>
      )}
    </section>
  );
}
