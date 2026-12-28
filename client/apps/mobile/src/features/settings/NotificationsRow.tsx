import { S } from "@cadenza/strings";
import { SettingRow } from "../../ui/SettingRow";
import { notificationsWord, useNotifications } from "./notifications/useNotifications";

/** Whether notifications reach this phone, and the way to their page: on the first page and in the library's menu. */
export function NotificationsRow(props: { onPress: () => void; testID: string }) {
  const said = notificationsWord(useNotifications());
  return <SettingRow icon="bell" title={S.notifications.title} value={said?.word} bad={said?.bad} chevron {...props} />;
}
