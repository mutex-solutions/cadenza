/** The host page's part for opened pictures and videos: what the viewer asks of the page and the app while one is open. */
export const PICTURES_SCRIPT = `
  // Pictures and videos open over the page, which then fills the screen. The app saves files, hands them on, writes the
  // comments and has the Back key; an older viewer doesn't know any of this and opens a picture's link.
  var PICTURE = ".cz-over";
  var closePicture = null;
  var commented = null;
  function openedOn(postId, comments) {
    var host = {
      mount: root,
      onOpen: function (on) { setFull(on ? root.querySelector(PICTURE) : null); },
      back: function (close) {
        closePicture = close;
        return function () { closePicture = null; };
      },
      save: function (file) { return ask("saveFile", file.sha256); },
      send: function (file) { return ask("sendFile", file.sha256); }
    };
    if (comments) host.comment = function (spot) {
      return new Promise(function (resolve) {
        commented = resolve;
        send({ type: "spot", postId: postId, spot: spot });
      });
    };
    return host;
  }
  // A picture in a post's text opens among the others there; one inside a link stays the link's.
  function opensIn(pictures, postId, img, a) {
    if (!V.opensPicture || img.closest("a")) return;
    var nth = pictures.push({ file: a.file, el: img, caption: img.alt, attachment: a.index }) - 1;
    V.opensPicture(img, img.alt || a.file.name, function () { viewers[postId].openFiles(pictures, nth); });
  }`;
