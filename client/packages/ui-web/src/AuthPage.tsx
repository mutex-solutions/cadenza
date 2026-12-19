import type { ReactNode } from "react";
import { Logo } from "./Icon.tsx";

/**
 * The page every sign-in, setup and first-run screen sits on (design/signin.html):
 * no card, one 380px column in the middle, the Cadenza mark, a mono title and
 * the server's address under it.
 */
export function AuthPage({
  title,
  where = location.host,
  children,
  fine,
}: {
  title: string;
  /** The line under the title; the server's address unless given. */
  where?: ReactNode;
  children: ReactNode;
  /** The small print at the bottom. */
  fine?: ReactNode;
}) {
  return (
    <main id="main" className="auth">
      <div className="auth-in">
        <div className="auth-brand">
          <Logo size={20} />
          Cadenza
        </div>
        <h1>{title}</h1>
        {where && <p className="auth-where">{where}</p>}
        {children}
        {fine && <div className="auth-fine">{fine}</div>}
      </div>
    </main>
  );
}
