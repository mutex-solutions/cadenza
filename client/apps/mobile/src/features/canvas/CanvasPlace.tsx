import { useState } from "react";
import { StyleSheet, View } from "react-native";
import { sourceHint, type Source } from "@cadenza/app-state";
import { useShell } from "../../app/shell";
import { errorText, useApp } from "../../context";
import { placesOf } from "../../lib/newPlace";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Chip } from "../../ui/Chip";
import { Icon } from "../../ui/Icon";
import { Note } from "../../ui/Note";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { Text } from "../../ui/Text";
import type { MoveCanvas } from "./useMoving";

const words = {
  choose: "Keep this canvas in",
  inPlace: (name: string) => `In ${name}`,
  moving: "Moving…",
  moved: (to: string) => `Moved to ${to}. Still private.`,
  movedLeft: (to: string, from: string) =>
    `Moved to ${to}. A draft may still be in ${from}, maybe with other text: look at it before you discard it.`,
  notMoved: (to: string, why: string) => `Not moved to ${to}. ${why}`,
} as const;

/** Which source the canvas lives in, and until it is published the choice of another, for this canvas only. */
export function CanvasPlace(props: { move: MoveCanvas; published: boolean; disabled: boolean; onMoving: (moving: boolean) => void }) {
  const { colors } = useTheme();
  const { sourceId } = useApp();
  const { sources, nav, toast } = useShell();
  const [choosing, setChoosing] = useState(false);
  const [moving, setMoving] = useState(false);
  const [problem, setProblem] = useState("");
  const places = placesOf(sources);
  const here = sources.conns[sourceId]?.source.name;
  if (!here) return null;

  async function choose(to: Source) {
    setChoosing(false);
    setProblem("");
    const client = sources.conns[to.id]?.client;
    if (to.id === sourceId || !client) return;
    setMoving(true);
    props.onMoving(true);
    try {
      const out = await props.move(client);
      if (!out) return;
      if (out.left) toast(words.movedLeft(to.name, here ?? ""));
      else if (out.id) toast(words.moved(to.name));
      nav({ type: "replace", screen: { name: "canvas", source: to.id, draft: out.id } });
    } catch (e) {
      setProblem(words.notMoved(to.name, errorText(e)));
    } finally {
      setMoving(false);
      props.onMoving(false);
    }
  }

  const label = moving ? words.moving : words.inPlace(here);
  return (
    <View style={styles.place}>
      {props.published || moving || places.length < 2 ? (
        <Text testID="canvas-place" accessibilityLiveRegion="polite" style={[styles.where, { color: colors.muted }]}>
          {label}
        </Text>
      ) : (
        <Chip
          testID="canvas-place"
          label={label}
          trailing={(c) => <Icon name="down" size={16} color={c} />}
          menu
          disabled={props.disabled}
          accessibilityLabel={`${words.choose}, ${here}`}
          onPress={() => setChoosing(true)}
        />
      )}
      {problem ? (
        <Note tone="error" testID="canvas-not-moved">
          {problem}
        </Note>
      ) : null}
      <Sheet visible={choosing} title={words.choose} onClose={() => setChoosing(false)} testID="canvas-places">
        <CellGroup>
          {places.map((p) => (
            <SheetItem
              key={p.id}
              kind="radio"
              label={p.name}
              hint={sourceHint(places, p)}
              checked={p.id === sourceId}
              onPress={() => void choose(p)}
              testID={`canvas-place-${p.id}`}
            />
          ))}
        </CellGroup>
      </Sheet>
    </View>
  );
}

const styles = StyleSheet.create({
  place: { alignItems: "flex-start", gap: 6 },
  where: { fontFamily: MONO, fontSize: 13, lineHeight: 32 },
});
