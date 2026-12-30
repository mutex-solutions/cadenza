/** The keys in use on every source of the library that offers them. For any other source nothing loads and nothing shows. */
import { useEffect } from "react";
import { View } from "react-native";
import type { Client } from "@cadenza/app-transport";
import { useShell } from "../../app/shell";
import { useKeysRoom } from "./keysRoom";
import { useKeyScreens } from "./useKeyScreens";

export function KeysInLibrary() {
  const { sources, nav } = useShell();
  const signedIn = (sources.list ?? []).flatMap((source) => {
    const conn = sources.conns?.[source.id];
    return conn?.signedIn ? [{ source, client: conn.client }] : [];
  });
  return signedIn.map(({ source: { id, url, name }, client }) => (
    <OfSource
      key={id}
      id={id}
      client={client}
      url={url}
      name={signedIn.length > 1 ? name : undefined}
      onOpen={(request) => nav({ type: "push", screen: { name: "agent-keys", source: id, client, request } })}
    />
  ));
}

function OfSource(props: { id: string; client: Client; url: string; name?: string; onOpen: (request: string) => void }) {
  const { screens, none } = useKeyScreens(props.client, props.url);
  const { room, keep } = useKeysRoom(props.id);
  useEffect(() => {
    if (none && room) keep(0);
  });
  if (none) return null;
  if (screens)
    return <screens.LibraryKeys client={props.client} sourceName={props.name} onOpen={props.onOpen} room={room} onHeight={keep} />;
  return room ? <View testID="keys-room" style={{ height: room }} /> : null;
}
