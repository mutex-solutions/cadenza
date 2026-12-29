import { useEffect, useRef, useState } from "react";
import { Image, StyleSheet, View } from "react-native";
import { Text } from "../../ui/Text";
import { rowThumb, type RowItem } from "@cadenza/app-state";
import type { LibraryItem } from "@cadenza/app-transport/api";
import { pictureOf, type KeptThumbs } from "../../lib/kept/thumbs";
import { MONO, useTheme } from "../../theme";
import { failedPictures } from "./sameRow";

export type ThumbKeeper = Pick<KeptThumbs, "get" | "loads">;

/**
 * A row's thumbnail (56×44): its first image, a file's type, or a few lines of "text". Decoration only. A picture
 * shows from the copy kept on the phone, so it is there at once and without the source; one not kept yet comes from
 * the source, which keeps it (KeptThumbs).
 */
export function Thumb(props: { item: LibraryItem; thumbs?: ThumbKeeper }) {
  const { colors } = useTheme();
  // A link that has run out, with no kept copy, leaves the row showing the file's type.
  const [failed, setFailed] = useState<string>();
  const t = rowThumb(props.item as RowItem, failed);
  const url = t.kind === "image" ? t.url : "";
  const { thumbs } = props;
  // The picture to draw; undefined while the phone looks for its kept copy.
  const [shown, setShown] = useState<string | undefined>(thumbs && url ? undefined : url);
  /** Whether what is drawn is the phone's kept copy. */
  const isKept = useRef(false);
  // Each reload signs the link anew: only another picture starts over, or every reload would blank it for a moment.
  const picture = pictureOf(url);
  const link = useRef(url);
  link.current = url;
  useEffect(() => {
    const url = link.current;
    if (!url || !thumbs) {
      setShown(url);
      return;
    }
    let live = true;
    isKept.current = false;
    setShown(undefined);
    const fromSource = async () => {
      const at = await thumbs.loads(url).catch(() => undefined);
      if (!live) return;
      if (!at) return setFailed(url);
      setShown(at);
    };
    thumbs.get(url).then((kept) => {
      if (!kept || !live) return fromSource();
      isKept.current = true;
      setShown(kept);
    }, fromSource);
    return () => {
      live = false;
    };
  }, [picture, thumbs]);
  const label = t.kind === "ext" ? t.label : "";
  const canvas = t.kind === "canvas";
  return (
    <View
      style={[styles.thumb, { backgroundColor: colors.sheet2, borderColor: colors.line }]}
      accessibilityElementsHidden
      importantForAccessibility="no-hide-descendants"
    >
      {t.kind === "image" ? (
        shown ? (
          <Image
            testID="row-thumb-image"
            source={{ uri: shown }}
            // A kept copy that can't be drawn gives way to the source's.
            onError={() => {
              const none = () => {
                failedPictures.add(picture);
                setFailed(url);
              };
              if (!thumbs || !isKept.current) return none();
              isKept.current = false;
              // The same bytes again fail the same way: the image says nothing twice of one picture.
              void thumbs.loads(url).then((at) => (at === shown ? none() : setShown(at)), none);
            }}
            onLoad={() => failedPictures.delete(picture)}
            style={props.item.kind === "drawing" ? styles.drawing : StyleSheet.absoluteFill}
            resizeMethod="resize"
            resizeMode={props.item.kind === "drawing" ? "contain" : "cover"}
          />
        ) : null
      ) : t.kind === "bars" ? (
        <View style={styles.bars}>
          {[0.45, 0.8, 0.6, 1, 0.7].map((h, i) => (
            <View key={i} style={[styles.bar, { height: `${h * 100}%`, backgroundColor: i === 3 ? colors.accent : colors.lineStrong }]} />
          ))}
        </View>
      ) : label ? (
        <Text maxFontSizeMultiplier={1} style={[styles.ext, { color: colors.text2 }]} numberOfLines={1}>
          {label}
        </Text>
      ) : (
        <View style={styles.lines}>
          <View style={[styles.line, styles.dark, { width: "62%", backgroundColor: colors.text2 }]} />
          <View style={[styles.line, { backgroundColor: colors.lineStrong }]} />
          <View style={[styles.line, { width: "84%", backgroundColor: colors.lineStrong }]} />
          {canvas ? (
            <View style={[styles.block, { backgroundColor: colors.lineStrong }]} />
          ) : (
            <View style={[styles.line, { width: "70%", backgroundColor: colors.lineStrong }]} />
          )}
          <View style={[styles.line, styles.dark, { width: "40%", marginTop: 3, backgroundColor: colors.text2 }]} />
        </View>
      )}
    </View>
  );
}

const styles = StyleSheet.create({
  thumb: { width: 56, height: 44, borderRadius: 6, borderWidth: 1, overflow: "hidden", alignItems: "center", justifyContent: "center" },
  drawing: { width: 48, height: 36, backgroundColor: "white" },
  bars: { position: "absolute", left: 9, right: 9, top: 9, bottom: 8, flexDirection: "row", alignItems: "flex-end", gap: 4 },
  bar: { flex: 1, borderRadius: 1.5 },
  ext: { fontFamily: MONO, fontSize: 12, fontWeight: "700" },
  lines: { position: "absolute", top: 7, left: 7, right: 7, gap: 4 },
  line: { height: 3, borderRadius: 2 },
  dark: { height: 4 },
  block: { height: 8, borderRadius: 2, width: "70%" },
});
