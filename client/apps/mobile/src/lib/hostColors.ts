// The colours the viewer page draws with.

/** The app's colours the page draws with, so it matches the screen around it. */
export interface HostColors {
  bg: string;
  surface: string;
  line: string;
  text: string;
  text2: string;
  muted: string;
  /** The edge of a box to write in. */
  edge: string;
  /** Quiet text on a tinted card. */
  mutedOnFill: string;
  accent: string;
  good: string;
  bad: string;
  warn: string;
  /** Three more colours for charts and diagrams. */
  a1: string;
  a2: string;
  a3: string;
}

/** The app's own colours (lib/palette) when none are given: Terminal · Cadenza. */
export const COLORS: Record<"light" | "dark", HostColors> = {
  light: {
    bg: "#F4F4F5",
    surface: "#F8F8F9",
    line: "#DEDEE2",
    text: "#0C0C0E",
    text2: "#45454B",
    muted: "#6A6A72",
    edge: "#808087",
    mutedOnFill: "#3A3A3F",
    accent: "#5B3DF5",
    good: "#1B6E3F",
    bad: "#B3261E",
    warn: "#8A5700",
    a1: "#B4530B",
    a2: "#1B6E3F",
    a3: "#2563EB",
  },
  dark: {
    bg: "#09090B",
    surface: "#1E1E21",
    line: "#2F2F33",
    text: "#E9E9EE",
    text2: "#A6A6B0",
    muted: "#7E7E89",
    edge: "#6E6E77",
    mutedOnFill: "#B3B3BC",
    accent: "#A594FF",
    good: "#59C48B",
    bad: "#F2766E",
    warn: "#E3A84E",
    a1: "#F0A35E",
    a2: "#59C48B",
    a3: "#7DA7FF",
  },
};
