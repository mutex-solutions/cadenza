/** Where the library shows the keys in use. It is small and has no word about keys: the rest loads for a source that offers them. */
import { useEffect, useState } from "react";
import { askKeys, keysKnown, whenKeysKnown } from "@cadenza/app-state/keys/switch";
import { useServices } from "../../app/services.tsx";
import { keepKeysRoom, KeysRoom } from "./room.tsx";
import { keyGroup } from "./switch.ts";
import { useKeyScreens } from "./useKeyScreens.ts";

export function LibraryKeys() {
  const { client } = useServices();
  const url = client.baseUrl || location.origin;
  const { screens } = useKeyScreens(client, url, keyGroup);
  /** The source said that it offers none. While it only didn't answer, the room stays. */
  const [none, setNone] = useState(() => keysKnown(client, url) === false);
  useEffect(() => {
    const stop = whenKeysKnown(client, url, (offered) => setNone(offered === false));
    // Usually something else asked already what the server can do.
    if (keysKnown(client, url) === undefined) void askKeys(client);
    return stop;
  }, [client, url]);
  useEffect(() => {
    if (none) keepKeysRoom(0);
  }, [none]);
  if (none) return null;
  return screens ? <screens.KeysInUse /> : <KeysRoom />;
}
