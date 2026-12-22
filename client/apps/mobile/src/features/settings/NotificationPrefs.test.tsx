import { describe, expect, it } from "@jest/globals";
import type { ReactNode } from "react";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import type { NotificationSettings } from "@cadenza/app-transport/api";
import { aSource, shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { NotificationPrefs } from "./NotificationPrefs";
import { screenReaderProblems } from "../../test/a11y";

const DEFAULTS: NotificationSettings = {
  question: true,
  review: true,
  request: true,
  publish: true,
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

/** A server that keeps what it is sent. */
function setup(start: NotificationSettings | Error = DEFAULTS) {
  let kept = start;
  const { client, call } = fakeClient({
    "notification-settings": () => {
      if (kept instanceof Error) throw kept;
      return kept;
    },
    "notification-settings-set": (o: unknown) => (kept = (o as { body: NotificationSettings }).body),
  });
  const { shell, Wrapper } = shellOf([aSource("http://cz.local")]);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <Wrapper>
      <InSource client={client}>{children}</InSource>
    </Wrapper>
  );
  return { call, shell, wrapper, kept: () => kept };
}

describe("NotificationPrefs", () => {
  it("shows each kind, Private titles on and Quiet hours off by default, and the share-request note", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    expect(await screen.findByRole("switch", { name: /^When an agent asks a question/ })).toBeChecked();
    expect(screen.getByRole("switch", { name: /^Private titles/ })).toBeChecked();
    expect(screen.getByRole("switch", { name: "Quiet hours, Off" })).not.toBeChecked();
    expect(screen.getByText("Share requests from people you haven't accepted never notify.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("turns Private titles off and says titles now show", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await fireEvent.press(await screen.findByRole("switch", { name: /^Private titles/ }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Titles show on the lock screen"));
    expect(s.kept()).toMatchObject({ private_titles: false });
    expect(screen.getByRole("switch", { name: /^Private titles/ })).not.toBeChecked();
    expect(screen.getByText("Titles show on the lock screen: the agent's short title, never its work.")).toBeTruthy();
  });

  it("checks and saves both quiet times", async () => {
    const s = setup({ ...DEFAULTS, quiet: { ...DEFAULTS.quiet, on: true } });
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    const start = await screen.findByLabelText("Start time");
    await fireEvent.changeText(start, "25:00");
    expect(screen.getByRole("button", { name: "Save times" })).toBeDisabled();
    await fireEvent.changeText(start, "21:15");
    await fireEvent.changeText(screen.getByLabelText("End time"), "09:00");
    await fireEvent.press(screen.getByRole("button", { name: "Save times" }));
    expect(s.kept()).toMatchObject({ quiet: { start: "21:15", end: "09:00", on: true } });
  });

  it("turns Quiet hours on, 22:00 to 07:00 with a summary", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await fireEvent.press(await screen.findByRole("switch", { name: "Quiet hours, Off" }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Quiet hours on: 22:00 to 07:00"));
    expect(screen.getByRole("switch", { name: "Quiet hours, 22:00 to 07:00. You get one summary when they end." })).toBeChecked();
  });

  it("turns one kind off", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await fireEvent.press(await screen.findByRole("switch", { name: "When an agent publishes something" }));
    await waitFor(() => expect(s.kept()).toMatchObject({ publish: false }));
  });

  it("says why when the settings can't load", async () => {
    const s = setup(new Error("offline"));
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    expect(await screen.findByText(/Offline/)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
