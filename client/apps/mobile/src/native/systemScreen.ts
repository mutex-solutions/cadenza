import { Platform } from "react-native";
import { modalTurns } from "../lib/modalTurns";

/** Opens a screen of the system. iOS drops one that comes while a sheet moves, and its promise then never settles. */
export const systemScreen = <T>(open: () => Promise<T>): Promise<T> => (Platform.OS === "ios" ? modalTurns.system(open) : open());
