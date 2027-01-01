import { useEffect, useState } from "react";
import type { Client } from "@cadenza/app-transport";
import { signedInAs } from "@cadenza/app-state";

/** Who is signed in at a source: undefined until it has answered, "" when it doesn't say. Asked again when again changes. */
export function useSignedInThere(client: Client | undefined, again: boolean): string | undefined {
  const [heard, setHeard] = useState<{ client: Client; name: string }>();
  useEffect(() => {
    if (!client) return;
    let live = true;
    void signedInAs(client).then((name) => {
      if (live) setHeard({ client, name });
    });
    return () => {
      live = false;
    };
  }, [client, again]);
  if (!client) return "";
  return heard?.client === client ? heard.name : undefined;
}
