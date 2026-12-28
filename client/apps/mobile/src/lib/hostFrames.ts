// Where an artifact's web page runs. A frame takes over the policy of the page that opens it, and the viewer's page lets
// no script of a web page run. So a helper frame, made before that policy is set, opens an empty document for each web
// page. The viewer writes the page into it, as it does into page-frame.html on the web. Nothing is asked of the server,
// so a kept web page opens without a connection.

/** What the viewer gives a web page's frame as its address: this script then puts the empty document there. */
export const PAGE_FRAME = "about:blank";

/** As WEBPAGE_CSP of the viewer, which writes the same into each web page. */
const POLICY =
  "default-src 'none'; script-src 'unsafe-inline'; style-src 'unsafe-inline'; img-src data: blob:; media-src data: blob:; font-src data:";

/** The empty document, as client/apps/web/public/page-frame.html. Its port answers for as long as this window is there.
 * The page gets this window: no name of ours stays in it. One without a doctype is laid out as in a srcdoc. */
const EMPTY = `<!doctype html><meta charset="utf-8"><title>Page</title><script>(function(){var c=new MessageChannel(),say=c.port1.postMessage.bind(c.port1);c.port1.onmessage=function(){say(1)};addEventListener("message",function page(e){if(e.source!==parent||typeof e.data!=="string")return;removeEventListener("message",page);document.open();document.write((/^\\s*<!doctype/i.test(e.data)?"":"<!doctype html>")+e.data);document.close()});addEventListener("load",function(){parent.postMessage("cz-page-ready","*",[c.port2])},{once:true})})()</script>`;

/**
 * Its address. Not a blob: in WebKit a closed page can't go to its own "#tab" there. The app knows this one, so it lets no
 * other into a frame.
 * @internal Exported for its tests.
 */
export const EMPTY_PAGE = `data:text/html;charset=utf-8,${encodeURIComponent(EMPTY).replace(/[!'()*]/g, (c) => `%${c.charCodeAt(0).toString(16)}`)}`;

/** A data: address without its place: its head in small letters, and the text it stands for. Null when it is none. */
function dataPage(url: string): string | null {
  const [address = ""] = url.split("#", 1);
  const comma = address.indexOf(",");
  if (comma < 0) return null;
  try {
    return `${address.slice(0, comma).toLowerCase()},${decodeURIComponent(address.slice(comma + 1))}`;
  } catch {
    return null;
  }
}

const EMPTY_TEXT = dataPage(EMPTY_PAGE);

/** Whether an address is the empty document's, or a place in it. Each engine escapes other letters, in its own case. */
export const isEmptyPage = (url: string): boolean => dataPage(url) === EMPTY_TEXT;

/** How long a page may take to say that it is still there (ms); a busy one is slow to. */
const STILL_THERE = 5000;

/** Runs in the page's head, before its policy. */
export const FRAMES_SCRIPT = `(function () {
  document.currentScript.remove();
  var helper = document.createElement("iframe");
  helper.hidden = true;
  document.documentElement.appendChild(helper);
  var w = helper.contentWindow;
  // The helper has to be the one that opens the document: the policy comes from there.
  var open = new w.Function("frame", "url", "frame.location.replace(url)");
  var meta = w.document.createElement("meta");
  meta.httpEquiv = "Content-Security-Policy";
  meta.content = ${JSON.stringify(POLICY)};
  w.document.head.appendChild(meta);
  var seen = new WeakSet();
  new MutationObserver(function () {
    document.querySelectorAll("iframe").forEach(function (frame) {
      if (frame === helper || seen.has(frame)) return;
      // The viewer makes closed frames only.
      if (frame.getAttribute("sandbox") !== "allow-scripts") return frame.remove();
      // It gives them this address; the oldest one that still runs writes the page into the frame itself.
      if (frame.getAttribute("src") !== "${PAGE_FRAME}") return frame.hasAttribute("srcdoc") ? undefined : frame.remove();
      seen.add(frame);
      open(frame.contentWindow, "${EMPTY_PAGE}");
    });
  }).observe(document, { childList: true, subtree: true });
  var ports = new WeakMap();
  addEventListener("message", function (e) {
    if (e.data !== "cz-page-ready" || !e.ports[0]) return;
    document.querySelectorAll("iframe").forEach(function (frame) {
      if (seen.has(frame) && frame.contentWindow === e.source && !ports.has(frame)) ports.set(frame, e.ports[0]);
    });
  });
  // The viewer takes out a frame that loads again: its page has left. But WebKit says "load" also when a page only goes
  // to a place in itself. So the page is asked, and only one that doesn't answer goes.
  document.addEventListener("load", function (e) {
    var frame = e.target, port = ports.get(frame);
    if (!port) return;
    e.stopImmediatePropagation();
    var gone = setTimeout(function () { frame.remove(); }, ${STILL_THERE});
    port.onmessage = function () { clearTimeout(gone); };
    port.postMessage(1);
  }, true);
})();`;
