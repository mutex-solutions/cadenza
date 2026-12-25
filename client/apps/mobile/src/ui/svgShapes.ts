// The shapes of react-native-svg the icons use, each from its own file: the library's index would bring every shape
// and its SVG text parser into the app's code. The types are the library's own.
import type { Circle as CircleType, Path as PathType, Rect as RectType, Svg as SvgType } from "react-native-svg";

declare const require: (file: string) => { default: unknown };

export const Svg = require("react-native-svg/src/elements/Svg").default as typeof SvgType;
export const Path = require("react-native-svg/src/elements/Path").default as typeof PathType;
export const Circle = require("react-native-svg/src/elements/Circle").default as typeof CircleType;
export const Rect = require("react-native-svg/src/elements/Rect").default as typeof RectType;
