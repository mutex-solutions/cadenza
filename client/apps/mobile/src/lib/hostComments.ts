// The comment button at every part of a post, as the viewer draws it inside the page: the app says who has one and how
// many comments the headings of a text have, and hears which was tapped. Writing happens in a sheet of the app.

/** The comment buttons of one post. */
export interface HostComments {
  postId: string;
  /** False for someone who can only read: only parts with comments show a button. */
  write: boolean;
  /** The first button says "Comment". */
  hint: boolean;
  /** How many comments each heading of the text has, by its label; the parts count their pins. */
  counts: Readonly<Record<string, number>>;
}

/**
 * Part of the host page's script (hostHtml.ts), which gives it send and V. A viewer from an older server knows neither
 * the option nor the headings, and then there is no button.
 */
export const COMMENTS_SCRIPT = `
  var commentsOf = {};
  var headings = {};
  function commentHost(postId) {
    var c = commentsOf[postId];
    if (!c) return undefined;
    return {
      readOnly: function () { return !c.write; },
      hint: function () { return !!c.hint; },
      open: function (place) {
        var m = { type: "comment", postId: postId, label: place.label };
        if (place.spot) m.spot = place.spot;
        send(m);
      }
    };
  }
  // Gives the headings of a post's text their buttons, and returns what the viewer gets for its parts.
  function commentText(post, section) {
    var text = section.querySelector(".cz-host-summary");
    var host = commentHost(post.id);
    if (!host || !text || !V.commentHeadings) return host;
    var made = V.commentHeadings(text, host, !post.attachments.length);
    headings[post.id] = made;
    // Only the first button of the post says what it is.
    if (made.labels.length) delete host.hint;
    host.taken = made.labels;
    return host;
  }
  function countHeadings(postId) {
    var c = commentsOf[postId];
    var v = viewers[postId];
    if (!c) return;
    if (headings[postId]) headings[postId].show(c.counts);
    if (v && v.countHeadings) v.countHeadings(c.counts);
  }
  function comments(c) {
    commentsOf[c.postId] = c;
    countHeadings(c.postId);
  }
`;
