/** Which copies of an artifact show an agent's versions without you: said before editing can be allowed. */
import { useEffect, useState } from "react";
import type { StyleProp, TextStyle } from "react-native";
import { editWords, loadFollowing } from "@cadenza/app-state";
import { useApp } from "../../context";
import { Text } from "../../ui/Text";

/** The lines for one artifact, asked again when a copy changes; undefined until they are known. No id asks nothing. */
export function useFollowing(id: string | undefined): string[] | undefined {
  const { client, sync } = useApp();
  const [round, again] = useState(0);
  const [known, setKnown] = useState<{ of: string; lines: string[] }>();
  const of = `${id}/${round}`;
  useEffect(() => sync.onChange((e) => void ((!e || (e.kind === "copy.changed" && e.thread === id)) && again((n) => n + 1))), [sync, id]);
  useEffect(() => {
    let live = true;
    if (id) void loadFollowing(client, id).then((lines) => live && setKnown({ of, lines }));
    return () => {
      live = false;
    };
  }, [client, id, of]);
  return known?.of === of ? known.lines : undefined;
}

export function FollowingLines(props: { lines: string[] | undefined; style: StyleProp<TextStyle> }) {
  return (props.lines ?? [editWords.checking]).map((l) => (
    <Text key={l} style={props.style}>
      {l}
    </Text>
  ));
}
