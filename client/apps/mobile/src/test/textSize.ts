// The phone's text size. React Native's own test setup draws at 200 %; each test file starts there again.
import { Dimensions } from "react-native";

export const textAt = (fontScale: number) => Dimensions.set({ window: { ...Dimensions.get("window"), fontScale } });
