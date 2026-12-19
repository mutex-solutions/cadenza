/**
 * The styles' shapes on the phone (the mock's [data-skin] rules, ported on
 * the web in theme/shapes.css): group corners, Red Pencil's rules, Studio's
 * and Soft's shadows, chip and search corners, and the Terminal "## ".
 */
import { useContext } from "react";
import { styleById, type StyleId } from "@cadenza/tokens";
import { LookContext } from "../theme";

export interface Shape {
  style: StyleId;
  /** Library groups' corner radius in pt. */
  groupRadius: number;
  /** Red Pencil: no fill or box, an ink rule on top and a line below. */
  ruled: boolean;
  /** Studio and Soft: soft shadows on groups. */
  shadow: boolean;
  chipRadius: number;
  searchRadius: number;
  /** Terminal writes headings as Markdown, "## Yours". */
  hashes: boolean;
  /** Studio: a 3pt accent bar on rows that need you. */
  needBar: boolean;
  /** Title weights: the library title and the row titles. */
  titleWeight: "600" | "700" | "800";
  rowWeight: "500" | "600" | "700";
}

const REM = 16;

/**
 * The shape of one style.
 * @internal Exported for its tests.
 */
export function shapeOf(id: StyleId): Shape {
  const terminal = id === "terminal";
  const base: Shape = {
    style: id,
    groupRadius: styleById(id).groupRadius * REM,
    ruled: false,
    shadow: false,
    chipRadius: terminal ? 4 : 10,
    searchRadius: terminal ? 4 : 12,
    hashes: terminal,
    needBar: false,
    titleWeight: "700",
    rowWeight: "600",
  };
  switch (id) {
    case "redpencil":
      return { ...base, groupRadius: 0, ruled: true, chipRadius: 999, searchRadius: 0 };
    case "slate":
      return { ...base, chipRadius: 8, searchRadius: 10, titleWeight: "600", rowWeight: "500" };
    case "studio":
      return { ...base, shadow: true, needBar: true, chipRadius: 12, titleWeight: "800", rowWeight: "700" };
    case "soft":
      return { ...base, shadow: true, chipRadius: 999, searchRadius: 999 };
    default:
      return base;
  }
}

/** The current style's shape. */
export function useShape(): Shape {
  return shapeOf(useContext(LookContext).style);
}
