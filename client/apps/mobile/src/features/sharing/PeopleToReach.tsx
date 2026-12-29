/** The field for people with those its server offers under it, wherever what it is for goes. */
import { useRef, useState, useSyncExternalStore, type ComponentRef, type ReactNode } from "react";
import { StyleSheet, View } from "react-native";
import { sourceForUrl, type NameLine, type PeopleList, type ShareCopies } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { useApp } from "../../context";
import { useSheetScroll } from "../../ui/sheetScroll";
import { OfferedPeople } from "../names/OfferedPeople";
import { useNameLineState } from "../names/useNameLine";
import { PeopleField } from "./PeopleField";

export function PeopleToReach(props: {
  people: PeopleList;
  label: string;
  /** What the empty field says, when it isn't the usual. */
  empty?: string;
  hosts: ShareCopies["hosts"];
  /** The source it goes through; "" is this one. */
  hostId: string;
  /** That source's name, when there are several to go through. */
  server?: string;
  /** That source's name, when it is another one. */
  on?: string;
  line: NameLine | undefined;
  onSubmit: () => void;
  /** Shown while nobody is offered. */
  children?: ReactNode;
}) {
  const { people, line } = props;
  const { client } = useApp();
  const { sources } = useShell();
  const { boxes, typed } = useSyncExternalStore(people.subscribe, people.getState);
  const known = useNameLineState(line)?.field === "known";
  const [typing, setTyping] = useState(false);
  const who = useRef<ComponentRef<typeof View>>(null);
  const show = useSheetScroll();
  // People belong to the server it goes through: only a source you are signed in to here can say who they are.
  const host = props.hosts.find((h) => h.id === props.hostId);
  const all = Object.values(sources.conns).map((c) => c.source);
  const conn = host && sources.conns[sourceForUrl(all, host.url)?.id ?? ""];
  const asks = host ? (conn?.signedIn ? conn.client : undefined) : client;
  return (
    <View ref={who} testID="share-who" collapsable={false} style={styles.who} onLayout={() => typing && show(who.current)}>
      <PeopleField
        people={people}
        on={props.on}
        label={props.label}
        empty={props.empty}
        onSubmit={props.onSubmit}
        onFocus={() => {
          setTyping(true);
          show(who.current);
        }}
      />
      {asks ? (
        <OfferedPeople
          client={asks}
          typed={typing ? typed : undefined}
          chosen={boxes.map((b) => b.name)}
          server={props.server}
          known={known}
          onPick={(name) => people.choose(name)}
          otherwise={props.children}
        />
      ) : (
        props.children
      )}
    </View>
  );
}

const styles = StyleSheet.create({ who: { gap: 10 } });
