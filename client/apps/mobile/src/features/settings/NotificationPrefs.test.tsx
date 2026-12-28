import { describe, expect, it } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import type { ReactNode } from "react";
import { act, fireEvent, render, screen, waitFor } from "@testing-library/react-native";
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
  shows: "who",
  private_titles: true,
  quiet: { on: false, start: "22:00", end: "07:00", tz: "UTC" },
};

const OWN_RELAY = { providers: ["relay"], relay_url: "https://push.example.com" };

/** A server that keeps what it is sent. */
function setup(start: NotificationSettings | Error = DEFAULTS, pushConfig: () => unknown = () => OWN_RELAY) {
  let kept = start;
  const { client, call } = fakeClient({
    version: { server: "0.3.3" },
    "push-config": pushConfig,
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
  return { call, shell, wrapper, kept: () => kept, elsewhere: (s: NotificationSettings) => (kept = s) };
}

describe("NotificationPrefs", () => {
  it("shows each kind, who and where and Quiet hours off by default, and the share-request note", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    expect(await screen.findByRole("switch", { name: /^When an agent asks a question/ })).toBeChecked();
    expect(screen.getByRole("radio", { name: /^Who and where/ })).toBeChecked();
    expect(screen.getByRole("switch", { name: "Quiet hours, Off" })).not.toBeChecked();
    expect(screen.getByText("Share requests from people you haven't accepted never notify.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("shows more once chosen, each choice with the words a phone gets", async () => {
    const s = setup();
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await screen.findByText(/^This server's relay/);
    expect(screen.getByRole("radio", { name: "Who and where, for example: Claude Code asks a question. On vm2." })).toBeTruthy();
    await fireEvent.press(screen.getByRole("radio", { name: /^Everything/ }));
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Notifications show everything"));
    expect(s.kept()).toMatchObject({ shows: "everything", private_titles: false });
    expect(screen.getByRole("radio", { name: /^Everything/ })).toBeChecked();
  });

  it("can't show more before it says who can read it on the way", async () => {
    let answer!: (cfg: unknown) => void;
    const s = setup({ ...DEFAULTS, shows: "nothing" }, () => new Promise((r) => (answer = r)));
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    const more = await screen.findByRole("radio", { name: /^Who and where/ });
    expect(more).toBeDisabled();
    expect(screen.queryByText(/relay/)).toBeNull();
    await act(async () => answer(OWN_RELAY));
    expect(screen.getByText("This server's relay and Apple or Google can read what a notification shows.")).toBeTruthy();
    await fireEvent.press(more);
    await waitFor(() => expect(s.kept()).toMatchObject({ shows: "who", private_titles: true }));
  });

  it("names our relay and still works when the server can't say who reads it", async () => {
    const s = setup(DEFAULTS, () => Promise.reject(new PlainError("no answer")));
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await screen.findByText(/^Our relay and Apple or Google can read/);
    await fireEvent.press(screen.getByRole("radio", { name: /^Everything/ }));
    await waitFor(() => expect(s.kept()).toMatchObject({ private_titles: false }));
  });

  it("offers an older server the two choices it knows, and saves private titles there", async () => {
    const { shows: _, ...older } = DEFAULTS;
    const s = setup(older);
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    await screen.findByText(/^This server's relay/);
    expect(screen.getAllByRole("radio")).toHaveLength(2);
    // What that server really sends, not what a newer one starts with.
    expect(screen.getByRole("radio", { name: /^Nothing personal, for example: An agent asks a question/ })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: /^Everything/ }));
    await waitFor(() => expect(s.kept()).toEqual({ ...older, private_titles: false }));
  });

  it("changing one switch keeps what another device changed meanwhile", async () => {
    const s = setup({ ...DEFAULTS, shows: "everything", private_titles: false });
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    const quiet = await screen.findByRole("switch", { name: "Quiet hours, Off" });
    s.elsewhere({ ...DEFAULTS, publish: false });
    await fireEvent.press(quiet);
    await waitFor(() => expect(s.shell.toast).toHaveBeenCalledWith("Quiet hours on: 22:00 to 07:00"));
    expect(s.kept()).toMatchObject({ shows: "who", private_titles: true, publish: false, quiet: { on: true } });
    expect(screen.getByRole("radio", { name: /^Who and where/ })).toBeChecked();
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

  it("saving one quiet time keeps the other one that another device changed meanwhile", async () => {
    const quiet = { ...DEFAULTS.quiet, on: true };
    const s = setup({ ...DEFAULTS, quiet });
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    const end = await screen.findByLabelText("End time");
    s.elsewhere({ ...DEFAULTS, quiet: { ...quiet, start: "23:30" } });
    await fireEvent.changeText(end, "06:15");
    await fireEvent.press(screen.getByRole("button", { name: "Save times" }));
    await waitFor(() => expect(s.kept()).toMatchObject({ quiet: { end: "06:15" } }));
    expect(s.kept()).toMatchObject({ quiet: { start: "23:30" } });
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
    const s = setup(new PlainError("offline"));
    await render(<NotificationPrefs />, { wrapper: s.wrapper });
    expect(await screen.findByText(/Offline/)).toBeTruthy();
    expect(screen.queryByRole("switch")).toBeNull();
  });
});
