import { useEffect, useRef, useState, useSyncExternalStore } from "react";
import {
  SHOWS_TITLE,
  SHOWS_TOAST,
  type Shows,
  showsChoices,
  showsMore,
  showsNow,
  showsReaders,
  showsWaits,
  withShows,
} from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { savesMore, showsSending } from "../../app/notificationShows.ts";
import { useServices } from "../../app/services.tsx";
import type { Say } from "./Notice.tsx";

const UNSAVED = {
  more: "Not saved. Try again.",
  less: "Not saved on the server yet. Cadenza tries again by itself.",
};

/**
 * What a notification shows: one of three, each with an example of its words, and who can read them on the way. It
 * stands on its own, wherever the notification settings are. While a choice is saved the others are not disabled,
 * which would take the keyboard's focus away: the newest one shows at once and goes out last. One to show more says
 * Saving… until the server has it. An older server, without a number for the choice, gets the last one picked meanwhile
 * through onChange; any other gets each as app/notificationShows.ts says.
 */
export function NotificationShows(props: {
  prefs: NotificationSettings;
  busy: boolean;
  say: Say;
  onChange: (change: (now: NotificationSettings) => NotificationSettings) => void;
}) {
  const { client } = useServices();
  const [push, setPush] = useState<PushConfig | null>();
  useEffect(() => {
    // A server that can't say gets the words for the usual route.
    client.call("push-config").then(setPush, () => setPush(null));
  }, [client]);
  const [picked, setPicked] = useState<ReturnType<typeof showsNow>>();
  const sent = useRef<typeof picked>(undefined);
  const { busy, onChange } = props;
  useEffect(() => {
    if (busy || picked === undefined) return;
    if (sent.current === picked) {
      // Saved, or not: what the server has is shown again.
      sent.current = undefined;
      setPicked(undefined);
      return;
    }
    sent.current = picked;
    onChange((s) => withShows(s, picked));
  }, [busy, picked, onChange]);
  const sending = showsSending(client);
  const state = useSyncExternalStore(sending.subscribe, sending.getState);
  const { trying, next, busy: underWay, unsaved } = state;
  const server = sending.newest(props.prefs);
  const now = picked ?? next ?? trying ?? sending.kept()?.shows ?? showsNow(server);
  const pick = async (shows: Shows) => {
    if (!server.shows_rev) setPicked(shows);
    else if (await sending.choose(server, shows)) props.say(SHOWS_TOAST[showsNow(sending.newest(server))]);
  };
  const saving = savesMore(state) || (!!picked && showsMore(picked, showsNow(server)));
  const readers = showsReaders(push);
  return (
    <>
      <h3 className="set-lbl">{SHOWS_TITLE}</h3>
      <fieldset className="set-radios" aria-busy={busy || !!underWay || !!next}>
        <legend className="sr-only">{SHOWS_TITLE}</legend>
        {showsChoices(props.prefs).map((c) => (
          <label key={c.value} className="set-radio">
            <input
              type="radio"
              name="notification-shows"
              checked={now === c.value}
              disabled={showsWaits(c.value, push)}
              onChange={() => void pick(c.value)}
            />
            <span>
              {c.label}
              <small className="set-example">
                <b>{c.example.title}</b> <span>{c.example.body}</span>
              </small>
            </span>
          </label>
        ))}
      </fieldset>
      {unsaved && <small role="alert">{UNSAVED[unsaved]}</small>}
      <div className="set-room">
        <p className="set-note" role="status">
          {saving && "Saving…"}
        </p>
        {readers && <p className="set-note">{readers}</p>}
      </div>
    </>
  );
}
