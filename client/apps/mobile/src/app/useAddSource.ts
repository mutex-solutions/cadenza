/**
 * What a finished sign-in does: keeps the source, goes back to where the person was, opens the link that asked for the
 * sign-in, and shows a new account its @name.
 */
import { useEffect, useState } from "react";
import { sourceWords } from "@cadenza/app-state";
import { createClient, type Client } from "@cadenza/app-transport";
import { STORE_KEYS } from "../lib/storeKeys";
import { secureStore } from "../native/secureStore";
import { homeFetch } from "../lib/homeFetch";
import type { SourceToken } from "../lib/sourceStore";
import type { Screen } from "../lib/nav";
import { inTime, nameToAsk } from "./nameToAsk";
import { useShell } from "./shell";
import { useAlso, type Also } from "./useAlso";
import { routeLink } from "../features/links/route";
import { useLinkOpener } from "./useLinkOpener";

async function recoveryReminder(client: Client, source: string) {
  if (!(await client.call("passkeys")).old_recovery_codes) return null;
  const { owner_id } = await client.call("me");
  const id = JSON.stringify([source, owner_id]);
  const seen = (await secureStore.getItemAsync(STORE_KEYS.recoverySeen)) ?? "";
  if (!owner_id || seen.split("\n").includes(id)) return null;
  return () => secureStore.setItemAsync(STORE_KEYS.recoverySeen, `${id}\n${seen}`);
}

export function useAddSource(top: Screen): (url: string, token: SourceToken, also: Also, given?: string) => Promise<void> {
  const { sources, nav, toast } = useShell();
  const alsoUse = useAlso();
  const { open } = useLinkOpener();
  const [next, setNext] = useState<{ source: string; link: string }>();
  const there = !!next && !!sources.conns[next.source]?.signedIn;
  useEffect(() => {
    if (!there || !next) return;
    setNext(undefined);
    open(next.link);
  }, [there, next, open]);
  return async (url, token, also, given) => {
    // Asked beside the sign-in, so that the library doesn't show for a moment first. The sign-in doesn't wait for it.
    const client = createClient({ baseUrl: url, token: () => (token.kind === "app" ? token.access : token.token), fetch: homeFetch() });
    const asked = nameToAsk(client, top.name === "add-source" && !!top.toOpen);
    const s = await sources.add(url, token, given);
    const name = sourceWords(sources.list, s);
    toast(`Signed in to ${name}`);
    void inTime(recoveryReminder(client, s.id).catch(() => null)).then((remember) => {
      if (!remember || !sources.isSignedIn(s.id, token)) return;
      toast(`Replace your shorter recovery codes for ${name} in Settings → Account on the web.`, undefined, 0);
      void remember().catch(() => undefined);
    });
    alsoUse(s, also);
    if (top.name === "add-source" || top.name === "welcome") nav({ type: "pop" });
    // From the first-run Welcome (maybe shown over Settings after the last source was removed): the library.
    else nav({ type: "reset", screen: { name: "library" } });
    // Only of the server just signed in to: its address can have been changed on the way.
    const link = top.name === "add-source" ? top.link : undefined;
    setNext(link && routeLink(link, [s], () => true).kind !== "sign-in" ? { source: s.id, link } : undefined);
    void inTime(asked).then((name) => {
      // Signed out or removed meanwhile, the source has no screen to show; somebody else's sign-in has its own.
      if (name && sources.isSignedIn(s.id, token)) nav({ type: "offer", screen: { name: "your-name", source: s.id, ...name } });
    });
  };
}
