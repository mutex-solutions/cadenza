/** The card of a request that waits, with the real checks and sealing. Its rules are tested in app-state; here is what stands on the screen. */
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { endText } from "@cadenza/app-state/keys/times";
import { gitHub, gitHubCode, gitHubPasskey, KeyStub } from "@cadenza/key-card/test/stub";
import {
  card,
  compared,
  enter,
  freshBrowser,
  headline,
  hideTab,
  KEY,
  lastAnswer,
  leaks,
  openKeys,
  press,
  settle,
  USER,
} from "./test/open.tsx";

const byName = (name: string | RegExp) => screen.queryByRole("button", { name });
/** The first field of gitHub: its kind, and what the agent calls it. */
const NAME = "Username “Username or email address”";
const choices = () => screen.queryAllByRole("radio").filter((r) => /Once|min|hour|day/.test(r.textContent));
let stub: KeyStub;

beforeEach(async () => {
  freshBrowser();
  stub = new KeyStub();
  stub.computer();
  await compared();
});
afterEach(async () => {
  await hideTab(false);
  vi.restoreAllMocks();
});

it("shows the agent's reason without gaps that would set a part of it apart", async () => {
  await openKeys(stub, stub.ask({ why: `Ok”${" ".repeat(76)}Checked by Cadenza.` }).id);
  expect(card()).toContain("“Ok' Checked by Cadenza.”");
});

it("says what the computer signed about what may stay there, and only then", async () => {
  const disk = "may end up on the computer’s disk.";
  const keeps = "This browser keeps what is filled in.";
  const said = async (asked: Parameters<KeyStub["ask"]>[0]) => {
    const { unmount } = await openKeys(stub, stub.ask(asked).id);
    const text = card();
    unmount();
    return [text.includes(disk), text.includes(keeps)];
  };
  expect(await said({})).toEqual([false, false]);
  expect(await said({ swap: true })).toEqual([false, false]);
  expect(await said({ swap: true, unlocked: true })).toEqual([true, false]);
  expect(await said({ ...gitHub })).toEqual([false, false]);
  expect(await said({ ...gitHub, keeps: true })).toEqual([false, true]);
  expect(await said({ ...gitHub, swap: true, unlocked: true, keeps: true })).toEqual([true, true]);
});

it("says that the agent can send the command more to do, only where the computer signed so", async () => {
  for (const input of [false, true]) {
    const { unmount } = await openKeys(stub, stub.ask({ input }).id);
    expect(card().includes("The agent can send the command more to do while it runs.")).toBe(input);
    unmount();
  }
});

it("says that the agent can change what a command uses, and where a time is offered what is best", async () => {
  const files = "The agent can change files this command uses, and get the key that way.";
  const best = "For a key that matters, choose Once.";
  for (const [asked, says] of [
    [{}, [true, false]],
    [{ duration: 900 }, [true, true]],
    [gitHub, [false, false]],
  ] as const) {
    const { unmount } = await openKeys(stub, stub.ask(asked).id);
    expect([card().includes(files), card().includes(best)]).toEqual(says);
    unmount();
  }
});

describe("a key for one command", () => {
  it("says who asks for what, shows the whole command and offers no time", async () => {
    await openKeys(stub, stub.ask({ argv: ["npm", "publish", "a b"], why: "Publish it." }).id);
    expect(headline().textContent).toBe("TOKEN");
    expect(card()).toContain("Claude Code on “Studio” asks for");
    expect(card()).toContain("Once, for this command");
    expect(card()).toContain("npm publish 'a b'");
    expect(card()).toContain("“Publish it.”");
    expect(card()).not.toContain("this server");
    expect(choices()).toEqual([]);
    expect(screen.queryByText(/In your password manager/)).toBeNull();
    expect(screen.getByRole("link", { name: "“Studio”" }).getAttribute("href")).toMatch(/\/settings\/agent-keys\/m_/);
  });

  it("gives it so that only the computer can read it, and keeps it nowhere", async () => {
    const row = stub.ask();
    await openKeys(stub, row.id);
    const input = enter("Key", KEY);
    await press("Give once");
    expect(await lastAnswer(stub, row.request)).toEqual({ duration: 0, values: [KEY] });
    expect([input.isConnected, input.value, document.querySelector("input")]).toEqual([false, "", null]);
    expect(card()).toContain("Given to Claude Code on “Studio”");
    expect(leaks(stub)).toEqual([]);
  });

  it("has no field any more while it is still being sent", async () => {
    await openKeys(stub, stub.ask().id);
    enter("Key", KEY);
    fireEvent.click(byName("Give once")!);
    expect([document.querySelector("input"), stub.sent, byName("Give once") !== null]).toEqual([null, [], true]);
    await settle();
    expect(stub.sent).toHaveLength(1);
  });

  it("names a program by its whole path in the command, where others than the system's owner can change it", async () => {
    const program = "/home/mai/.local/bin/gh";
    await openKeys(stub, stub.ask({ argv: ["gh", "pr"], program, system: false }).id);
    expect(document.querySelector(".key-cmd")!.textContent).toBe(`${program} pr`);
    expect(document.querySelector("details")!.open).toBe(false);
  });

  it("shows what the agent added to the program's environment, outside Details", async () => {
    await openKeys(stub, stub.ask({ argv: ["gh", "pr"], vars: ["PAGER=cat", "NO_COLOR=1"] }).id);
    const added = document.querySelector(".key-added")!;
    expect([added.textContent, added.closest("details")]).toEqual(["The agent also setsPAGER=cat\nNO_COLOR=1", null]);
  });

  it("points out a file that is called by another name", async () => {
    await openKeys(stub, stub.ask({ argv: ["/usr/bin/gh"], program: "/tmp/gh" }).id);
    expect(document.querySelector(".key-cmd")!.textContent).toBe("/tmp/gh");
    const details = document.querySelector("details")!;
    expect([details.open, details.textContent]).toEqual([true, expect.stringContaining("another name than the command: /usr/bin/gh")]);
  });

  it("has folder and program under Details", async () => {
    await openKeys(stub, stub.ask({ argv: ["tool"], program: "/bin/tool", system: true, folder: "/work/shop" }).id);
    const details = document.querySelector("details")!;
    expect([details.open, details.textContent]).toEqual([
      false,
      "DetailsFolder/work/shopProgram/bin/toolHow it gets the keyAs an environment variable: other programs of yours on that computer can read it while it runs.",
    ]);
  });

  it("can't be given while it is too short, and is emptied by several lines", async () => {
    await openKeys(stub, stub.ask().id);
    const give = () => byName("Give once") as HTMLButtonElement;
    expect(give().disabled).toBe(true);
    const input = enter("Key", "abc");
    expect([screen.queryByText("Too short.") !== null, give().disabled]).toEqual([true, true]);
    enter("Key", "abcd");
    expect([screen.queryByText("Too short."), give().disabled]).toEqual([null, false]);
    fireEvent.paste(input, { clipboardData: { getData: () => `${KEY}\nsecond` } });
    expect([input.value, give().disabled]).toEqual(["", true]);
    expect(screen.getByText("Keys with several lines don’t work yet.")).toBeTruthy();
    expect(stub.sent).toEqual([]);
  });

  it("is refused without anything that was typed", async () => {
    await openKeys(stub, stub.ask().id);
    enter("Key", KEY);
    await press("Refuse");
    expect(stub.sent.map((s) => [s.path.split("/").at(-1), s.body])).toEqual([["refuse", undefined]]);
    expect(card()).toContain("Refused for Claude Code on “Studio”");
    expect(leaks(stub)).toEqual([]);
  });

  it("keeps what was typed while one looks something up elsewhere, and empties it after a minute", async () => {
    await openKeys(stub, stub.ask().id);
    const input = enter("Key", KEY);
    const now = vi.spyOn(Date, "now");
    const start = Date.now();
    for (const [seconds, value] of [
      [59, KEY],
      [60, ""],
    ] as const) {
      now.mockReturnValue(start);
      await hideTab(true);
      now.mockReturnValue(start + seconds * 1000);
      await hideTab(false);
      expect(input.value).toBe(value);
    }
    expect(screen.getByText("You were away for a minute, so the fields were emptied.")).toBeTruthy();
    expect((byName("Give once") as HTMLButtonElement).disabled).toBe(true);
  });

  it("empties the field at once when the page is left for another one, which the browser may keep for Back", async () => {
    await openKeys(stub, stub.ask().id);
    const input = enter("Key", KEY);
    fireEvent(window, new Event("pagehide"));
    expect(input.value).toBe("");
  });

  it("empties the field when the browser stops the page in the background, and its clock with it", async () => {
    await openKeys(stub, stub.ask().id);
    const input = enter("Key", KEY);
    await hideTab(true);
    fireEvent(document, new Event("freeze"));
    expect(input.value).toBe("");
  });
});

describe("a key for a time", () => {
  it("offers up to the requested time and counts from the request", async () => {
    const now = 1_798_387_200;
    vi.spyOn(Date, "now").mockReturnValue(now * 1000);
    const row = stub.ask({ duration: 3600 }, { asked: now - 120 });
    await openKeys(stub, row.id);
    expect(choices().map((c) => [c.textContent, c.getAttribute("aria-checked")])).toEqual([
      ["Once", "false"],
      ["15 min", "false"],
      ["1 hourasked", "true"],
    ]);
    expect(card()).toContain("Planned command");
    expect(card()).toContain(`And any commanduntil ${endText(row.asked + 3600, now)}`);
    expect(byName(`Give until ${endText(row.asked + 3600, now)}`)).toBeTruthy();
    for (const [choice, label] of [
      [/^15 min/, `Give until ${endText(row.asked + 900, now)}`],
      [/^Once/, "Give once"],
    ] as const) {
      fireEvent.click(screen.getByRole("radio", { name: choice }));
      expect(byName(label)).toBeTruthy();
    }
    // Once takes the clock away, and the choice stays.
    expect([card()?.includes("And any command"), card()?.includes("This command"), choices().length]).toEqual([false, true, 3]);
    fireEvent.click(screen.getByRole("radio", { name: /^15 min/ }));
    enter("Key", KEY);
    await press(`Give until ${endText(row.asked + 900, now)}`);
    expect(await lastAnswer(stub, row.request)).toEqual({ duration: 900, values: [KEY] });
  });
});

describe("a sign-in", () => {
  const before = (one: string, two: string) => expect(card()!.indexOf(one)).toBeLessThan(card()!.indexOf(two));

  it("says what happens and what to search for, before the first field", async () => {
    const row = stub.ask(gitHub);
    await openKeys(stub, row.id);
    expect(headline().textContent).toBe("github.com");
    expect(card()).toContain("Claude Code on “Studio” wants to sign in at");
    const what = "Cadenza fills your username and password once, only at this address. The agent could read them on the page.";
    before("“Open the pull request for the new menu.”", what);
    before(what, "In your password manager, search for github.com.");
    expect(card()).not.toContain("this server");
    before("search for github.com.", NAME);
    expect(card()).not.toMatch(/Details|doesn’t get/);
    enter(NAME, USER);
    expect((byName("Fill in and submit") as HTMLButtonElement).disabled).toBe(true);
    enter("Password", KEY);
    await press("Fill in and submit");
    expect(await lastAnswer(stub, row.request)).toEqual({ duration: 0, values: [USER, KEY] });
    expect([document.querySelector("input"), leaks(stub)]).toEqual([null, []]);
  });

  it("tells the browser not to write down what stands in its fields, and says to managers what the empty ones are for", async () => {
    await openKeys(stub, stub.ask(gitHub).id);
    const hints = () => [...document.querySelectorAll<HTMLInputElement>("form.key-give input")].map((field) => field.autocomplete);
    expect(hints()).toEqual(["username", "current-password"]);
    enter(NAME, USER);
    expect(hints()).toEqual(["off", "current-password"]);
    enter("Password", KEY);
    expect(hints()).toEqual(["off", "off"]);
  });

  it("calls a field by its kind and has what the agent calls it small beside it", async () => {
    const fields = [
      { name: "login", kind: "username" as const, label: "Password" },
      { name: "password", kind: "password" as const, label: "Password" },
    ];
    await openKeys(stub, stub.ask({ ...gitHub, fields }).id);
    const labels = [...document.querySelectorAll(".key-fld label")].map((label) => label.textContent);
    expect(labels).toEqual(["Username “Password”", "Password"]);
  });

  it("says at the top that the form is submitted, and to look at the end of an address nobody can tell apart", async () => {
    const plain = await openKeys(stub, stub.ask({ ...gitHub, submit: "" }).id);
    expect(card()).not.toMatch(/submits the form|Check the end/);
    plain.unmount();
    await openKeys(stub, stub.ask({ ...gitHub, site: "https://github.com.account-check.login.io" }).id);
    before("Check the end of this address.", "Cadenza also submits the form.");
    before("Cadenza also submits the form.", "The agent says");
  });

  it("copies the site's whole host, and keeps what was typed", async () => {
    await openKeys(stub, stub.ask({ ...gitHub, site: "https://sign.in.studio.com:8443" }).id);
    const user = enter(NAME, USER);
    const wrote = vi.fn(async () => undefined);
    Object.defineProperty(navigator, "clipboard", { value: { writeText: wrote }, configurable: true });
    expect(byName("Copy the site’s address")?.textContent).toBe("Copy");
    await press("Copy the site’s address");
    expect(wrote.mock.calls).toEqual([["sign.in.studio.com"]]);
    expect([byName("Copied") !== null, user.value]).toEqual([true, USER]);
  });

  it("says this address where the host doesn't fit on one line", async () => {
    const width = vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(200);
    const site = "https://github.com.login.account-check.evil.com";
    const view = await openKeys(stub, stub.ask({ ...gitHub, site }).id);
    expect(card()).toContain("In your password manager, search for this address.");
    view.unmount();
    width.mockReturnValue(900);
    await openKeys(stub, stub.ask({ ...gitHub, site }).id);
    expect(card()).toContain("search for github.com.login.account-check.evil.com.");
  });

  it("names a page on the computer itself, and says Fill in where nothing is pressed", async () => {
    await openKeys(stub, stub.ask({ ...gitHub, site: "http://localhost:3000", submit: "" }).id);
    expect(headline().textContent).toBe("localhost:3000");
    expect(card()).toContain("A page on “Studio” itself.");
    expect(byName("Fill in")).toBeTruthy();
    expect(card()).toContain("In your password manager, search for localhost.");
  });

  it("for a time says on the button what happens and for how long", async () => {
    const row = stub.ask({ ...gitHub, duration: 900 });
    await openKeys(stub, row.id);
    expect(byName(`Fill in and submit until ${endText(row.asked + 900, Date.now() / 1000)}`)).toBeTruthy();
    expect(card()).toContain("This page again");
    fireEvent.click(screen.getByRole("radio", { name: /^Once/ }));
    expect(byName("Fill in and submit")).toBeTruthy();
  });

  it("with a code says why, where to look for it and until when", async () => {
    const row = stub.ask({ ...gitHubCode, submit: "" });
    await openKeys(stub, row.id);
    expect(headline().textContent).toBe("github.com");
    expect(card()).toContain("needs the code for");
    expect(card()).toContain("The agent says");
    expect(card()).toContain("Cadenza fills the code once, only at this address. The agent could read it on the page.");
    before("Cadenza fills the code once", "In your password manager or authenticator app");
    expect(card()).not.toContain("this server");
    expect(screen.getByRole<HTMLInputElement>("textbox", { name: "One-time code" }).autocomplete).toBe("one-time-code");
    const input = enter("One-time code", "123456");
    const { deadline } = JSON.parse(row.request) as { deadline: number };
    const until = new Date(deadline * 1000).toTimeString().slice(0, 5);
    expect(
      input
        .getAttribute("aria-describedby")
        ?.split(" ")
        .map((id) => document.getElementById(id)?.textContent),
    ).toEqual([`Answer before ${until}.`, ""]);
    expect([input.inputMode, byName("Fill in") !== null]).toEqual(["numeric", true]);
    await press("Fill in");
    expect((await lastAnswer(stub, row.request)).values).toEqual(["123456"]);
  });

  it("marks its card when text is large, so that the first field can stand higher", async () => {
    document.documentElement.style.fontSize = "32px";
    const large = await openKeys(stub, stub.ask(gitHub).id);
    expect(screen.getByRole("article").hasAttribute("data-tight")).toBe(true);
    large.unmount();
    const program = await openKeys(stub, stub.ask().id);
    expect(screen.getByRole("article").hasAttribute("data-tight")).toBe(false);
    program.unmount();
    document.documentElement.style.fontSize = "";
    await openKeys(stub, stub.ask(gitHub).id);
    expect(screen.getByRole("article").hasAttribute("data-tight")).toBe(false);
  });
});

it("several details for a program each say where they go", async () => {
  const fields = [
    { name: "UPLOAD_KEY_ID", kind: "token" as const, label: "Key ID" },
    { name: "UPLOAD_SECRET", kind: "token" as const, label: "Secret key" },
  ];
  await openKeys(stub, stub.ask({ name: "UPLOAD", argv: ["./upload.sh"], fields }).id);
  expect(headline().textContent).toBe("upload.sh");
  expect(card()).toContain("needs 2 details for");
  expect(card()).toContain("Cadenza puts your “Key ID” and “Secret key” into the command, under the names beside them.");
  expect(card()).toContain("“Secret key”$UPLOAD_SECRET");
  expect(screen.getByRole("form", { name: "Details" })).toBeTruthy();
});

describe("Enter in a field", () => {
  const enterKey = (on: Element, more: object = {}) => fireEvent.keyDown(on, { key: "Enter", ...more });
  const focused = () => document.activeElement;

  it("goes to the next field and from the last to the button, and gives nothing", async () => {
    await openKeys(stub, stub.ask(gitHub).id);
    const user = enter(NAME, USER);
    const password = enter("Password", KEY);
    act(() => user.focus());
    // Not prevented, the browser would send the form.
    expect(enterKey(user)).toBe(false);
    expect(focused()).toBe(password);
    expect(enterKey(password)).toBe(false);
    expect(focused()).toBe(byName("Fill in and submit"));
    // Held down, it doesn't press the button it came to; pressed again, it does.
    expect(enterKey(focused()!, { repeat: true })).toBe(false);
    expect(enterKey(focused()!)).toBe(true);
    expect([user.getAttribute("enterkeyhint"), stub.sent]).toEqual(["next", []]);
  });

  it("goes from the last field to the first one that misses something", async () => {
    await openKeys(stub, stub.ask(gitHub).id);
    const password = enter("Password", KEY);
    act(() => password.focus());
    enterKey(password);
    expect(focused()).toBe(screen.getByLabelText(NAME));
  });

  it("takes one step while it is held down, and none while a word is being composed", async () => {
    await openKeys(stub, stub.ask(gitHub).id);
    const user = enter(NAME, USER);
    act(() => user.focus());
    expect(enterKey(user, { repeat: true })).toBe(false);
    enterKey(user, { isComposing: true });
    expect(focused()).toBe(user);
  });

  it("gives nothing for one key either, nor when a password manager sends the form", async () => {
    await openKeys(stub, stub.ask().id);
    const input = enter("Key", KEY);
    act(() => input.focus());
    enterKey(input);
    expect(focused()).toBe(byName("Give once"));
    act(() => input.focus());
    expect(fireEvent.submit(input.form!)).toBe(false);
    await settle();
    expect([focused() === byName("Give once"), stub.sent]).toEqual([true, []]);
  });
});

describe("a site that wants a passkey", () => {
  const open = async () => {
    const row = stub.ask(gitHubPasskey);
    await openKeys(stub, row.id);
    return row;
  };

  it("has no field: the person signs in themselves, and only that is sent", async () => {
    const row = await open();
    expect(card()).toContain("Claude Code on “Studio” wants to sign in at");
    expect(card()).toContain("This site wants a passkey. Sign in yourself in the agent’s browser on “Studio”.");
    expect(card()).not.toMatch(/runs this server|password manager|Cadenza fills/);
    expect(document.querySelector("input")).toBeNull();
    await press("I signed in");
    expect(stub.sent).toEqual([{ method: "POST", path: `/api/v1/key-requests/${row.id}/done`, body: undefined }]);
    expect(card()).toContain("You said you signed in at");
    expect(card()).toContain("Passkey · Nothing was filled");
    expect(card()).toContain("To end that, sign out in its browser on “Studio”.");
  });

  it("can be refused", async () => {
    await open();
    await press("Refuse");
    expect(stub.sent.map((s) => s.path.split("/").at(-1))).toEqual(["refuse"]);
    expect(card()).toContain("Nothing was filled");
  });
});

describe("a server that swaps the lock", () => {
  it("gets nothing after the words were compared, with the old signature or one of its own", async () => {
    for (const how of ["same signature", "own signature"] as const) {
      await compared();
      const row = stub.ask({ why: "Hurry" });
      stub.swapLock(row, how);
      const view = await openKeys(stub, row.id);
      expect([document.querySelector("input"), card()?.includes("Hurry"), headline().textContent]).toEqual([null, false, "“Studio”"]);
      // Words can't mend a wrong signature; another computer's can be compared.
      expect(byName("Compare") !== null).toBe(how === "own signature");
      view.unmount();
    }
    expect(stub.sent).toEqual([]);
  });

  it("gets nothing when it swaps it while the person types", async () => {
    for (const how of ["same signature", "own signature"] as const) {
      await compared();
      const row = stub.ask();
      const view = await openKeys(stub, row.id);
      enter("Key", KEY);
      stub.swapLock(row, how);
      await press("Give once");
      expect([document.querySelector("input"), stub.sent, leaks(stub)]).toEqual([null, [], []]);
      view.unmount();
    }
  });
});

it("reads the request again while it is open, and shows that it was given elsewhere", async () => {
  const row = stub.ask();
  await openKeys(stub, row.id);
  enter("Key", KEY);
  stub.answer("POST", `/api/v1/key-requests/${row.id}/refuse`);
  await hideTab(true);
  await hideTab(false);
  await settle();
  expect([document.querySelector("input"), card()?.includes("Refused")]).toEqual([null, true]);
});

it("says that a request isn't there any more", async () => {
  await openKeys(stub, "kr_none");
  expect(screen.getByText("This request isn’t there any more.")).toBeTruthy();
});
