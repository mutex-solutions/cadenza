import { useState } from "react";
import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { Platform, TextInput } from "react-native";
import { fireEvent, render, screen } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { KeyFields, type CardField } from "./KeyFields";

const field = (kind: CardField["kind"], label: string, more: Partial<CardField> = {}): CardField => ({ kind, label, typed: "", ...more });

it.each([
  ["username", "username", "yes", undefined],
  ["password", "current-password", "yes", true],
  ["otp", "one-time-code", "yes", undefined],
  ["token", "off", "no", true],
  ["other", "off", "no", true],
] as const)(
  "a password manager is told what a field of the kind %s is for, by autoComplete alone",
  async (kind, auto, autofill, hidden) => {
    await render(<KeyFields fields={[field(kind, "Label")]} onType={() => undefined} />);
    const { props } = screen.getByLabelText("Label");
    expect([props.autoComplete, props.importantForAutofill, props.secureTextEntry]).toEqual([auto, autofill, hidden]);
    // React Native wants one of the two, never both.
    expect(props.textContentType).toBeUndefined();
  },
);

const KINDS = ["username", "password", "otp", "token", "other"] as const;

it("no kind of field is a plain one, which an Android keyboard learns from", async () => {
  const before = Platform.OS;
  Platform.OS = "android";
  try {
    await render(<KeyFields fields={KINDS.map((kind) => field(kind, kind))} onType={() => undefined} />);
    for (const kind of KINDS) {
      const { secureTextEntry, keyboardType, inputMode } = screen.getByLabelText(kind).props;
      expect([kind, !!secureTextEntry || keyboardType === "visible-password", inputMode]).toEqual([kind, true, undefined]);
    }
  } finally {
    Platform.OS = before;
  }
});

it("offers nothing that was typed to a password manager to keep", async () => {
  await render(<KeyFields fields={KINDS.map((kind) => field(kind, kind, { typed: "001234" }))} onType={() => undefined} />);
  for (const kind of KINDS) expect(screen.getByLabelText(kind).props).toMatchObject({ autoComplete: "off", importantForAutofill: "no" });
});

it.each([
  ["two", ["username", "password"]],
  ["three", ["username", "password", "otp"]],
] as const)("of %s fields one that is typed in changes itself alone, and emptied it is as before", async (_many, kinds) => {
  const typed = jest.fn();
  const draw = (first: string) => (
    <KeyFields fields={kinds.map((kind, i) => field(kind, kind, { typed: i ? "" : first }))} onType={typed} />
  );
  const { rerender } = await render(draw(""));
  const told = () => kinds.map((kind) => screen.getByLabelText(kind).props).map((p) => [p.value, p.autoComplete, p.importantForAutofill]);
  const before = told();
  await fireEvent.changeText(screen.getByLabelText("username"), "mai");
  expect(typed.mock.calls).toEqual([[0, "mai"]]);
  await rerender(draw("mai"));
  expect(told()).toEqual([["mai", "off", "no"], ...before.slice(1)]);
  await rerender(draw(""));
  expect(told()).toEqual(before);
});

it("no keyboard learns, corrects or changes what is typed", async () => {
  await render(<KeyFields fields={[field("username", "User"), field("token", "Key")]} onType={() => undefined} />);
  for (const label of ["User", "Key"])
    expect(screen.getByLabelText(label).props).toMatchObject({ autoCorrect: false, spellCheck: false, autoCapitalize: "none" });
  // Google's keyboard kept what was typed in a plain field, for all the three above. A hidden one it leaves alone.
  expect(screen.getByLabelText("User").props.keyboardType).toBe("visible-password");
});

it("each field tells its own place, and keeps zeros and spaces", async () => {
  const typed = jest.fn();
  function Two() {
    const [values, setValues] = useState(["", ""]);
    return (
      <KeyFields
        fields={[field("username", "Username", { typed: values[0] }), field("password", "Password", { typed: values[1] })]}
        onType={(i, text) => (typed(i, text), setValues((v) => v.map((old, at) => (at === i ? text : old))))}
      />
    );
  }
  await render(<Two />);
  await fireEvent.changeText(screen.getByLabelText("Password"), " 007 ");
  await fireEvent.changeText(screen.getByLabelText("Username"), "mai");
  expect(typed.mock.calls).toEqual([
    [1, " 007 "],
    [0, "mai"],
  ]);
  expect(screen.getByLabelText("Password").props.value).toBe(" 007 ");
  expect(screen.getByLabelText("Username").props.value).toBe("mai");
});

it("says what is wrong with a field, names its variable, and a screen reader can use it", async () => {
  await render(
    <KeyFields
      fields={[field("password", "Password", { into: "PGPASSWORD", typed: "abc", error: "Too short." })]}
      onType={() => undefined}
    />,
  );
  expect(screen.getByText("$PGPASSWORD")).toBeTruthy();
  expect(screen.getByText("Too short.")).toBeTruthy();
  expect(screen.getByDisplayValue("abc").props).toMatchObject({
    accessibilityLabel: "Password, $PGPASSWORD",
    accessibilityHint: "Too short.",
  });
  expect(screenReaderProblems()).toEqual([]);
});

describe("the keyboard's own button", () => {
  const submit = (label: string) => fireEvent(screen.getByLabelText(label), "submitEditing", { nativeEvent: { text: "" } });
  // The tests' phone has one stand-in for the methods of every field.
  type Field = { props: { accessibilityLabel: string } };
  const { focus, blur } = (TextInput as unknown as { prototype: Record<"focus" | "blur", jest.Mock<(this: Field) => void>> }).prototype;
  const of = (method: typeof focus) => method.mock.contexts.map((field) => field.props.accessibilityLabel);
  beforeEach(() => [focus, blur].forEach((method) => method.mockClear()));

  async function three(typed: readonly string[], more: Partial<CardField> = {}) {
    const onLast = jest.fn();
    const labels = ["User", "Password", "Other"];
    const fields = labels.map((label, i) => field("other", label, { typed: typed[i], ...(i === 0 && more) }));
    await render(<KeyFields fields={fields} onType={() => undefined} onLast={onLast} />);
    // It says "next" in every field, and the keyboard stays until there is nothing left to type.
    for (const label of labels)
      expect(screen.getByLabelText(label).props).toMatchObject({ returnKeyType: "next", submitBehavior: "submit" });
    return onLast;
  }

  it("goes to the next field, and from the last one away from the fields", async () => {
    const onLast = await three(["mai", "a password", "123456"]);
    await submit("User");
    expect([of(focus), of(blur), onLast.mock.calls.length]).toEqual([["Password"], [], 0]);
    await submit("Other");
    expect([of(focus), of(blur), onLast.mock.calls.length]).toEqual([["Password"], ["Other"], 1]);
  });

  it.each([
    ["is empty", ["", "a password", "123456"], {}],
    ["has something wrong", ["ab", "a password", "123456"], { error: "Too short." }],
  ])("goes from the last field to the first that %s", async (_what, typed, more) => {
    const onLast = await three(typed, more);
    await submit("Other");
    expect([of(focus), of(blur), onLast.mock.calls.length]).toEqual([["User"], [], 0]);
  });
});

it("says what to know about a field under it", async () => {
  await render(<KeyFields fields={[field("otp", "One-time code", { hint: "Answer before 14:38." })]} onType={() => undefined} />);
  expect(screen.getByText("Answer before 14:38.")).toBeTruthy();
  expect(screen.getByLabelText("One-time code").props.accessibilityHint).toBe("Answer before 14:38.");
});
