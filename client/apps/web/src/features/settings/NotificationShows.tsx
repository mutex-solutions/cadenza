import { useEffect, useRef, useState } from "react";
import { SHOWS_TITLE, showsChoices, showsNow, showsReaders, showsWaits, withShows } from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { useServices } from "../../app/services.tsx";

/**
 * What a notification shows: one of three, each with an example of its words, and who can read them on the way. It
 * stands on its own, wherever the notification settings are. While a choice is saved the others are not disabled,
 * which would take the keyboard's focus away: the last one picked meanwhile is saved next.
 */
export function NotificationShows(props: {
  prefs: NotificationSettings;
  busy: boolean;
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
  const now = picked ?? showsNow(props.prefs);
  const readers = showsReaders(push);
  return (
    <>
      <h3 className="set-lbl">{SHOWS_TITLE}</h3>
      <fieldset className="set-radios" aria-busy={props.busy}>
        <legend className="sr-only">{SHOWS_TITLE}</legend>
        {showsChoices(props.prefs).map((c) => (
          <label key={c.value} className="set-radio">
            <input
              type="radio"
              name="notification-shows"
              checked={now === c.value}
              disabled={showsWaits(c.value, push)}
              onChange={() => setPicked(c.value)}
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
      {readers && <p className="set-note">{readers}</p>}
    </>
  );
}
