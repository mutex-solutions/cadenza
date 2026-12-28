import { useEffect, useState } from "react";
import { SHOWS_TITLE, showsChoices, showsNow, showsReaders, showsWaits, withShows } from "@cadenza/app-state";
import type { NotificationSettings, PushConfig } from "@cadenza/app-transport/api";
import { useApp } from "../../context";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Note } from "../../ui/Note";
import { SectionLabel } from "../../ui/SectionLabel";

/**
 * What a notification shows: one of three, each with an example of its words, and who can read them on the way. It
 * stands on its own, wherever the notification settings are.
 */
export function NotificationShows(props: {
  prefs: NotificationSettings;
  busy: boolean;
  onChange: (change: (now: NotificationSettings) => NotificationSettings) => void;
}) {
  const { client } = useApp();
  const [push, setPush] = useState<PushConfig | null>();
  useEffect(() => {
    // A server that can't say gets the words for the usual route.
    client.call("push-config").then(setPush, () => setPush(null));
  }, [client]);
  const now = showsNow(props.prefs);
  const readers = showsReaders(push);
  return (
    <>
      <SectionLabel>{SHOWS_TITLE}</SectionLabel>
      <CellGroup testID="notification-shows">
        {showsChoices(props.prefs).map((c) => (
          <Cell
            key={c.value}
            role="radio"
            title={c.label}
            sub={`${c.example.title}\n${c.example.body}`}
            accessibilityLabel={`${c.label}, for example: ${c.example.title}. ${c.example.body}`}
            checked={now === c.value}
            disabled={props.busy || showsWaits(c.value, push)}
            onPress={() => now !== c.value && props.onChange((s) => withShows(s, c.value))}
          />
        ))}
      </CellGroup>
      {readers ? <Note>{readers}</Note> : null}
    </>
  );
}
