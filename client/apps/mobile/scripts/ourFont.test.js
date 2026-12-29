// Every text of the app names one of its two fonts: React Native draws one without a family in the phone's own font.
import { existsSync, globSync, readFileSync } from "node:fs";
import { createRequire } from "node:module";
import { dirname, join } from "node:path";
import { expect, it } from "vitest";

const SRC = join(import.meta.dirname, "../src");
// The workspace's own, as its lint uses it: the app's version has no parser to call.
const ts = createRequire(join(import.meta.dirname, "../../../package.json"))("typescript");

/** They draw with the style they are given: whoever uses them is looked at instead. */
const GIVEN = {
  "ui/Text.tsx": [],
  "ui/spoken.tsx": ["LiveText"],
  "ui/Title.tsx": ["Title"],
  "ui/RichText.tsx": ["RichText"],
  "features/artifact/FollowingLines.tsx": ["FollowingLines"],
};
const TEXTS = new Set(["Text", "TextInput", "RNText", "RNTextInput", "Animated.Text", ...Object.values(GIVEN).flat()]);
/** They draw only within another text, which their own file doesn't show. */
const WITHIN = new Set(["MadeBy", "Spans", "Words", "useLitText"]);

const parsed = new Map();
function parse(file) {
  const known = parsed.get(file);
  if (known) return known;
  const made = ts.createSourceFile(
    file,
    readFileSync(file, "utf8"),
    ts.ScriptTarget.Latest,
    true,
    file.endsWith("x") ? ts.ScriptKind.TSX : ts.ScriptKind.TS,
  );
  parsed.set(file, made);
  return made;
}

/** What a name stands for: a constant of the file, or one it imports from the app. */
function meant(name, from) {
  let found;
  const look = (n) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.name.text === name) found ??= n.initializer;
    if (ts.isImportDeclaration(n) && ts.isStringLiteral(n.moduleSpecifier) && n.moduleSpecifier.text.startsWith(".")) {
      const bindings = n.importClause?.namedBindings;
      const spec = bindings && ts.isNamedImports(bindings) ? bindings.elements.find((e) => e.name.text === name) : undefined;
      const base = join(dirname(from.fileName), n.moduleSpecifier.text);
      const file = [`${base}.ts`, `${base}.tsx`].find((f) => existsSync(f));
      if (spec && file) found ??= meant((spec.propertyName ?? spec.name).text, parse(file));
    }
    ts.forEachChild(n, look);
  };
  look(from);
  return found;
}

/** Whether a style always brings a family. What can't be read here, such as a style from props, counts as none. */
function hasFamily(e) {
  if (!e) return false;
  if (ts.isParenthesizedExpression(e) || ts.isAsExpression(e) || ts.isSatisfiesExpression(e)) return hasFamily(e.expression);
  if (ts.isArrayLiteralExpression(e)) return e.elements.some(hasFamily);
  if (ts.isConditionalExpression(e)) return hasFamily(e.whenTrue) && hasFamily(e.whenFalse);
  if (ts.isIdentifier(e)) return hasFamily(meant(e.text, e.getSourceFile()));
  if (ts.isCallExpression(e)) return e.arguments.length === 1 && hasFamily(e.arguments[0]);
  if (ts.isPropertyAccessExpression(e)) {
    const sheet = ts.isIdentifier(e.expression) ? meant(e.expression.text, e.getSourceFile()) : undefined;
    const styles = sheet && ts.isCallExpression(sheet) ? sheet.arguments[0] : sheet;
    if (!styles || !ts.isObjectLiteralExpression(styles)) return false;
    const own = styles.properties.find((p) => p.name?.getText() === e.name.text);
    return !!own && ts.isPropertyAssignment(own) && hasFamily(own.initializer);
  }
  if (!ts.isObjectLiteralExpression(e)) return false;
  return e.properties.some((p) => (ts.isSpreadAssignment(p) ? hasFamily(p.expression) : p.name?.getText() === "fontFamily"));
}

/** A text inside another has that one's font. */
function insideText(n) {
  for (let at = n; at.parent && !ts.isJsxAttribute(at); at = at.parent) {
    if (ts.isFunctionDeclaration(at) && WITHIN.has(at.name?.text)) return true;
    // Line is the text of a template's sample (Sketch.tsx).
    const around = ts.isJsxElement(at.parent) && at.parent.openingElement.tagName.getText();
    if (around && (TEXTS.has(around) || around === "Line")) return true;
  }
  return false;
}

/** The lines of a file with a text that has no family. */
function without(file) {
  const out = [];
  const look = (n) => {
    if ((ts.isJsxOpeningElement(n) || ts.isJsxSelfClosingElement(n)) && TEXTS.has(n.tagName.getText())) {
      const style = n.attributes.properties.find((p) => ts.isJsxAttribute(p) && p.name.getText() === "style");
      const value = style && ts.isJsxAttribute(style) && style.initializer;
      const family = !!value && ts.isJsxExpression(value) && hasFamily(value.expression);
      if (!family && !insideText(ts.isJsxOpeningElement(n) ? n.parent : n)) out.push(file.getLineAndCharacterOfPosition(n.pos).line + 1);
    }
    ts.forEachChild(n, look);
  };
  look(file);
  return out;
}

it("draws every text in one of the app's fonts", () => {
  const files = globSync("**/*.tsx", { cwd: SRC }).filter((f) => !f.includes(".test.") && !f.startsWith("test/") && !(f in GIVEN));
  expect(files.length).toBeGreaterThan(100);
  const found = files.flatMap((f) => without(parse(join(SRC, f))).map((line) => `${f}:${line}`));
  expect(found).toEqual([]);
});
