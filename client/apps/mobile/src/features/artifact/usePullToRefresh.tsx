import { useState } from "react";
import { RefreshControl } from "react-native";
import { useTheme } from "../../theme";

/** The control of a scroll view that reads its content again when pulled down. */
export function usePullToRefresh(enabled: boolean, refresh: () => Promise<unknown>) {
  const { colors } = useTheme();
  const [refreshing, setRefreshing] = useState(false);
  const pulled = () => {
    setRefreshing(true);
    void refresh().finally(() => setRefreshing(false));
  };
  return <RefreshControl enabled={enabled} refreshing={refreshing} tintColor={colors.muted} onRefresh={pulled} />;
}
