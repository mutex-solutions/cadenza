import { rem } from "./StartIcon.tsx";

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
