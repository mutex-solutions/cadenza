import { useEffect, useMemo, useState } from "react";
import { AppState } from "react-native";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { systemLimit } from "../../native/notifications";
import { notifyState, stoppedBy, type NotifyState } from "../../lib/notifyAsk";
import { PHONE_SYSTEM } from "../../native/phoneSystem";
import { Cell } from "../../ui/Cell";
import { CellGroup } from "../../ui/CellGroup";
import { Sheet } from "../../ui/Sheet";

const words = S.notifications;

/** Settings, first page: whether this phone gets notifications, and the way to where they are turned on. */
export function NotificationsRow(props: { onOpen: (source: string) => void }) {
  const { sources, store } = useShell();
  const [states, setStates] = useState<Record<string, NotifyState>>();
  /** Only the phone's settings let them through, also before they were ever on. */
  const [shut, setShut] = useState(false);
  const [choosing, setChoosing] = useState(false);
  const { list, conns } = sources;
  const signedIn = useMemo(() => (list ?? []).filter((s) => conns[s.id]?.signedIn), [list, conns]);
  useEffect(() => {
    let live = true;
    const read = async () => {
      const limit = await systemLimit();
      const all = await Promise.all(
        signedIn.map(async (s) => [s.id, notifyState(await store.notifyKept(s.id), stoppedBy(limit))] as const),
      );
      if (!live) return;
      setStates(Object.fromEntries(all));
      setShut(!!limit?.blocked && !limit.canAsk);
    };
    const now = () => void read().catch(() => undefined);
    now();
    const sub = AppState.addEventListener("change", (state) => state === "active" && now());
    return () => {
      live = false;
      sub.remove();
    };
  }, [signedIn, store]);
  if (!signedIn.length) return null;
  const said = () => {
    if (!states) return undefined;
    const at = Object.values(states);
    if (shut || at.includes("blocked")) return words.rowBlocked(PHONE_SYSTEM);
    const on = at.filter((state) => state === "on").length;
    if (!on) return words.rowOff;
    return signedIn.length === 1 ? words.rowOn : words.rowOnFor(on, signedIn.length);
  };
  return (
    <>
      <CellGroup>
        <Cell
          testID="notifications-row"
          title="Notifications"
          sub={said()}
          chevron
          onPress={() => (signedIn[1] ? setChoosing(true) : signedIn[0] && props.onOpen(signedIn[0].id))}
        />
      </CellGroup>
      <Sheet visible={choosing} title={words.whichSource} onClose={() => setChoosing(false)} testID="notifications-sources">
        <CellGroup>
          {signedIn.map((s) => (
            <Cell
              key={s.id}
              testID={`notifications-${s.id}`}
              title={s.name}
              sub={states?.[s.id] === "on" ? words.rowOn : words.rowOff}
              chevron
              onPress={() => {
                setChoosing(false);
                props.onOpen(s.id);
              }}
            />
          ))}
        </CellGroup>
      </Sheet>
    </>
  );
}
