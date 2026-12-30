/**
 * Settings → This browser → Settings sync: off until turned on; sign-ins never sync. The person chooses the source to
 * sync through: this server, or another source this browser is signed in to, Cadenza Hosted included. The first
 * time, when that source already holds settings, it asks whose to keep. Stopping deletes what the source
 * keeps; other devices still on send their settings again when they next sync.
 */
import { useEffect, useRef, useState } from "react";
import { Button, Confirm, Dialog, ErrorText, Select, SwitchRow, useAction } from "@cadenza/ui-web";
import { HOSTED_LINK_HOST, HOSTED_URL, sourceId, timeAgo, type JoinMode, type SyncCategory } from "@cadenza/app-state";
import { useServices } from "../../app/services.tsx";
import { join, setSyncChoice, syncClient, syncThrough, turnOn, useSyncChoice } from "../../app/settingsSync.ts";
import { rememberAlso } from "../sources/also.ts";
import { sourceNames } from "../sources/sourceNames.ts";
import { useSources } from "../sources/useSources.ts";
import type { Say } from "./Notice.tsx";
import "../sources/registry.ts";

const WHAT: { category: SyncCategory; label: string; hint: string }[] = [
  { category: "appearance", label: "Appearance", hint: "Theme, style, colours, font and text size." },
  { category: "notifications", label: "Notifications", hint: "Which kinds notify you, what they show and quiet hours." },
  { category: "notes", label: "Notes", hint: "Who can read a new note. Needs a server on 0.3.7 or newer." },
];

export function SettingsSyncSection({ say }: { say: Say }) {
  const { client, sources } = useServices();
  const st = useSources();
  const { choice, last, completed } = useSyncChoice();
  const [stopping, setStopping] = useState(false);
  const [asking, setAsking] = useState(false);
  const [error, setError] = useState("");
  const here = typeof location === "undefined" ? "this server" : location.host;
  const signedIn = st.sources.filter((v) => v.status !== "signed-out");
  const chosen = st.sources.find((v) => v.source.url === choice.through)?.source;
  const { hint } = sourceNames(st);
  const host = choice.through ? chosen && hint(chosen.id) : hint("");
  // Where the settings are kept: the source's address, with its name when it has one of its own.
  const hereLabel = `${st.homeName} (${here})`;
  const local = host ? hereLabel : here;
  const where = !choice.through
    ? local
    : chosen && chosen.name !== chosen.id
      ? `${chosen.name} (${sourceId(chosen.url)})`
      : sourceId(choice.through);
  const via = syncClient(client, sources, choice.through);
  const options = [
    { value: "", label: hereLabel },
    ...signedIn.map(({ source }) => ({ value: source.url, label: `${source.name} (${sourceId(source.url)})` })),
  ];
  const signedOut = !options.some((o) => o.value === choice.through);
  if (signedOut) options.push({ value: choice.through, label: `${where}, signed out` });
  const offerHosted = st.enabled && !st.hostedOff && here !== HOSTED_LINK_HOST && !st.sources.some((v) => v.source.url === HOSTED_URL);

  const turn = useAction(async (on: boolean) => {
    if (!on) {
      setSyncChoice({ ...choice, on: false });
      return;
    }
    const to = syncClient(client, sources);
    if (to && (await turnOn(client, to))) setAsking(true);
  });
  // A source chosen while adding it still needs its first-time answer here.
  const resume = useRef(choice.on && !choice.joined);
  const { run } = turn;
  useEffect(() => {
    if (!resume.current || !via) return;
    resume.current = false;
    void run(true);
  }, [via, run]);
  const pending = useRef<{ id: symbol; mode: JoinMode } | null>(null);
  const answer = useAction(async (mode: JoinMode) => {
    if (!via) return;
    const id = Symbol();
    pending.current = { id, mode };
    await join(client, via, mode, id);
  });
  // Focus can finish this answer after the original request failed.
  const { setError: clearAnswerError } = answer;
  useEffect(() => {
    if (!pending.current || pending.current.id !== completed) return;
    const { mode } = pending.current;
    pending.current = null;
    clearAnswerError(null);
    setAsking(false);
    say(mode === "theirs" ? "This browser now uses your synced settings" : "Your other devices will use this browser's settings");
  }, [completed, clearAnswerError, say]);
  const toggle = (c: SyncCategory) => {
    const adding = !choice.categories.includes(c);
    setSyncChoice({ ...choice, categories: adding ? [...choice.categories, c] : choice.categories.filter((x) => x !== c) });
    // A category turned back on asks again whose settings to keep.
    if (adding) void turn.run(true);
  };
  const choose = (through: string) => {
    syncThrough(through);
    if (choice.on) void turn.run(true);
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
      <div className="set-cells">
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
              on={choice.categories.includes(w.category)}
              disabled={turn.busy}
              onToggle={() => toggle(w.category)}
            />
          ))}
      </div>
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
      <ErrorText error={turn.error} />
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
      <p className="set-note">
        {choice.on && choice.joined && via && last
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
      {asking && (
        <Dialog
          title="Which settings?"
          onClose={() => {
            pending.current = null;
            answer.setError(null);
            setAsking(false);
            setSyncChoice({ ...choice, on: false, joined: false });
          }}
        >
          <p className="dlg-hint">{where} has settings from another device.</p>
          <ErrorText error={answer.error} />
          <div className="dlg-actions stack">
            <Button busy={answer.busy} onClick={() => void answer.run("mine")}>
              Use this browser's
            </Button>
            <Button variant="pri" busy={answer.busy} onClick={() => void answer.run("theirs")}>
              Use synced settings
            </Button>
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
