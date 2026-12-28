import { useEffect, useState } from "react";
import { Image, Linking, StyleSheet, View, type ImageLoadEvent } from "react-native";
import { markdownBlocks, webAddress, type DraftText, type MdBlock, type Span } from "@cadenza/app-state";
import { useApp } from "../../context";
import { MONO, SANS, useTheme } from "../../theme";
import { LinkButton } from "../../ui/LinkButton";
import { Text } from "../../ui/Text";

/** The canvas as it will read once published. */
export function CanvasPreview({ content }: { content: DraftText }) {
  const { colors } = useTheme();
  return (
    <View testID="canvas-preview" style={[styles.preview, { backgroundColor: colors.sheet, borderColor: colors.line }]}>
      {content.body.trim() ? (
        markdownBlocks(content.body, content.files).map((b, i) => <Block key={i} b={b} />)
      ) : (
        <Text style={[styles.para, { color: colors.muted }]}>Nothing to preview yet.</Text>
      )}
    </View>
  );
}

function PreviewFile({ block: { file, alt } }: { block: Extract<MdBlock, { kind: "file" }> }) {
  const { files } = useApp();
  const { colors } = useTheme();
  const [uri, setUri] = useState("");
  const [height, setHeight] = useState(file.height);
  useEffect(() => {
    let active = true;
    void files.get(file.sha256).then(
      (url) => {
        // The source names the address: one that isn't on the web leaves the file's name.
        if (active) setUri(webAddress(url));
      },
      () => {},
    );
    return () => {
      active = false;
    };
  }, [files, file.sha256]);
  // Its place is kept while it loads, and a small picture isn't drawn larger than it is. Once it is there, its own
  // height counts, not the one its entry says.
  const box = { width: "100%", height: Math.min(200, height || 200) } as const;
  const picture = file.type.startsWith("image/");
  if (!uri)
    return (
      <View style={picture && box}>
        <Text style={{ color: colors.muted, fontFamily: MONO }}>{file.name}</Text>
      </View>
    );
  if (picture) {
    const came = (e: ImageLoadEvent) => height && setHeight(e.nativeEvent.source.height);
    return <Image accessibilityLabel={alt} source={{ uri }} resizeMode="contain" style={box} onLoad={came} />;
  }
  return <LinkButton label={file.name} onPress={() => void Linking.openURL(uri)} />;
}

function Spans(props: { spans: Span[] }) {
  return (
    <>
      {props.spans.map((s, i) => (
        <Text
          key={i}
          style={[s.bold && { fontWeight: "700" }, s.italic && { fontStyle: "italic" }, s.code && { fontFamily: MONO, fontSize: 14 }]}
        >
          {s.text}
        </Text>
      ))}
    </>
  );
}

/** One block of the Preview, from @cadenza/app-state's small Markdown reader. */
function Block(props: { b: MdBlock }) {
  const { colors } = useTheme();
  const b = props.b;
  const c = { color: colors.text };
  switch (b.kind) {
    case "file":
      return <PreviewFile key={b.file.sha256} block={b} />;
    case "heading":
      return (
        <Text accessibilityRole="header" style={[styles.h, c, { fontSize: b.level === 1 ? 24 : b.level === 2 ? 20 : 17 }]}>
          <Spans spans={b.spans} />
        </Text>
      );
    case "list":
      return (
        <View style={styles.list}>
          {b.items.map((it, i) => (
            <Text key={i} style={[styles.para, c]}>
              {b.done?.[i] !== undefined ? (b.done[i] ? "☑ " : "☐ ") : b.ordered ? `${i + 1}. ` : "• "}
              <Spans spans={it} />
            </Text>
          ))}
        </View>
      );
    case "table":
      return (
        <View style={[styles.table, { borderColor: colors.lineStrong }]}>
          {[b.head, ...b.rows].map((row, r) => (
            <View key={r} style={[styles.tableRow, r === 0 && { backgroundColor: colors.sheet2 }]}>
              {row.map((cell, k) => (
                <Text key={k} style={[styles.tableCell, c, { borderColor: colors.lineStrong }, r === 0 && styles.tableHead]}>
                  <Spans spans={cell} />
                </Text>
              ))}
            </View>
          ))}
        </View>
      );
    case "quote":
      return (
        <Text style={[styles.para, styles.quote, { color: colors.text2, borderLeftColor: colors.lineStrong }]}>
          <Spans spans={b.spans} />
        </Text>
      );
    case "code":
      return <Text style={[styles.code, c, { backgroundColor: colors.sheet2 }]}>{b.text}</Text>;
    case "paragraph":
      return (
        <Text style={[styles.para, c]}>
          <Spans spans={b.spans} />
        </Text>
      );
  }
}

const styles = StyleSheet.create({
  preview: { minHeight: 240, borderRadius: 14, borderWidth: 1, paddingVertical: 14, paddingHorizontal: 16, gap: 10 },
  h: { fontFamily: SANS, fontWeight: "700" },
  para: { fontFamily: SANS, fontSize: 16, lineHeight: 26 },
  list: { gap: 4 },
  quote: { borderLeftWidth: 2, paddingLeft: 10 },
  table: { borderTopWidth: 1, borderLeftWidth: 1 },
  tableRow: { flexDirection: "row" },
  tableCell: { flex: 1, fontFamily: SANS, fontSize: 15, lineHeight: 22, padding: 6, borderRightWidth: 1, borderBottomWidth: 1 },
  tableHead: { fontWeight: "600" },
  code: { fontFamily: MONO, fontSize: 14, lineHeight: 20, padding: 10, borderRadius: 8 },
});
