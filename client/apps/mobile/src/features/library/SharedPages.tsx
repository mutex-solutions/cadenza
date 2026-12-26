import { Pressable, StyleSheet, View } from "react-native";
import { givenLine, heardHas, receivedLine, receivedTitle, shortAgo } from "@cadenza/app-state";
import { S } from "@cadenza/strings";
import { useShell } from "../../app/shell";
import { MONO, useTheme } from "../../theme";
import { CellGroup } from "../../ui/CellGroup";
import { Icon } from "../../ui/Icon";
import { IconButton } from "../../ui/IconButton";
import { Sheet } from "../../ui/Sheet";
import { SheetItem } from "../../ui/SheetItem";
import { Text } from "../../ui/Text";
import { ReportSheet } from "../shared/ReportSheet";
import { useRemoveReceived } from "../shared/useRemoveReceived";
import { useOpenOn } from "./useOpenOn";
import type { ReceivedShare } from "./useShareRequests";

/**
 * The public pages people told you about, above the copies in Shared with you: the library's own list holds copies
 * only. A page opens at its address; its menu reports it or takes it out of the library.
 */
export function SharedPages(props: {
  pages: ReceivedShare[];
  /** Whether rows say their source: more than one is listed. */
  sources: boolean;
  onOpenLink: (link: string) => void;
  /** Reads a source's shares again, after a page went or came back. */
  onChange: (sourceId: string) => void;
}) {
  const { colors } = useTheme();
  const { conns } = useShell().sources;
  const [menu, setMenu] = useOpenOn<ReceivedShare>((r) => r.sourceId);
  const [report, setReport] = useOpenOn<ReceivedShare>((r) => r.sourceId);
  const client = menu ? conns[menu.sourceId]?.client : undefined;
  const remove = useRemoveReceived(client, menu?.sourceId ?? "", props.onChange);
  if (!props.pages.length && !report) return null;
  return (
    <View testID="shared-pages" style={styles.list}>
      {props.pages.map((p) => {
        const { item } = p;
        const its = conns[p.sourceId]?.client;
        const what = its && heardHas(its, "share") ? givenLine(item) : receivedLine(item.from, item.version, item.what);
        const line = [what, props.sources ? p.sourceName : ""].filter(Boolean).join(" · ");
        return (
          <View key={`${p.sourceId}/${item.id}`} style={[styles.row, { borderBottomColor: colors.line }]}>
            <Pressable
              testID={`shared-page-${item.id}`}
              accessibilityRole="button"
              accessibilityLabel={`${receivedTitle(item)}, ${line}`}
              onPress={() => item.link && props.onOpenLink(item.link)}
              style={({ pressed }) => [styles.open, { backgroundColor: pressed ? colors.surface : "transparent" }]}
            >
              <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
                {receivedTitle(item)}
              </Text>
              <View style={styles.meta}>
                <Icon name="globe" size={15} color={colors.muted} />
                <Text style={[styles.line, { color: colors.muted }]}>
                  {line.replace("version ", "version\u00a0")} · {shortAgo(item.updated_at)}
                </Text>
              </View>
            </Pressable>
            <IconButton
              icon="dots"
              label={`More for ${receivedTitle(item)}`}
              testID={`shared-page-menu-${item.id}`}
              onPress={() => setMenu(p)}
            />
          </View>
        );
      })}
      <Sheet visible={menu !== null} title={menu ? receivedTitle(menu.item) : ""} onClose={() => setMenu(null)} testID="shared-page-sheet">
        {menu ? (
          <CellGroup>
            <SheetItem
              icon="x"
              danger
              testID="shared-page-report"
              label={S.sharing.report}
              hint={S.sharing.reportHint}
              onPress={() => {
                setMenu(null);
                setReport(menu);
              }}
            />
            {remove ? (
              <SheetItem
                icon="x"
                danger
                testID="shared-page-remove"
                label={S.sharing.remove}
                hint={S.sharing.removeHint}
                onPress={() => {
                  setMenu(null);
                  void remove(menu.item.id, receivedTitle(menu.item));
                }}
              />
            ) : null}
          </CellGroup>
        ) : null}
      </Sheet>
      <ReportSheet
        client={report ? conns[report.sourceId]?.client : undefined}
        copy={report ? { id: report.item.id, title: receivedTitle(report.item), version: report.item.version } : null}
        onClose={() => setReport(null)}
      />
    </View>
  );
}

const styles = StyleSheet.create({
  list: { paddingTop: 12 },
  row: { flexDirection: "row", alignItems: "center", borderBottomWidth: 1, paddingRight: 6 },
  open: { flex: 1, paddingVertical: 12, paddingLeft: 16, paddingRight: 8 },
  title: { fontFamily: MONO, fontSize: 14.5, lineHeight: 21, fontWeight: "600" },
  meta: { flexDirection: "row", alignItems: "center", gap: 6, marginTop: 3 },
  line: { flexShrink: 1, fontFamily: MONO, fontSize: 13, lineHeight: 19 },
});
