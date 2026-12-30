import { IconPath, START_PATHS, type IconLook } from "./StartIcon.tsx";

/** Small line icons, drawn inline so they follow the text colour. They are decoration: the button text names the action. */
const PATHS = {
  ...START_PATHS,
  back: "M15 18l-6-6 6-6",
  camera: "M4 8h3l2-3h6l2 3h3v11H4zM12 17a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7z",
  pin: "M12 21s-6-5.6-6-11a6 6 0 0 1 12 0c0 5.4-6 11-6 11zM12 12.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z",
  undo: "M9 14L4 9l5-5M4 9h10a6 6 0 0 1 0 12h-3",
  archive: "M4 5h16v4H4zM5 9v10h14V9M10 13h4",
  bin: "M4 7h16M9 7V4h6v3M6 7l1 13h10l1-13M10 11v5M14 11v5",
  flag: "M5 21V4h13l-3 4.5 3 4.5H5",
  machine: "M4 5h16v11H4zM9 20h6M12 16v4",
  up: "M18 15l-6-6-6 6",
  plus: "M12 5v14M5 12h14",
  passkey: "M8 13a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM2 21a6 6 0 0 1 10-4.5M17 11v10m0 0 2-2m-2 2-2-2m2-8a2 2 0 1 0 0-4 2 2 0 0 0 0 4",
  lock: "M4 10h16v11H4zM8 10V7a4 4 0 0 1 8 0v3",
  mail: "M3 6h18v12H3zM3 7l9 6 9-6",
  link: "M10 14a5 5 0 0 0 7 0l3-3a5 5 0 0 0-7-7l-1 1M14 10a5 5 0 0 0-7 0l-3 3a5 5 0 0 0 7 7l1-1",
  copy: "M8 8h12v12H8zM16 8V4H4v12h4",
  warn: "M12 3l10 18H2zM12 10v5M12 18h.01",
  offline:
    "M2 2l20 20M8.5 16.5a5 5 0 0 1 7 0M5 13a10 10 0 0 1 5-2.8M19 13a10 10 0 0 0-2-1.5M2 8.8a15 15 0 0 1 4.2-2.6M22 8.8A15 15 0 0 0 11 5M12 20h.01",
  eye: "M2 12s3.6-6.5 10-6.5S22 12 22 12s-3.6 6.5-10 6.5S2 12 2 12zM12 15a3 3 0 1 0 0-6 3 3 0 0 0 0 6z",
  prompt: "M5 7l5 5-5 5M13 17h6",
  info: "M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM12 11v6M12 7.5h.01",
} as const;

export type IconName = keyof typeof PATHS;

/** Any icon. What is in the web app's first load takes StartIcon: this one brings every shape. */
export function Icon({ name, ...look }: IconLook & { name: IconName }) {
  return <IconPath d={PATHS[name]} bold={name === "more" || name === "needs"} {...look} />;
}
