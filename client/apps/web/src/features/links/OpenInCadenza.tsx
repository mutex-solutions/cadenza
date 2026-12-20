import { openInAppUrl } from "@cadenza/app-state";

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
export function OpenInCadenza({ path, ua, origin = location.origin }: { path: string; ua?: string; origin?: string }) {
  if (!isPhoneBrowser(ua)) return null;
  return (
    <p className="open-app">
      <span>Have the Cadenza app?</span>
      <a className="linkbtn" href={openInAppUrl(origin + path)}>
        Open in Cadenza
      </a>
    </p>
  );
}
