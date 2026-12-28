import { Linking } from "react-native";

/** Passkeys and recovery codes are made in a source's web app. */
export const openAccountPage = (serverUrl: string) => void Linking.openURL(`${new URL(serverUrl).origin}/settings/account`);

/** Everything a source keeps, as one file: its web app makes it. */
export const openExport = (serverUrl: string) => void Linking.openURL(`${new URL(serverUrl).origin}/settings/data`);
