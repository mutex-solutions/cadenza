// The pages the app writes for its WebViews (src/lib/host*.ts) hold their scripts and styles as text, and the app's code
// would carry every comment and every indent in them. A release leaves both out. New lines stay: a script may need them.
const path = require("node:path");

const expo = path.dirname(require.resolve("expo/package.json"));
const metroConfig = path.dirname(require.resolve("@expo/metro-config/package.json", { paths: [expo] }));
const { parseSync, traverse } = require(require.resolve("@babel/core", { paths: [metroConfig] }));

const PAGES = /[\\/]apps[\\/]mobile[\\/]src[\\/]lib[\\/]host\w*\.ts$/;

/** A text without the lines that are only a comment, and without what stands before the first word of a line. */
const shorter = (text) => text.replace(/\n[ \t]*\/\/[^\n]*(?=\n)/g, "").replace(/\n[ \t]+/g, "\n");

/** pageScripts gives the code to build for a file. What stands after a page's text keeps its line. */
function pageScripts(file, code) {
  if (!PAGES.test(file)) return code;
  const text = code.toString("utf8");
  const ast = parseSync(text, { filename: file, configFile: false, babelrc: false, parserOpts: { plugins: ["typescript"] } });
  const changes = [];
  traverse(ast, {
    TemplateLiteral({ node }) {
      let gone = 0;
      for (const { start, end } of node.quasis) {
        const [before, after] = [text.slice(start, end), shorter(text.slice(start, end))];
        gone += before.split("\n").length - after.split("\n").length;
        changes.push({ start, end, put: after });
      }
      changes.push({ start: node.end, end: node.end, put: "\n".repeat(gone) });
    },
  });
  let made = text;
  for (const { start, end, put } of changes.sort((a, b) => b.start - a.start)) made = made.slice(0, start) + put + made.slice(end);
  return Buffer.from(made);
}

module.exports = { pageScripts };
