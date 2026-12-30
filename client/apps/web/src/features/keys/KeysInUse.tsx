/** The group "Keys in use" of the library. It checks requests and seals nothing, so the sealing isn't loaded for it. */
import { useLayoutEffect, useRef, useState } from "react";
import { inUseRows } from "@cadenza/app-state/keys/receipt";
import { KeyRequests } from "@cadenza/app-state/keys/requests";
import type { KeyParts } from "@cadenza/app-state/keys/parts";
import { keyChecks, keyPins } from "@cadenza/key-card";
import { agentKeys } from "@cadenza/strings/agentKeys";
import { ErrorText, Icon } from "@cadenza/ui-web";
import { useServices } from "../../app/services.tsx";
import { KeyRows } from "./KeyRows.tsx";
import { browserPins } from "./pinStore.ts";
import { keepKeysRoom, KeysRoom, keysRoom } from "./room.tsx";
import { useNow } from "./useNow.ts";
import { useWatched } from "./useWatched.ts";

const tools: KeyParts = {
  crypto: { ...keyChecks, sealAnswer: () => Promise.reject(new Error("nothing is sealed here")) },
  pins: keyPins,
  store: browserPins,
};
/** Nobody waits for an answer here. */
const EVERY_MS = 15_000;

/**
 * Nothing at all while no key is in use, also when that can't be read: the library is about artifacts. Where there was
 * a group, now or when the library was last open, its room stays until the library is left, and says when it is empty.
 */
export function KeysInUse() {
  const { client } = useServices();
  const [list, { rows, failed, stopping }] = useWatched(() => new KeyRequests(client, tools, EVERY_MS));
  const now = useNow();
  const group = useRef<HTMLDivElement>(null);
  const [room, setRoom] = useState(keysRoom);
  const used = inUseRows(rows ?? []);
  const some = used.length > 0;
  useLayoutEffect(() => {
    const height = some ? (group.current?.offsetHeight ?? 0) : 0;
    if (rows) keepKeysRoom(height);
    if (height > room) setRoom(height);
  }, [some, rows, failed, room]);
  if (!some && !failed && !room) return null;
  if (!rows) return <KeysRoom />;
  return (
    <section className="keys" aria-labelledby="keys-in-use" style={{ minHeight: room }}>
      <div ref={group} className="key-lib">
        <h2 id="keys-in-use">
          <Icon name="key" size={16} />
          {agentKeys.libraryGroup}
        </h2>
        <ErrorText error={failed} />
        {some ? (
          <KeyRows rows={used} now={now} use stopping={stopping} onStop={(id) => void list.stop(id)} />
        ) : (
          <p className="key-none">{agentKeys.emptyUse}</p>
        )}
      </div>
    </section>
  );
}
