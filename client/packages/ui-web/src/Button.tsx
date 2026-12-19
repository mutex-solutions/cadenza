import type { ButtonHTMLAttributes, ReactNode } from "react";

/** How a button looks: `pri` is the one main action (black), `sec` the rest, `link` a text action. */
type ButtonVariant = "pri" | "sec" | "pencil" | "danger" | "link" | "link-danger";

export interface ButtonProps extends Omit<ButtonHTMLAttributes<HTMLButtonElement>, "className"> {
  variant?: ButtonVariant;
  /** A smaller button for a row or a cell. */
  small?: boolean;
  /** As wide as its column (sign-in, sheets). */
  block?: boolean;
  /** An icon before the words. */
  icon?: ReactNode;
  /** While the action runs: the button reads as busy and ignores clicks, without looking disabled. */
  busy?: boolean;
  className?: string;
}

/** The app's button, with the mock's sizes: 46px high, 10px corners. */
export function Button({ variant = "sec", small, block, icon, busy, className, children, type = "button", onClick, ...rest }: ButtonProps) {
  const link = variant === "link" || variant === "link-danger";
  const cls = link
    ? `linkbtn${variant === "link-danger" ? " danger" : ""}`
    : `btn${variant === "sec" ? "" : ` ${variant}`}${small ? " sm" : ""}${block ? " block" : ""}`;
  return (
    <button
      type={type}
      className={className ? `${cls} ${className}` : cls}
      aria-busy={busy || undefined}
      onClick={busy ? (e) => e.preventDefault() : onClick}
      {...rest}
    >
      {icon}
      {children}
    </button>
  );
}
