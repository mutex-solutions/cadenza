// How the viewer page in the app gets the viewer's parts (charts, diagrams), and the viewer itself when the server
// refused it as the page was loaded.

/** Part of the host page's script (hostHtml.ts), which gives it send and NONCE; hostLook.ts gives it drawnWith. */
export const PARTS_SCRIPT = `
  var V;
  // The viewer's parts come from the app, which keeps them; the server's address is the way back when it has none.
  var parts = {};
  function lazy(name) { return (window.CadenzaViewerLazy || {})[name]; }
  // Without the nonce: the policy then holds it to the server's own address, also when the server names another one.
  function fromServer(file, done) {
    var s = document.createElement("script");
    s.src = "/viewer/" + file + ".js";
    s.onload = s.onerror = function () { s.remove(); done(); };
    document.head.appendChild(s);
  }
  function part(name) {
    if (lazy(name)) return Promise.resolve(lazy(name));
    return new Promise(function (resolve, reject) {
      function ask() {
        fromServer("viewer-" + name, function () { if (lazy(name)) resolve(lazy(name)); else reject(new Error(name + " did not load")); });
      }
      parts[name] = function (text) {
        delete parts[name];
        if (typeof text !== "string") { ask(); return; }
        var s = document.createElement("script");
        s.nonce = NONCE;
        s.text = text;
        document.head.appendChild(s);
        s.remove();
        if (lazy(name)) resolve(lazy(name)); else ask();
      };
      send({ type: "part", name: name });
    });
  }
  function start() {
    V = window.CadenzaViewer;
    if (V && V.injectStyles) V.injectStyles();
    if (V && V.setLazyLoaders) V.setLazyLoaders({ chart: drawnWith("chart", "renderChart"), diagram: drawnWith("diagram", "renderDiagram"), pages: function () { return part("pages"); }, inpage: function () { return part("inpage"); }, media: function () { return part("media"); } });
  }
  start();
  // A viewer from an older server takes the longest numbers, which come as marked text (exactNumbers.ts), for words: it
  // gets them as JSON.parse reads them.
  function forViewer(attachments) {
    if (V.writtenNumbers) return attachments;
    return JSON.parse(JSON.stringify(attachments, function (_, v) {
      return typeof v === "string" && /^\\u2063\\u2060-?\\d+(\\.\\d+)?([eE][+-]?\\d+)?$/.test(v) ? Number(v.slice(2)) : v;
    }));
  }
  // The app says when (useViewerAgain): the server refused the viewer, or the part a chart or diagram needs.
  var asking = false;
  function again() {
    // A viewer from an older server may not have this method yet.
    if (V) { if (V.drawMissed) V.drawMissed(); return; }
    if (asking) return;
    asking = true;
    fromServer("viewer", function () {
      asking = false;
      start();
      // The app draws the posts anew on a page that is ready.
      if (V) send({ type: "ready" }); else noViewer();
    });
  }
  function noViewer() { send({ type: "error", message: "viewer not loaded" }); }
`;
