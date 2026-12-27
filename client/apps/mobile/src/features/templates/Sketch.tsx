// A sample drawn small and still with plain views, from the same parts as the web app's cards: no web view, no file.
// Its words keep their size when the reader's text is large: it is a picture, and the card beside it says it in words.
import { Children, useContext, type ReactNode } from "react";
import { StyleSheet, Text as RNText, View, type StyleProp, type TextStyle } from "react-native";
import {
  blockOf,
  cardsOf,
  changeOf,
  chartShape,
  diffLines,
  fileName,
  inline,
  isRow,
  linesOf,
  nodesOf,
  ownValues,
  rowsOf,
  said,
  textLines,
  type Part,
  type Row,
} from "@cadenza/app-state";
import { useTheme } from "../../theme";
import { Icon } from "../../ui/Icon";
import type { IconName } from "../../ui/icons";
import { Path, Svg } from "../../ui/svgShapes";
import { TypeContext } from "../../ui/Text";

/** More parts and rows than these lie under the edge of the picture. */
const PARTS = 3;
const ROWS = 4;

function Line(props: { children: ReactNode; style?: StyleProp<TextStyle>; mono?: boolean; lines?: number }) {
  const { colors } = useTheme();
  const { sans, mono } = useContext(TypeContext);
  const family = { color: colors.text, fontFamily: props.mono ? mono : sans };
  return (
    <RNText allowFontScaling={false} numberOfLines={props.lines ?? 1} style={[styles.text, family, props.style]}>
      {props.children}
    </RNText>
  );
}

/** Words with their bold and code, never the signs for them. */
function Words({ text }: { text: string }) {
  const { mono } = useContext(TypeContext);
  return inline(text).map((r, i) =>
    r.kind ? (
      <RNText key={i} style={r.kind === "b" ? styles.bold : { fontFamily: mono }}>
        {r.text}
      </RNText>
    ) : (
      r.text
    ),
  );
}

function Lines({ text }: { text: string }) {
  return textLines(text)
    .slice(0, ROWS)
    .map(({ kind, text }, i) =>
      kind === "li" ? (
        <Point key={i} text={text} />
      ) : (
        <Line key={i} lines={kind ? 1 : 3} style={kind && styles.bold}>
          <Words text={text} />
        </Line>
      ),
    );
}

function Point({ text, sign = "•", color }: { text: string; sign?: string; color?: string }) {
  const { colors } = useTheme();
  return (
    <View style={styles.point}>
      <Line style={{ color: color ?? colors.muted }}>{sign}</Line>
      <Line style={styles.fill}>
        <Words text={text} />
      </Line>
    </View>
  );
}

function Task({ text, done }: { text: string; done: boolean }) {
  const { colors } = useTheme();
  const box = done ? { borderColor: colors.good, backgroundColor: colors.good } : { borderColor: colors.muted };
  return (
    <View style={styles.point}>
      <View style={[styles.tick, box]} />
      <Line style={styles.fill}>
        <Words text={text} />
      </Line>
    </View>
  );
}

function Box({ children }: { children: ReactNode }) {
  const { colors } = useTheme();
  return <View style={[styles.box, { borderColor: colors.line, backgroundColor: colors.sheet }]}>{children}</View>;
}

function Photo({ icon = "image", caption }: { icon?: IconName; caption?: string }) {
  const { colors } = useTheme();
  return (
    <View>
      <View style={[styles.photo, { backgroundColor: colors.surface }]}>
        <Icon name={icon} size={20} color={colors.muted} />
      </View>
      {caption ? <Line style={[styles.small, { color: colors.muted }]}>{caption}</Line> : null}
    </View>
  );
}

/** A number with its name over it and how far it moved under it. */
function Figure(props: { name: string; value: string; unit?: string; change: string; tone?: "" | "good" | "bad" }) {
  const { colors } = useTheme();
  const color = props.tone === "good" ? colors.good : props.tone === "bad" ? colors.danger : colors.muted;
  return (
    <Box>
      <Line style={[styles.small, { color: colors.muted }]}>{props.name}</Line>
      <Line style={styles.number}>
        {props.value}
        {props.unit ? <RNText style={styles.small}> {props.unit}</RNText> : null}
      </Line>
      {props.change ? <Line style={[styles.small, { color }]}>{props.change}</Line> : null}
    </Box>
  );
}

function Chart({ spec }: { spec: Row }) {
  const { colors } = useTheme();
  const { line, points } = chartShape(spec);
  const step = 200 / points.length;
  return (
    <View style={[styles.chart, { borderColor: colors.line }]}>
      {line ? (
        <Svg width="100%" height="100%" viewBox="0 0 200 72" preserveAspectRatio="none">
          <Path
            d={points.map((y, i) => `${i ? "L" : "M"}${step * (i + 0.5)} ${70 - y * 64}`).join("")}
            fill="none"
            stroke={colors.accent}
            strokeWidth={2.5}
          />
        </Svg>
      ) : (
        points.map((y, i) => <View key={i} style={[styles.bar, { height: `${y * 100}%`, backgroundColor: colors.accent }]} />)
      )}
    </View>
  );
}

function Table({ columns, rows }: { columns?: unknown[]; rows: unknown[][] }) {
  const { colors } = useTheme();
  const all = columns ? [columns, ...rows] : rows;
  return all.map((row, i) => (
    <View key={i} style={[styles.row, { borderColor: colors.line }]}>
      {row.slice(0, 4).map((cell, j) => (
        <Line key={j} style={[styles.fill, columns && !i ? [styles.bold, { color: colors.muted }] : null]}>
          <Words text={said(cell)} />
        </Line>
      ))}
    </View>
  ));
}

function Code({ lines, diff }: { lines: string[]; diff?: boolean }) {
  const { colors } = useTheme();
  const tone = (l: string) => (diff && l.startsWith("+") ? colors.good : diff && l.startsWith("-") ? colors.danger : colors.text);
  return (
    <View style={[styles.tinted, { backgroundColor: colors.surface }]}>
      {lines.slice(0, ROWS * 2).map((l, i) => (
        <Line key={i} mono style={[styles.code, { color: tone(l) }]}>
          {l || " "}
        </Line>
      ))}
    </View>
  );
}

function Page() {
  const { colors } = useTheme();
  return (
    <Box>
      <View style={[styles.stroke, styles.first, { backgroundColor: colors.lineStrong }]} />
      <View style={[styles.stroke, { backgroundColor: colors.surface }]} />
      <View style={[styles.stroke, { backgroundColor: colors.surface }]} />
    </Box>
  );
}

function Flow({ names }: { names: string[] }) {
  const { colors } = useTheme();
  return (
    <View style={styles.flow}>
      {names.map((name, i) => (
        <View key={name} style={styles.point}>
          {i ? <Line style={{ color: colors.muted }}>→</Line> : null}
          <View style={[styles.node, { borderColor: colors.line, backgroundColor: colors.sheet }]}>
            <Line>{name}</Line>
          </View>
        </View>
      ))}
    </View>
  );
}

const Side = ({ children }: { children: ReactNode }) => (
  <View style={styles.side}>
    {Children.map(children, (child) => (
      <View style={styles.fill}>{child}</View>
    ))}
  </View>
);

function Draw({ part }: { part: Part }): ReactNode {
  const { colors } = useTheme();
  const { value } = part;
  const row = isRow(value) ? value : {};
  const rows = rowsOf(value).slice(0, ROWS);
  switch (blockOf(part)) {
    case "text":
      return <Lines text={said(value)} />;
    case "callout": {
      const soft = { success: colors.goodSoft, warning: colors.warnSoft, danger: colors.dangerSoft }[said(row.tone)];
      return (
        <View style={[styles.tinted, { backgroundColor: soft ?? colors.accentSoft }]}>
          <Lines text={said(row.text)} />
        </View>
      );
    }
    case "list":
      return linesOf(value)
        .slice(0, ROWS)
        .map((text, i) => <Point key={i} text={text} />);
    case "checklist":
      return rows.map((r, i) => <Task key={i} text={said(r.text)} done={!!r.done} />);
    case "image":
      return <Photo caption={said(row.alt)} />;
    case "video":
      return <Photo icon="play" />;
    case "webpage":
      return <Page />;
    case "file":
      return (
        <Box>
          <Line>{fileName(value) || "File"}</Line>
        </Box>
      );
    case "gallery":
      return (
        <Side>
          {rows.slice(0, 3).map((r, i) => (
            <Photo key={i} caption={said(r.caption)} />
          ))}
        </Side>
      );
    case "compare":
      return (
        <Side>
          <Photo caption="Before" />
          <Photo caption="After" />
        </Side>
      );
    case "chart":
      return <Chart spec={row} />;
    case "table":
      return (
        <Table
          columns={Array.isArray(row.columns) ? row.columns : []}
          rows={Array.isArray(row.rows) ? row.rows.filter(Array.isArray).slice(0, ROWS) : []}
        />
      );
    case "metrics":
      return (
        <Side>
          {rows.slice(0, 2).map((r, i) => (
            <Figure key={i} name={said(r.label)} value={said(r.value)} unit={said(r.unit)} {...changeOf(r)} />
          ))}
        </Side>
      );
    case "code":
      return <Code lines={said(row.code).split("\n")} />;
    case "diff":
      return <Code lines={diffLines(said(row.diff))} diff />;
    case "diagram":
      return <Flow names={nodesOf(said(row.mermaid))} />;
    case "links":
      return rows.map((r, i) => (
        <Line key={i} style={{ color: colors.accentInk }}>
          {said(r.title) || said(r.url)}
        </Line>
      ));
    case "choices":
      return (
        <Side>
          {rows.slice(0, 2).map((r, i) => (
            <Box key={i}>
              <Line style={styles.bold}>{said(r.title)}</Line>
              <Line lines={2}>
                <Words text={said(r.text)} />
              </Line>
              {linesOf(r.pros).map((t) => (
                <Point key={t} text={t} sign="+" color={colors.good} />
              ))}
              {linesOf(r.cons).map((t) => (
                <Point key={t} text={t} sign="−" color={colors.danger} />
              ))}
            </Box>
          ))}
        </Side>
      );
    case "rows": {
      const { cards, cells } = cardsOf(rows);
      return cards ? (
        <Side>
          {cards.slice(0, 2).map((c, i) => (
            <Figure key={i} {...c} />
          ))}
        </Side>
      ) : (
        <Table rows={cells} />
      );
    }
    default:
      return ownValues(row)
        .slice(0, ROWS)
        .map(({ value, title }, i) =>
          isRow(value) || Array.isArray(value) ? (
            <Draw key={i} part={{ value }} />
          ) : (
            <Line key={i} style={title && styles.bold}>
              <Words text={said(value)} />
            </Line>
          ),
        );
  }
}

/** Without parts, as a block of somebody's own or on an older source, it is a page of lines. */
export function Sketch({ parts }: { parts: Part[] }) {
  const { colors } = useTheme();
  if (!parts.length)
    return (
      <View>
        <Page />
      </View>
    );
  return parts.slice(0, PARTS).map((part, i) => (
    <View key={i} style={styles.part}>
      {part.label ? <Line style={[styles.label, { color: colors.muted }]}>{part.label}</Line> : null}
      <Draw part={part} />
    </View>
  ));
}

const styles = StyleSheet.create({
  text: { fontSize: 10, lineHeight: 14 },
  small: { fontSize: 8, lineHeight: 11 },
  number: { fontSize: 13, lineHeight: 17, fontWeight: "700" },
  bold: { fontWeight: "700" },
  label: { fontSize: 8.5, lineHeight: 12, fontWeight: "600" },
  code: { fontSize: 8, lineHeight: 11.5 },
  part: { marginBottom: 7, gap: 2 },
  fill: { flex: 1 },
  point: { flexDirection: "row", alignItems: "center", gap: 5 },
  tick: { width: 8, height: 8, borderWidth: 1, borderRadius: 2 },
  side: { flexDirection: "row", gap: 5 },
  box: { flexGrow: 1, borderWidth: 1, borderRadius: 5, paddingHorizontal: 6, paddingVertical: 5 },
  tinted: { borderRadius: 5, paddingHorizontal: 7, paddingVertical: 5 },
  photo: { height: 46, borderRadius: 5, alignItems: "center", justifyContent: "center" },
  chart: { height: 66, flexDirection: "row", alignItems: "flex-end", gap: 5, borderBottomWidth: 1 },
  bar: { flex: 1 },
  row: { flexDirection: "row", gap: 6, paddingVertical: 2, borderBottomWidth: 1 },
  stroke: { height: 5, width: "90%", marginTop: 6, borderRadius: 3 },
  first: { height: 8, width: "45%", marginTop: 0 },
  flow: { flexDirection: "row", flexWrap: "wrap", gap: 5 },
  node: { borderWidth: 1, borderRadius: 5, paddingHorizontal: 6, paddingVertical: 4 },
});
