// The viewer's page in the app goes to no other address: a tapped link comes to the app, which opens it. PostWebView
// says the same from its side.

/** Runs in the page's head, before anything of an artifact is there. */
export const STAY_SCRIPT = `(function () {
  document.currentScript.remove();
  // Older engines don't have this event.
  if (window.navigation) navigation.addEventListener("navigate", function (e) {
    if (!e.destination.sameDocument) e.preventDefault();
  });
  // For those: no HTML put in the page brings a meta element, which the viewer never needs.
  function kept(html) { return html == null ? html : String(html).replace(/<meta\\b/gi, "<x-meta"); }
  function look(kind, name) {
    var proto = window[kind] && window[kind].prototype;
    var was = proto && Object.getOwnPropertyDescriptor(proto, name);
    if (!was) return;
    var now = { configurable: true, enumerable: was.enumerable };
    if (was.set) {
      now.get = was.get;
      now.set = function (html) { was.set.call(this, kept(html)); };
    } else {
      now.writable = true;
      now.value = function () {
        var given = Array.prototype.slice.call(arguments);
        // Only this one is told the place first.
        var at = name === "insertAdjacentHTML" ? 1 : 0;
        given[at] = kept(given[at]);
        return was.value.apply(this, given);
      };
    }
    Object.defineProperty(proto, name, now);
  }
  ["Element", "ShadowRoot"].forEach(function (kind) {
    ["innerHTML", "outerHTML", "insertAdjacentHTML", "setHTMLUnsafe"].forEach(function (name) { look(kind, name); });
  });
  look("Range", "createContextualFragment");
})();`;
