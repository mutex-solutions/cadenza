// What a note says about lines that another's took the place of: to whom, in which words, and about which version.
import type { Author, MadeBy, PostView, ThreadView } from "@cadenza/app-transport/api";
import { describe, expect, it } from "vitest";
import { NoteTold, replacedIn } from "./noteTold.ts";

const LONG = { handle: "long", name: "Long" };
const CODEX: MadeBy = { kind: "agent", agent: "codex", machine: "vm-03" };
type Who = "long" | "mai" | "lea" | "codex";
type Made = [who: Who, body: string, begunOn?: number];

/** Versions as `reader` reads them: who made each, its lines, and the version its words were begun on. */
function view(reader: Who, versions: Made[]): ThreadView {
  const author = (who: Who): Author | undefined =>
    who === "long" || who === "codex"
      ? undefined
      : { id: "", handle: who, name: who === "lea" ? "Lea" : "Mai", server: "", you: who === reader };
  const posts = versions.map(([who, body, base_version], i): PostView => {
    const made_by: MadeBy = who === "codex" ? CODEX : { kind: author(who) ? "person" : "owner" };
    return {
      id: `p_${i}`,
      seq: i + 1,
      title: "T",
      summary: body,
      attachments: [],
      created_at: i,
      made_by,
      author: author(who),
      base_version,
    };
  });
  return { posts, replies: [], questions: [], thread: {} } as unknown as ThreadView;
}
const said = (reader: Who, told: number[], ...versions: Made[]) =>
  replacedIn(view(reader, versions), told, reader === "long" ? undefined : LONG);

describe("lines that another's took the place of", () => {
  const maiOverLong: Made[] = [
    ["long", "one"],
    ["long", "one, Long"],
    ["mai", "one, Mai", 1],
  ];

  it("who wrote them reads who changed them", () => {
    expect(said("long", [], ...maiOverLong)).toEqual({ text: "Mai changed lines you were writing.", action: "Show version 2", version: 2 });
  });

  it("whose lines stayed reads that they did", () => {
    const text = "Long changed lines you were writing. Yours were kept.";
    expect(said("mai", [], ...maiOverLong)).toEqual({ text, action: "Show version 2", version: 2 });
  });

  it("anybody else reads both names, until they write in the note", () => {
    const text = "Mai changed lines Long was writing.";
    expect(said("lea", [], ...maiOverLong)).toEqual({ text, action: "Show version 2", version: 2 });
    expect(said("lea", [], ...maiOverLong, ["lea", "one, Mai\nLea"])).toBeUndefined();
  });

  it("who wrote both isn't told that somebody else did", () => {
    const both = said("mai", [], ["long", "one"], ["mai", "one, phone"], ["mai", "one, laptop", 1]);
    expect(both).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
  });

  it("an agent's are told to its person and to who wrote over them", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["codex", "one, Codex"],
      ["mai", "one, Mai", 1],
    ];
    expect(said("long", [], ...versions)?.text).toBe("Mai changed lines Codex on vm-03 was writing.");
    expect(said("mai", [], ...versions)?.text).toBe("Codex on vm-03 changed lines you were writing. Yours were kept.");
  });

  it("says nothing twice, nothing of lines that are back, and nothing of who saw what they changed", () => {
    expect(said("long", [2], ...maiOverLong)).toBeUndefined();
    expect(said("long", [], ...maiOverLong, ["lea", "one, Long"])).toBeUndefined();
    expect(said("long", [], ["long", "one"], ["long", "one, Long"], ["mai", "one, Mai"])).toBeUndefined();
  });

  it("names the version that has the lines, not one in between", () => {
    const strip = said(
      "long",
      [],
      ["long", "one\ntwo"],
      ["long", "one, Long\ntwo"],
      ["lea", "one, Long\nLea"],
      ["mai", "one, Mai\nLea", 1],
    );
    expect(strip).toMatchObject({ text: "Mai changed lines you were writing.", version: 2 });
  });

  it("nobody is told when no line is gone, whatever a version says it was begun on", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["long", "one\ntwo"],
      ["mai", "one\ntwo\nthree", 1],
    ];
    for (const who of ["long", "lea", "mai"] as const) expect(said(who, [], ...versions)).toBeUndefined();
  });

  it("an agent's version is made from the text it read, whatever it says", () => {
    expect(said("long", [], ["long", "one"], ["long", "one, Long"], ["codex", "one, Codex", 1])).toBeUndefined();
  });

  it("who read of a later version has read of those before it that the same words took the place of", () => {
    const versions: Made[] = [
      ["long", "one\ntwo"],
      ["long", "one, Long\ntwo"],
      ["lea", "one, Long\ntwo, Lea"],
      ["mai", "one, Mai\ntwo, Mai", 1],
    ];
    expect(said("mai", [], ...versions)?.version).toBe(3);
    expect(said("mai", [3], ...versions)).toBeUndefined();
    expect(said("long", [3], ...versions)?.version).toBe(2);
  });

  it("a line taken out by one and changed by the other is told of, too", () => {
    expect(said("long", [], ["long", "one\ntwo"], ["long", "one"], ["mai", "one\ntwo, Mai", 1])?.version).toBe(2);
  });

  it("names who took the line out, not who wrote beside it since", () => {
    for (const [between, other] of [
      ["lea", "Lea"],
      ["codex", "Codex on vm-03"],
    ] as const) {
      const versions: Made[] = [
        ["long", "one\ntwo"],
        ["long", "one"],
        [between, "one\nthree"],
        ["mai", "one\ntwo, Mai\nthree", 1],
      ];
      expect(said("long", [], ...versions)).toMatchObject({ text: "Mai changed lines you were writing.", version: 2 });
      expect(said("lea", [], ...versions)).toMatchObject({ text: "Mai changed lines Long was writing.", version: 2 });
      const kept = "Long changed lines you were writing. Yours were kept.";
      expect(said("mai", [], ...versions), other).toMatchObject({ text: kept, version: 2 });
    }
    // The other way round: the line was added first and the other one taken out after it.
    const versions: Made[] = [
      ["long", "one\ntwo"],
      ["lea", "one\ntwo\nthree"],
      ["long", "one\nthree"],
      ["mai", "one\ntwo, Mai\nthree", 1],
    ];
    expect(said("lea", [], ...versions)).toMatchObject({ text: "Mai changed lines Long was writing.", version: 3 });
    // Nor who took out a line that these words never had.
    versions.splice(3, 1, ["codex", "one"], ["mai", "one\ntwo, Mai", 1]);
    expect(said("lea", [], ...versions)).toMatchObject({ text: "Mai changed lines Long was writing.", version: 3 });
  });

  it("names who took the line out also when the note got another title before", () => {
    const versions: Made[] = [
      ["long", "one\ntwo"],
      ["long", "one\ntwo"],
      ["lea", "one"],
      ["mai", "one\ntwo, Mai", 1],
    ];
    const renamed = (reader: Who) => {
      const now = view(reader, versions);
      for (const p of now.posts.slice(1)) p.title = "U";
      return replacedIn(now, [], reader === "long" ? undefined : LONG);
    };
    expect(renamed("lea")).toMatchObject({ text: "Mai changed lines you were writing.", version: 3 });
    expect(renamed("mai")).toMatchObject({ text: "Lea changed lines you were writing. Yours were kept.", version: 3 });
  });

  it("a title that one device changed and another put back is told of as lines are", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["long", "one"],
      ["long", "one", 1],
    ];
    const now = view("long", versions);
    now.posts[1]!.title = "U";
    expect(replacedIn(now, [])).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
  });

  it("nobody is told of a line that was taken out and put back before", () => {
    const versions: Made[] = [
      ["long", "one\ntwo"],
      ["long", "one"],
      ["lea", "one\ntwo"],
      ["mai", "one\ntwo\nthree", 1],
    ];
    for (const who of ["long", "lea", "mai"] as const) expect(said(who, [], ...versions)).toBeUndefined();
  });

  /** One picture under one name: whose bytes each version has. */
  const pictures = (reader: Who, shas: string[], ...versions: Made[]) => {
    const now = view(reader, versions);
    now.posts.forEach((p, i) => {
      p.attachments = [{ index: 0, file: { sha256: shas[i] ?? "", size: 1, type: "image/png", name: "map.png" } }];
    });
    return (told: number[] = []) => replacedIn(now, told, reader === "long" ? undefined : LONG);
  };

  it("a picture replaced by somebody who had not seen it is told of, also when words were written since", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["long", "one"],
      ["mai", "one", 1],
      ["mai", "one\ntwo"],
    ];
    const said = pictures("long", ["old", "a", "b", "b"], ...versions);
    expect(said()).toEqual({ text: "Mai changed lines you were writing.", action: "Show version 2", version: 2 });
    expect(said([2])).toBeUndefined();
  });

  it("names the version with the picture that is gone, not one with the picture that stayed", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["long", "one"],
      ["long", "one", 1],
      ["long", "one\ntwo", 1],
    ];
    const said = pictures("long", ["old", "a", "b", "b"], ...versions);
    expect(said()).toEqual({ text: "Also changed on another device.", action: "Show version 2", version: 2 });
    expect(said([2])).toBeUndefined();
  });

  it("nobody is told that a drawing was drawn on and then written beside: the picture it is shown by has another name each time", () => {
    const now = view("long", [
      ["long", "one"],
      ["long", "one"],
      ["mai", "one\ntwo", 1],
    ]);
    ["a", "b", "b"].forEach((sha, i) => {
      const drawn = [
        { sha256: sha, name: "map.excalidraw", type: "application/json" },
        { sha256: `png-${sha}`, name: `drawing-${sha.repeat(64)}.png`, type: "image/png" },
      ];
      now.posts[i]!.attachments = drawn.map((f, index) => ({ index, file: { ...f, size: 1 } }));
    });
    expect(replacedIn(now, [])).toBeUndefined();
  });

  it("a picture taken out by one while the other wrote is told of, too", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["long", "one"],
      ["mai", "one", 1],
    ];
    const now = view("long", versions);
    const picture = [{ index: 0, file: { sha256: "a".repeat(64), size: 1, type: "image/png", name: "map.png" } }];
    for (const i of [0, 2]) now.posts[i]!.attachments = picture;
    expect(replacedIn(now, [])).toMatchObject({ text: "Mai changed lines you were writing.", version: 2 });
  });
});

/** Opens the note again and again and reads what it says, the app closed in between: which versions it told of. */
function toldOf(told: NoteTold, versions: Made[]): number[] {
  const seen: number[] = [];
  for (let i = 0; i < 200; i++) {
    told = new NoteTold({ since: 0, ...told.snapshot() });
    told.read({ view: view("long", versions) });
    const version = told.notice?.version;
    if (!version) break;
    seen.push(version);
    told.add(version);
  }
  return seen;
}

it("tells each version once, also of more than a device remembers, and goes on with what comes later", () => {
  const versions: Made[] = [["long", "start"]];
  const clash = (i: number) => void versions.push(["long", `Long ${i}`], ["mai", `Mai ${i}`, 2 * i - 1]);
  for (let i = 1; i <= 60; i++) clash(i);
  const told = new NoteTold();
  const seen = toldOf(told, versions);
  expect(seen).toEqual(Array.from({ length: 50 }, (_, i) => 120 - 2 * i));
  for (const v of seen) told.add(v);
  expect(told.snapshot().told).toHaveLength(50);
  clash(61);
  expect(toldOf(told, versions)).toEqual([122]);
  told.add(122);
  expect(told.snapshot().told).toHaveLength(50);
  expect(toldOf(told, versions)).toEqual([]);
});

it("a new device tells only of what was replaced since it first read the note", () => {
  const versions: Made[] = [
    ["long", "start"],
    ["long", "Long 1"],
    ["mai", "Mai 1", 1],
    ["long", "Long 2"],
  ];
  const read = (told: NoteTold) => told.read({ view: view("long", versions) }) && told.notice?.version;
  const told = new NoteTold();
  expect(read(told)).toBeUndefined();
  // Also a line from before that: it was replaced after it.
  versions.push(["mai", "Mai 2", 3]);
  expect(read(new NoteTold(told.snapshot()))).toBe(4);
});

it("an older one is told of after a newer one", () => {
  const versions: Made[] = [
    ["long", "start"],
    ["long", "Long 1"],
    ["mai", "Mai 1", 1],
    ["long", "Long 2"],
    ["mai", "Mai 2", 3],
  ];
  expect(toldOf(new NoteTold(), versions)).toEqual([4, 2]);
});

it("a version says what it was begun on only when lines met", () => {
  const told = new NoteTold();
  told.met({ begunOn: 3, kept: false });
  expect(told.writtenOn).toEqual({});
  told.clash();
  told.met({ begunOn: 4, kept: false });
  expect(new NoteTold(told.snapshot()).writtenOn).toEqual({ written_on: 3 });
  told.inVersion();
  expect(told.writtenOn).toEqual({});
});

describe("what met while no page showed the note", () => {
  const AGENTS = { text: "Codex on vm-03 changed lines you were writing. Yours were kept.", action: "Show version 2", version: 2 };
  const reads = (told: NoteTold, ...versions: Made[]) => {
    told.read({ view: view("long", versions) });
    return told.notice;
  };

  it("is still to be told when the words are a version, until somebody saw it", () => {
    const told = new NoteTold({ since: 1 });
    told.clash(AGENTS);
    told.inVersion();
    const next = new NoteTold(told.snapshot());
    expect(reads(next, ["long", "one"], ["codex", "one, Codex"])).toEqual(AGENTS);
    next.add();
    expect(next.notice).toEqual(AGENTS);
    next.add(2);
    expect(next.snapshot().missed).toBeUndefined();
  });

  it("without a version stays until that very strip was seen", () => {
    const told = new NoteTold({ since: 1 });
    told.clash({ text: "Also changed on another device." });
    expect(reads(told, ["long", "one"])).toEqual({ text: "Also changed on another device." });
    told.add();
    told.know({ told: [1] });
    expect(told.notice).toBeDefined();
    told.add(0);
    expect(told.notice).toBeUndefined();
    expect(told.snapshot()).toEqual({ told: [1], since: 1 });
  });

  it("is told by what the versions show, where they do, and not a second time", () => {
    const versions: Made[] = [
      ["long", "one"],
      ["codex", "one\ntwo"],
      ["long", "one, there\ntwo"],
      ["long", "one, here\ntwo", 1],
    ];
    const told = new NoteTold({ since: 1, missed: 2 });
    expect(reads(told, ...versions)).toEqual({ text: "Also changed on another device.", action: "Show version 3", version: 3 });
    told.add(3);
    expect(reads(new NoteTold(told.snapshot()), ...versions)).toBeUndefined();
  });
});
