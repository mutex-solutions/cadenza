import { openInAppUrl } from "@cadenza/app-state/web";

/**
 * Whether this is a phone's browser, where the Cadenza app may be installed.
 * @internal Exported for its tests.
 */
export function isPhoneBrowser(ua: string = navigator.userAgent): boolean {
  return /Android|iPhone|iPad|iPod/.test(ua);
}

/**
 * Open in Cadenza: on a phone's browser, a link that hands this page's address to the app, since links on other
 * servers than ours can't open the app by themselves.
 */
export function OpenInCadenza({
  path,
  place,
  ua,
  origin = location.origin,
}: {
  path: string;
  /** The version and page on screen, as the address names them; read when the link is pressed. */
  place?: () => string;
  ua?: string;
  origin?: string;
}) {
  if (!isPhoneBrowser(ua)) return null;
  return (
    <p className="open-app">
      <span>Have the Cadenza app?</span>
      <a
        className="linkbtn"
        href={openInAppUrl(origin + path)}
        onClick={(e) => {
          e.currentTarget.href = openInAppUrl(origin + path + (place?.() ?? ""));
        }}
      >
        Open in Cadenza
      </a>
    </p>
  );
}
