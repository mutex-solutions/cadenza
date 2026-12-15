import * as Device from "expo-device";
import { Platform } from "react-native";

/** The name the owner sees when this phone asks to connect, e.g. "Pixel 9 (Cadenza app)". */
export function deviceName(): string {
  const model = Device.modelName ?? (Platform.OS === "ios" ? "iPhone" : "Android phone");
  return `${model} (Cadenza app)`;
}
