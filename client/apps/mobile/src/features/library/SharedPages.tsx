import { useState } from "react";
import { Pressable, StyleSheet, View } from "react-native";
import { personLabel, shortAgo } from "@cadenza/app-state";
import type { SharedItem } from "@cadenza/app-transport/api";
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
import type { ReceivedShare } from "./useShareRequests";

const nameOf = (item: SharedItem) => item.title || "Untitled";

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
  const [menu, setMenu] = useState<ReceivedShare | null>(null);
  const [report, setReport] = useState<ReceivedShare | null>(null);
  const client = menu ? conns[menu.sourceId]?.client : undefined;
  const remove = useRemoveReceived(client, menu?.sourceId ?? "", props.onChange);
  if (!props.pages.length && !report) return null;
  return (
    <View testID="shared-pages" style={styles.list}>
      {props.pages.map((p) => {
        const { item } = p;
        const line = [`From ${personLabel(item.from)}`, `Public page · v${item.version ?? 1}`, props.sources ? p.sourceName : ""]
          .filter(Boolean)
          .join(" · ");
        return (
          <View key={`${p.sourceId}/${item.id}`} style={[styles.row, { borderBottomColor: colors.line }]}>
            <Pressable
              testID={`shared-page-${item.id}`}
              accessibilityRole="button"
              accessibilityLabel={`${nameOf(item)}, ${line}`}
              onPress={() => item.link && props.onOpenLink(item.link)}
              style={({ pressed }) => [styles.open, { backgroundColor: pressed ? colors.surface : "transparent" }]}
            >
              <Text numberOfLines={2} style={[styles.title, { color: colors.text }]}>
                {nameOf(item)}
              </Text>
              <View style={styles.meta}>
                <Icon name="globe" size={15} color={colors.muted} />
                <Text style={[styles.line, { color: colors.muted }]}>
                  {line} · {shortAgo(item.updated_at)}
                </Text>
              </View>
            </Pressable>
            <IconButton icon="dots" label={`More for ${nameOf(item)}`} testID={`shared-page-menu-${item.id}`} onPress={() => setMenu(p)} />
          </View>
        );
      })}
      <Sheet visible={menu !== null} title={menu ? nameOf(menu.item) : ""} onClose={() => setMenu(null)} testID="shared-page-sheet">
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
                  void remove(menu.item.id, nameOf(menu.item));
                }}
              />
            ) : null}
          </CellGroup>
        ) : null}
      </Sheet>
      <ReportSheet
        client={report ? conns[report.sourceId]?.client : undefined}
        copy={report ? { id: report.item.id, title: nameOf(report.item), version: report.item.version } : null}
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
