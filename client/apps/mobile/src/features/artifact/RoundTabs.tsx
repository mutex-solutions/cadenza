import { useEffect, useRef, useState } from "react";
import { ScrollView, StyleSheet, type ScrollViewInstance } from "react-native";
import { SidewaysArea } from "../../../modules/cadenza-sideways";
import { Segmented } from "../../ui/Segmented";
import { tabScrollX } from "./artifactView";

/** The track's own inset (Segmented's round padding) plus the scroll view's side padding. */
const INSET = 16 + 3;

/** The reading view's round tabs: one row that scrolls, kept on the chosen round. */
export function RoundTabs(props: { tabs: { value: string; label: string }[]; value: string; onChange: (id: string) => void }) {
  const scroll = useRef<ScrollViewInstance>(null);
  const items = useRef(new Map<string, { x: number; width: number }>());
  const [size, setSize] = useState({ viewport: 0, content: 0, laid: 0 });

  useEffect(() => {
    const item = items.current.get(props.value);
    if (!item || !size.viewport) return;
    scroll.current?.scrollTo({ x: tabScrollX({ x: item.x + INSET, width: item.width }, size.viewport, size.content), animated: false });
  }, [props.value, size]);

  return (
    <SidewaysArea style={styles.tabs}>
      <ScrollView
        ref={scroll}
        testID="round-tabs-scroll"
        horizontal
        showsHorizontalScrollIndicator={false}
        contentContainerStyle={styles.tabsIn}
        onLayout={(e) => {
          const viewport = e.nativeEvent.layout.width;
          setSize((s) => ({ ...s, viewport }));
        }}
        onContentSizeChange={(content) => setSize((s) => ({ ...s, content }))}
      >
        <Segmented
          testID="round-tabs"
          label="Versions"
          size="round"
          options={props.tabs}
          value={props.value}
          onChange={props.onChange}
          onItemLayout={(value, x, width) => {
            items.current.set(value, { x, width });
            if (value === props.value) setSize((s) => ({ ...s, laid: s.laid + 1 }));
          }}
        />
      </ScrollView>
    </SidewaysArea>
  );
}

const styles = StyleSheet.create({
  tabs: { marginTop: 16, marginHorizontal: -16 },
  tabsIn: { paddingHorizontal: 16 },
});
