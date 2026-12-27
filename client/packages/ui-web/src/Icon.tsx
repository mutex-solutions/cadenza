/** Small line icons, drawn inline so they follow the text colour. They are decoration: the button text names the action. */
const PATHS = {
  back: "M15 18l-6-6 6-6",
  camera: "M4 8h3l2-3h6l2 3h3v11H4zM12 17a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z",
  pin: "M12 21s-6-5.6-6-11a6 6 0 0 1 12 0c0 5.4-6 11-6 11zM12 12.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z",
  pencil: "M4 20l4-1L19 8l-3-3L5 16zM14 7l3 3",
  check: "M5 12.5l4.5 4.5L19 7.5",
  undo: "M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3",
  archive: "M4 5h16v4H4zM5 9v10h14V9M10 13h4",
  bin: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  flag: "M5 21V4h13l-3 4.5 3 4.5H5",
  send: "M4 12l16-8-6 16-2.5-6.5z",
  machine: "M4 5h16v11H4zM9 20h6M12 16v4",
  more: "M5 12h.01M12 12h.01M19 12h.01",
  panel: "M4 5h16v14H4zM9 5v14",
  search: "M11 18a7 7 0 1 0 0-14 7 7 0 0 0 0 14zM20 20l-4-4",
  star: "M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8L12 16.9l-5.2 2.7 1-5.8L3.5 9.7l5.9-.9z",
  funnel: "M4 5h16l-6 7v6l-4 2v-8z",
  down: "M6 9l6 6 6-6",
  up: "M18 15l-6-6-6 6",
  lines: "M4 6h16M4 12h10M4 18h6",
  close: "M6 6l12 12M18 6L6 18",
  plus: "M12 5v14M5 12h14",
  grid: "M4 4h7v7H4zM13 4h7v7h-7zM4 13h7v7H4zM13 13h7v7h-7z",
  needs: "M3 15a9 9 0 0 1 18 0M12 14.5h.01",
  passkey: "M8 13a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21a6 6 0 0 1 10-4.5M17 11v10m0 0 2-2m-2 2-2-2m2-8a2 2 0 1 0 0-4 2 2 0 0 0 0 4",
  lock: "M4 10h16v11H4zM8 10V7a4 4 0 0 1 8 0v3",
  mail: "M3 6h18v12H3zM3 7l9 6 9-6",
  chev: "M9 6l6 6-6 6",
  globe: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM3 12h18M12 3a14 14 0 0 1 0 18M12 3a14 14 0 0 0 0 18",
  people: "M9 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21a7 7 0 0 1 14 0M16 3.5a4 4 0 0 1 0 7.5M22 21a7 7 0 0 0-4-6.3",
  me: "M12 11a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21a8 8 0 0 1 16 0",
  agents:
    "M6 9.5a3 3 0 1 0 0-6 3 3 0 0 0 0 6zM1.25 20.25v-1.5A5 5 0 0 1 7.75 14M11.25 9.75h10.5v10.5h-10.5zM16.5 9.75V6M14.25 13.75v2.5M18.75 13.75v2.5",
  key: "M14 10a4 4 0 1 0-4 4l-6 6v2h3v-2h2v-2l2-2a4 4 0 0 0 3-6z",
  link: "M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1",
  copy: "M8 8h12v12H8zM16 8V4H4v12h4",
  warn: "M12 3l10 18H2zM12 10v5M12 18h.01",
  offline:
    "M2 2l20 20M8.5 16.5a5 5 0 0 1 7 0M5 13a10 10 0 0 1 5-2.8M19 13a10 10 0 0 0-2-1.5M2 8.8a15 15 0 0 1 4.2-2.6M22 8.8A15 15 0 0 0 11 5M12 20h.01",
  clock: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 7v5l3 2",
  info: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 11v6M12 7.5h.01",
} as const;

export type IconName = keyof typeof PATHS;

/** px at the normal text size, as rem: an icon grows with the words beside it. */
const rem = (px: number) => `${px / 16}rem`;

/** `filled` fills the shape (a set star). */
export function Icon({ name, size = 16, filled = false }: { name: IconName; size?: number; filled?: boolean }) {
  return (
    <svg
      className="icon"
      width={rem(size)}
      height={rem(size)}
      viewBox="0 0 24 24"
      fill={filled ? "currentColor" : "none"}
      stroke="currentColor"
      strokeWidth={name === "more" || name === "needs" ? 2.6 : 2}
      strokeLinecap="round"
      strokeLinejoin="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d={PATHS[name]} />
    </svg>
  );
}

/** The Cadenza mark: a fermata (an arc over a dot). */
export function Logo({ size = 22 }: { size?: number }) {
  return (
    <svg
      className="logo"
      width={rem(size)}
      height={rem(size)}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="2.2"
      strokeLinecap="round"
      aria-hidden="true"
      focusable="false"
    >
      <path d="M4 16a8 8 0 0 1 16 0" />
      <circle cx="12" cy="16" r="1.6" fill="currentColor" stroke="none" />
    </svg>
  );
}
