package sizecheck

import (
	"fmt"
	"strings"
	"testing"
)

func describe(fns []fn) string {
	var parts []string
	for _, f := range fns {
		parts = append(parts, fmt.Sprintf("%s:%d-%d/%d", f.name, f.start, f.end, f.args))
	}
	return strings.Join(parts, " ")
}

func TestTSFuncs(t *testing.T) {
	cases := []struct {
		name, src, want string
	}{
		{"declaration", "function add(a: number, b: number): number {\n  return a + b;\n}\n", "add:1-3/2"},
		{"generic declaration", "export function first<T>(xs: T[]): T | undefined {\n  return xs[0];\n}\n", "first:1-3/1"},
		{"const arrow", "const f = (a, b, c) => {\n  a();\n};\n", "f:1-3/3"},
		{"async arrow with type", "export const load: Loader = async (id: string): Promise<Item> => {\n  x();\n};\n", "load:1-3/1"},
		{"bare arrow", "const double = x => {\n  return x * 2;\n};\n", "double:1-3/1"},
		{"expression arrow has args only", "const g = (a, b) => a + b;\n", "g:1-0/2"},
		{"method", "class A {\n  async save(x: X, y: Y) {\n    go();\n  }\n}\n", "save:2-4/2"},
		{"object property arrow", "const o = {\n  run: (a: A) => {\n    a();\n  },\n};\n", "run:2-4/1"},
		{"top-level callbacks are named after their call", "items.map((i) => {\n  return i;\n});\nuseEffect(() => {\n  go();\n}, []);\n", "map:callback:1-3/1 useEffect:callback:4-6/0"},
		{"callbacks inside a function count toward it", "function f() {\n  xs.forEach((x) => {\n    g(x);\n  });\n}\n", "f:1-5/0"},
		{"callbacks inside a top-level callback count toward it", "test(\"a\", () => {\n  xs.forEach(function (x) {\n  });\n});\n", "test:callback:1-4/0"},
		{"a describe block is measured by its tests", "describe(\"x\", () => {\n  it(\"y\", () => {\n  });\n  it(\"z\", () => {\n  });\n});\n", "it:callback:2-3/0 it:callback:4-5/0"},
		{"callback outside a call", "const handlers = [\n  () => {\n  },\n];\n", "callback:2-3/0"},
		{"function expression assigned", "const f = function (a) {\n  a();\n};\n", "f:1-3/1"},
		{"async function expression assigned", "const f = async function (a, b) {\n};\n", "f:1-2/2"},
		{"named function expression", "const f = function inner(a) {\n};\n", "inner:1-2/1"},
		{"function expression as a property", "const o = {\n  key: function (a, b) {\n    a();\n  },\n};\n", "key:2-4/2"},
		{"default export function", "export default function () {\n  go();\n}\n", "default:1-3/0"},
		{"default export arrow", "export default async (a: A) => {\n  go();\n};\n", "default:1-3/1"},
		{"control flow is not a function", "if (a) {\n  b();\n} else if (c) {\n}\nfor (const x of y) {\n}\nwhile (z) {\n}\n", ""},
		{"call then block is not a method", "try {\n  go();\n} catch (e) {\n  log(e);\n}\n", ""},
		{"this parameter is not counted", "function h(this: Window, a: A) {\n}\n", "h:1-2/1"},
		{"generic and object params", "function p(a: Map<string, number>, { b, c }: Props, d = [1, 2]) {\n}\n", "p:1-2/3"},
		{"function-typed param also counts its arguments", "function q(cb: (a: A, b: B) => void, n: number) {\n}\n", "cb:1-0/2 q:1-2/2"},
		{"object return type", "function r(): { a: string } {\n  return { a: '' };\n}\n", "r:1-3/0"},
		{"interface signatures are skipped", "interface I {\n  m(a: A): void;\n  n(): { x: number };\n}\n", ""},
		{"braces in strings and comments", "function s() {\n  const a = '}';\n  // }\n  /* { */\n  const b = \"{\";\n}\n", "s:1-6/0"},
		{"template literal", "function u(x) {\n  return `${x}}` + `{${`}`}`;\n}\n", "u:1-3/1"},
		{"regex literal", "function v(s) {\n  return s.replace(/[{}]/g, '');\n}\n", "v:1-3/1"},
		{"division is not a regex", "function w(a, b) {\n  return a / b / 2;\n}\n", "w:1-3/2"},
		{"apostrophe in JSX text", "function Card() {\n  return <p>Don't {go(\n    1)}</p>;\n}\n", "Card:1-4/0"},
		{"repeated names", "const a = () => {\n};\nconst b = {\n  a: () => {\n  },\n};\n", "a:1-2/0 a:4-5/0"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := describe(tsFuncs([]byte(c.src))); got != c.want {
				t.Errorf("got  %q\nwant %q", got, c.want)
			}
		})
	}
}

func TestBlankTSKeepsLengthAndLines(t *testing.T) {
	src := "const a = 'x'; // c\n/* d\n e */ const b = `t${a}u`;\n"
	got := blankTS([]byte(src))
	if len(got) != len(src) || strings.Count(string(got), "\n") != strings.Count(src, "\n") {
		t.Fatalf("length or lines changed: %q", got)
	}
	for _, gone := range []string{"'x'", "// c", "d", "t$", "u`"} {
		if strings.Contains(string(got), gone) {
			t.Errorf("%q was not blanked: %q", gone, got)
		}
	}
	if !strings.Contains(string(got), "{a}") {
		t.Errorf("template substitution should stay code: %q", got)
	}
}
