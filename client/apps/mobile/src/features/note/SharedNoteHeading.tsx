// A shared title belongs to the owner. Even expanded, it must leave room to read and copy the note.
import { useState } from "react";
import { ScrollView, StyleSheet, View } from "react-native";
import { topLine, type NoteOwner } from "@cadenza/app-state";
import type { Client, SyncEngine } from "@cadenza/app-transport";
import { useSharing } from "../sharing/useSharing";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { Button } from "../../ui/Button";
import { S } from "@cadenza/strings";
import { MemberLine } from "../artifact/member/MemberLine";
import { PeopleRows } from "../sharing/PeopleRows";
import { MONO, SANS, useTheme } from "../../theme";
import { Text } from "../../ui/Text";
import { Title } from "../../ui/Title";

interface Place {
  name: string;
  client: Client;
  sync: SyncEngine;
}

export function SharedNoteHeading(props: { owner: NoteOwner; closed: boolean; title: string; place?: Place; id?: string }) {
  const { colors } = useTheme();
  const [whole, setWhole] = useState(false);
  const [open, setOpen] = useState(false);
  const { whose } = topLine({ owner: props.owner, role: "edit" });
  return (
    <>
      <ScrollView testID="note-heading" style={styles.heading}>
        <View style={styles.meta}>
          {props.place?.name ? <Text style={[styles.words, { color: colors.muted }]}>In {props.place.name}</Text> : null}
          {props.closed ? (
            <Text testID="note-whose" style={[styles.words, { color: colors.muted }]}>
              {whose}
            </Text>
          ) : (
            <MemberLine member={{ owner: props.owner, role: "edit" }} onPress={() => setOpen(true)} />
          )}
        </View>
        <Title
          accessibilityRole="header"
          accessibilityState={{ expanded: whole }}
          accessibilityHint={whole ? "Collapse title" : "Show full title"}
          numberOfLines={whole ? undefined : 2}
          onPress={() => setWhole(!whole)}
          style={[styles.title, { color: colors.text }]}
        >
          {props.title}
        </Title>
      </ScrollView>
      {open && !props.closed && props.place && props.id ? (
        <NotePeople place={props.place} id={props.id} close={() => setOpen(false)} />
      ) : null}
    </>
  );
}

function NotePeople({ place, id, close }: { place: Place; id: string; close: () => void }) {
  const { sharing, error, reload } = useSharing(place, id);
  return (
    <Sheet visible title={S.member.people} onClose={close}>
      {sharing ? <PeopleRows owner={sharing.owner} people={sharing.people} client={place.client} /> : null}
      {error ? (
        <>
          <Note tone="error">{error}</Note>
          <Button title="Try again" onPress={reload} />
        </>
      ) : !sharing ? (
        <Note>Loading…</Note>
      ) : null}
    </Sheet>
  );
}

const styles = StyleSheet.create({
  heading: { flexGrow: 0, maxHeight: "30%" },
  meta: {
    width: "100%",
    maxWidth: 720,
    alignSelf: "center",
    flexDirection: "row",
    flexWrap: "wrap",
    alignItems: "center",
    gap: 6,
    paddingHorizontal: 20,
    minHeight: 32,
  },
  words: { flexShrink: 1, fontFamily: MONO, fontSize: 13, lineHeight: 19 },
  title: {
    width: "100%",
    maxWidth: 720,
    alignSelf: "center",
    fontFamily: SANS,
    fontSize: 22,
    lineHeight: 28,
    fontWeight: "700",
    paddingHorizontal: 20,
    paddingVertical: 6,
  },
});
