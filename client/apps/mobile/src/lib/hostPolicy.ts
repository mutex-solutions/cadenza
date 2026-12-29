// What the viewer's page in the app may run and load.

interface PagePolicy {
  /** The Cadenza server, e.g. "https://cadenza.example.com". */
  serverUrl: string;
  /** A secret of this page: only a script that carries it runs. */
  nonce: string;
  /** Where the server's files are besides the server itself (lib/fileOrigins). */
  fileOrigins?: readonly string[];
}

/**
 * The host page's Content-Security-Policy.
 *
 * Only the page's own scripts run, by their nonce, and the server's viewer files, by their address: a viewer newer than this app may load
 * a part the app doesn't know. Nothing an artifact names runs here, wherever it ends up in the page. Its web pages run
 * in frames that don't take this policy over (hostFrames).
 * Files come only from the server and from where it keeps them, as in the web app.
 */
export function hostCsp(o: PagePolicy): string {
  const origins = o.fileOrigins ?? [];
  const files = ["'self'", "data:", "blob:", ...origins].join(" ");
  return [
    "default-src 'none'",
    `script-src 'nonce-${o.nonce}' ${new URL(o.serverUrl).origin}/viewer/`,
    "style-src 'unsafe-inline'",
    `img-src ${files}`,
    `media-src ${files}`,
    "font-src data:",
    // data: for a kept page or text file, which the viewer reads with fetch.
    `connect-src ${["'self'", "data:", ...origins].join(" ")}`,
    // The empty document of hostFrames. Another page in a frame has this policy, so none of its scripts run.
    "frame-src data:",
    "base-uri 'none'",
    "form-action 'none'",
  ].join("; ");
}
