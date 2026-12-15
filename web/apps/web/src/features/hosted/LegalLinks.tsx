import type { Output } from "@cadenza/app-transport";
import "./hosted.css";

type Legal = Output<"version">["legal"];

/** The server's terms, privacy, support and status links, and the report form; only those it has. */
export function LegalLinks({ legal }: { legal?: Legal }) {
  const links: [string, string | undefined][] = [
    ["Terms", legal?.terms_url],
    ["Privacy", legal?.privacy_url],
    ["Support", legal?.support_url],
    ["Status", legal?.status_url],
  ];
  const shown = links.filter((l): l is [string, string] => !!l[1]);
  if (shown.length === 0) return null;
  return (
    <nav className="legal-links muted" aria-label="About this server">
      {shown.map(([label, href]) => (
        <a key={label} href={href} target="_blank" rel="noreferrer">
          {label}
        </a>
      ))}
      <a href="/report">Report content</a>
    </nav>
  );
}
