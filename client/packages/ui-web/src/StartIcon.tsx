/** The icons of the web app's first screen: they load with it, the others with what shows them (Icon.tsx). */
export const START_PATHS = {
  pencil: "M4 20l4-1L19 8l-3-3L5 16zM14 7l3 3",
  check: "M5 12.5l4.5 4.5L19 7.5",
  send: "M4 12l16-8-6 16-2.5-6.5z",
  more: "M5 12h.01M12 12h.01M19 12h.01",
  panel: "M4 5h16v14H4zM9 5v14",
  search: "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4",
  star: "M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8L3.5 9.7l5.9-.9z",
  funnel: "M4 5h16l-6 7v6l-4 2v-8z",
  down: "M6 9l6 6 6-6",
  lines: "M4 6h16M4 12h10M4 18h6",
  close: "M6 6l12 12M18 6L6 18",
  grid: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z",
  needs: "M3 15a9 9 0 0 1 18 0M12 14.5h.01",
  chev: "M9 6l6 6-6 6",
  globe: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18",
  people: "M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21a7 7 0 0 1 14 0M16 3.5a4 4 0 0 1 0 7.5M22 21a7 7 0 0 0-4-6.3",
  me: "M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21a8 8 0 0 1 16 0",
  agents:
    "M6 9.5a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM1.25 20.25v-1.5A5 5 0 0 1 7.75 14M11.25 9.75h10.5v10.5h-10.5zM16.5 9.75V6M14.25 13.75v2.5M18.75 13.75v2.5",
  key: "M14 10a4 4 0 1 0-4 4l-6 6v2h3v-2h2v-2l2-2a4 4 0 0 0 3-6z",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
} as const;

export interface IconLook {
  size?: number;
  /** Fills the shape (a set star). */
  filled?: boolean;
}

/** px at the normal text size, as rem: an icon grows with the words beside it. */
export const rem = (px: number) => `${px / 16}rem`;

/** One line icon from its path. */
export function IconPath({ d, bold, size = 16, filled = false }: IconLook & { d: string; bold: boolean }) {
  return (
    <svg
      className="icon"
      width={rem(size)}
      height={rem(size)}
      viewBox="0 0 24 24"
      fill={filled ? "currentColor" : "none"}
      stroke="currentColor"
      strokeWidth={bold ? 2.6 : 2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d={d} />
    </svg>
  );
}

/** An icon for what is in the first load. */
export function StartIcon({ name, ...look }: IconLook & { name: keyof typeof START_PATHS }) {
  return <IconPath d={START_PATHS[name]} bold={name === "more" || name === "needs"} {...look} />;
}
