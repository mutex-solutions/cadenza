import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { AppState } from "react-native";
import { sharpChoice } from "@cadenza/app-state";
import { ApiError, PlainError } from "@cadenza/app-transport";
import { shellOf } from "../../test/shellSources";
import { screenReaderProblems } from "../../test/a11y";
import { fakeClient, InSource } from "../../test/source";
import { PicturesSection } from "./PicturesSection";

async function show(answers: Record<string, unknown>) {
  const { client, call } = fakeClient(answers);
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <PicturesSection title="Pictures · Work" />
      </InSource>
    </Wrapper>,
  );
  return { call, client, shell };
}

describe("PicturesSection", () => {
  it("shows the account's choice and saves another", async () => {
    const { call, shell } = await show({ pictures: { keep_sharp: false }, "pictures-set": { keep_sharp: true } });
    expect(await screen.findByRole("tab", { name: "Smaller files", selected: true })).toBeTruthy();
    expect(screen.getByText("Pictures · Work")).toBeTruthy();
    await fireEvent.press(screen.getByRole("tab", { name: "Keep sharp" }));
    expect(call).toHaveBeenCalledWith("pictures-set", { body: { keep_sharp: true } });
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("Keep sharp");
    expect(screen.getByText(/stay as sharp as they are/)).toBeTruthy();
    expect(shell.toast).toHaveBeenCalledWith("New PNG pictures stay sharp");
    expect(screenReaderProblems()).toEqual([]);
  });

  it("holds for an upload that can't ask, over what the last upload heard", async () => {
    const answers: Record<string, unknown> = { pictures: { keep_sharp: false }, "pictures-set": { keep_sharp: true } };
    const { client } = await show(answers);
    expect(await sharpChoice(client)()).toBe(false);
    await fireEvent.press(await screen.findByRole("tab", { name: "Keep sharp" }));
    answers.pictures = new PlainError("offline");
    expect(await sharpChoice(client)()).toBe(true);
  });

  it("takes one choice at a time, so it shows what the server kept last", async () => {
    let release = () => {};
    const first = new Promise<void>((done) => (release = done));
    let kept = false;
    const save = (o: unknown) => {
      const { keep_sharp } = (o as { body: { keep_sharp: boolean } }).body;
      kept = keep_sharp;
      return keep_sharp ? first.then(() => ({ keep_sharp })) : { keep_sharp };
    };
    await show({ pictures: { keep_sharp: false }, "pictures-set": save });
    await fireEvent.press(await screen.findByRole("tab", { name: "Keep sharp" }));
    await fireEvent.press(screen.getByRole("tab", { name: "Smaller files" }));
    await act(async () => {
      release();
      await first;
    });
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent(kept ? "Keep sharp" : "Smaller files");
    await fireEvent.press(screen.getByRole("tab", { name: "Smaller files" }));
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("Smaller files");
    expect(kept).toBe(false);
  });

  it("shows a choice made elsewhere when the app is back in front", async () => {
    const listen = jest.mocked(AppState.addEventListener); // jest-expo's stand-in
    listen.mockClear();
    const answers: Record<string, unknown> = { pictures: { keep_sharp: false } };
    await show(answers);
    await screen.findByRole("tab", { name: "Smaller files", selected: true });
    answers.pictures = { keep_sharp: true };
    await act(async () => listen.mock.calls.forEach(([, back]) => back("active")));
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("Keep sharp");
  });

  it("goes back to the old choice when saving fails", async () => {
    await show({ pictures: { keep_sharp: true }, "pictures-set": new PlainError("not saved") });
    await fireEvent.press(await screen.findByRole("tab", { name: "Smaller files" }));
    expect(await screen.findByText("Not saved.")).toBeTruthy();
    expect(screen.getByRole("tab", { selected: true })).toHaveTextContent("Keep sharp");
  });

  it("shows nothing on a server from before the choice", async () => {
    const { call } = await show({ pictures: new ApiError("not_found", "no such API call", 404) });
    await waitFor(() => expect(call).toHaveBeenCalledWith("pictures"));
    expect(screen.queryByText(/Pictures/)).toBeNull();
    expect(screen.queryByText(/no such API call/i)).toBeNull();
  });

  it("says so when the choice can't be read", async () => {
    await show({ pictures: new PlainError("the server is busy") });
    expect(await screen.findByText("The server is busy.")).toBeTruthy();
  });
});
