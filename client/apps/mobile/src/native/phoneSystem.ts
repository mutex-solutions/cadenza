import { Platform } from "react-native";

/** The phone's system by its name, for sentences. */
export const PHONE_SYSTEM = Platform.OS === "ios" ? "iOS" : "Android";
