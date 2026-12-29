import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react-native";
import * as Clipboard from "expo-clipboard";
import { screenReaderProblems } from "../../test/a11y";
import { textAt } from "../../test/textSize";
import { held, LINK, openShare as open, press, SENT, SHARING, tab } from "../../test/share";

jest.mock("expo-clipboard", () => ({ setStringAsync: jest.fn(async () => true) }));
jest.mock("../../native/secureStore", () => ({
  secureStore: { getItemAsync: jest.fn(async () => null), setItemAsync: jest.fn(async () => undefined) },
}));
beforeEach(() => void jest.mocked(Clipboard.setStringAsync).mockClear());

const DAY = 86_400_000;
const full = { mode: "public", sharing: SHARING };
const bodies = (calls: unknown[]) => calls.map((o) => (o as { body: Record<string, unknown> }).body);
const who = async (w: Parameters<typeof open>[0] = full) => {
  const s = await open(w);
  await fireEvent.press(await screen.findByTestId("share-who-row"));
  return s;
};

describe("Who can see it", () => {
  it("lists you, who is in and who is invited, and leads to the copies and back", async () => {
    await who({ ...full, copies: [SENT] });
    expect(screen.getByRole("header", { name: "Who can see it" })).toBeTruthy();
    expect(screen.getByText("You")).toBeTruthy();
    expect(screen.getByText(/^@hoa · joined via “Customer” · /)).toBeTruthy();
    expect(screen.getByText(/^Invited (today|yesterday) /)).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await press("who-copies");
    expect(screen.getByRole("header", { name: "Copies sent" })).toBeTruthy();
    await press("sheet-back");
    expect(screen.getByRole("header", { name: "Who can see it" })).toBeTruthy();
    await press("sheet-back");
    expect(screen.getByRole("tab", { name: "Share" })).toBeTruthy();
  });

  it("lists a copy sent while Share is open", async () => {
    const s = await open(full);
    await screen.findByTestId("share-who-row");
    s.state.copies = [SENT];
    await s.changed();
    await press("share-who-row");
    expect(screen.getByTestId("who-copies")).toBeTruthy();
  });

  it("leads to the agents that can read it, where the sheet knows the way", async () => {
    const onAgents = jest.fn();
    await who({ ...full, onAgents });
    await press("who-agents");
    expect(onAgents).toHaveBeenCalled();
    await screen.unmount();
    await who();
    expect(screen.queryByTestId("who-agents")).toBeNull();
  });

  it("cuts a long name and a long line in the list, and the line not with large text", async () => {
    const lines = async (scale: number) => {
      textAt(scale);
      await who();
      const cut = [screen.getByText("Hoa"), screen.getByText(/^@hoa · /)].map((t) => t.props.numberOfLines);
      await screen.unmount();
      return cut;
    };
    expect(await lines(2)).toEqual([1, undefined]);
    expect(await lines(1)).toEqual([1, 2]);
  });

  // On a 2x Android screen a word that may break was cut: "Can view" read "Can".
  it("keeps a role on one line", async () => {
    await who();
    const roles = screen.getAllByText(/^(Owner|Can view|Can edit)$/);
    expect(roles.map((r) => r.props.numberOfLines)).toEqual([1, 1, 1, 1]);
  });

  it("changes what somebody may do", async () => {
    const s = await who();
    await press("who-p2");
    expect(screen.getByTestId("role-view").props.accessibilityState.checked).toBe(true);
    await press("role-edit");
    await waitFor(() => expect(s.calls("share-person-set")).toEqual([{ params: { id: "t1", person: "p2" }, body: { role: "edit" } }]));
    await waitFor(() => expect(screen.getByTestId("role-edit").props.accessibilityState.checked).toBe(true));
    await press("role-edit");
    expect(s.calls("share-person-set")).toHaveLength(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("removes somebody after asking, and leaves a link for several as it is", async () => {
    const s = await who();
    await press("who-p2");
    await press("person-remove");
    expect(screen.getByRole("header", { name: "Remove Hoa?" })).toBeTruthy();
    expect(screen.getByText(/^They'll lose access and can't rejoin by link\. They may have kept what they saw\.$/)).toBeTruthy();
    expect(screen.getByTestId("person-renew").props.accessibilityState.checked).toBe(false);
    expect(s.calls("share-person-set")).toEqual([]);
    await press("person-yes");
    await waitFor(() => expect(s.calls("share-person-set")).toEqual([{ params: { id: "t1", person: "p2" }, body: { removed: true } }]));
    expect(await screen.findByRole("header", { name: "Who can see it" })).toBeTruthy();
    await waitFor(() => expect(screen.queryByTestId("who-p2")).toBeNull());
  });

  it("resets a one-person link in the same step, and copies it", async () => {
    const used = { ...LINK, one_person: true, state: "used" };
    const s = await who({ mode: "public", sharing: { ...SHARING, links: [used] } });
    await press("who-p2");
    await press("person-remove");
    expect(screen.getByText("The old link stops working. The new one is for one person.")).toBeTruthy();
    expect(screen.getByTestId("person-renew").props.accessibilityState.checked).toBe(true);
    await press("person-yes");
    await waitFor(() => expect(bodies(s.calls("share-person-set"))).toEqual([{ removed: true, renew_link: true }]));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/renewed"));
  });

  it("takes an invitation by email back by its link", async () => {
    const s = await who();
    await press("who-sl9");
    expect(screen.getByText("Revoke invitation")).toBeTruthy();
    // A title has no room for an address: the page says it.
    expect(screen.getByRole("header", { name: "Invite" })).toBeTruthy();
    expect(screen.getByText(/^thu@example\.com · Invited (today|yesterday) /)).toBeTruthy();
    await press("person-remove");
    expect(screen.getByRole("header", { name: "Revoke invitation?" })).toBeTruthy();
    expect(screen.getByText("thu@example.com won't be able to accept it.")).toBeTruthy();
    expect(screen.queryByTestId("person-renew")).toBeNull();
    await press("person-yes");
    await waitFor(() => expect(s.calls("share-person-set")).toEqual([{ params: { id: "t1", person: "sl9" }, body: { removed: true } }]));
  });

  it("leaves the page of somebody who is gone meanwhile", async () => {
    const s = await who();
    await press("who-p2");
    s.state.sharing = { ...s.state.sharing, people: [] };
    await act(async () => s.sharingChanged());
    expect(await screen.findByRole("header", { name: "Who can see it" })).toBeTruthy();
  });
});

describe("the links", () => {
  const links = async (w = full) => {
    const s = await who(w);
    await press("who-links");
    return s;
  };

  it("lists those that let people in first, and copies one from its row", async () => {
    await links({ mode: "public", sharing: { ...SHARING, links: [{ ...LINK, id: "sl2", name: "Partners", state: "off" }, LINK] } });
    expect(screen.getByText("can view · Hoa joined · expires in 6 days")).toBeTruthy();
    expect(screen.getByText("Off")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
    await fireEvent.press(screen.getByRole("button", { name: "Copy: Customer" }));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/sl1-now"));
    expect(screen.queryByRole("button", { name: "Copy: Partners" })).toBeNull();
  });

  it("switches a link off without showing the reset warning in the row", async () => {
    const s = await links();
    await press("link-sl1");
    expect(screen.getByRole("header", { name: "Link “Customer”" })).toBeTruthy();
    expect(await screen.findByText("cadenza.test/l/sl1-now")).toBeTruthy();
    expect(screen.queryByText(/won't be removed/)).toBeNull();
    expect(within(screen.getByTestId("came-p2")).getByText("Can view")).toHaveProp("numberOfLines", 1);
    await press("link-switch");
    await waitFor(() => expect(bodies(s.calls("share-link-set"))).toEqual([{ on: false }]));
    expect(await screen.findByText("The same link works again when you turn it on.")).toBeTruthy();
    expect(screenReaderProblems()).toEqual([]);
  });

  it("changes only what was changed", async () => {
    const s = await links();
    await press("link-sl1");
    await press("link-change");
    expect(screen.queryByTestId("share-role")).toBeNull();
    await press("link-save");
    expect(s.calls("share-link-set")).toEqual([]);
    await press("link-change");
    await tab("Never");
    await press("link-save");
    await waitFor(() => expect(bodies(s.calls("share-link-set"))).toEqual([{ ends_at: 0, ends_in_days: 0 }]));
    expect(await screen.findByText("never expires · anyone with the link")).toBeTruthy();
  });

  it("keeps a name given on another device when only the end is changed here", async () => {
    const s = await links();
    await press("link-sl1");
    await press("link-change");
    s.state.sharing = { ...s.state.sharing, links: [{ ...LINK, name: "Partners" }] };
    await act(async () => s.sharingChanged());
    await tab("Never");
    await press("link-save");
    await waitFor(() => expect(bodies(s.calls("share-link-set"))).toEqual([{ ends_at: 0, ends_in_days: 0 }]));
  });

  it("copies the current link, never the one it had before another device renewed it", async () => {
    let answer: unknown = { ...LINK, address: "https://cadenza.test/l/first" };
    const s = await links({ ...full, over: { "share-link-address": () => answer } } as typeof full);
    await press("link-sl1");
    await screen.findByText("cadenza.test/l/first");
    const later = held<unknown>();
    answer = later.promise;
    await act(async () => s.sharingChanged());
    await press("link-copy");
    expect(Clipboard.setStringAsync).not.toHaveBeenCalled();
    await act(async () => later.resolve({ ...LINK, address: "https://cadenza.test/l/second" }));
    await press("link-copy");
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/second"));
  });

  it("resets a link only after asking, and copies it", async () => {
    const s = await links();
    await press("link-sl1");
    await press("link-renew");
    expect(screen.getByText(/^The old link stops working\. Hoa won't be removed\.$/)).toBeTruthy();
    expect(s.calls("share-link-renew")).toEqual([]);
    await press("link-yes");
    await waitFor(() => expect(bodies(s.calls("share-link-renew"))).toEqual([{ address: "https://cadenza.test/l/sl1-now" }]));
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/new"));
    expect(await screen.findByRole("header", { name: "Link “Customer”" })).toBeTruthy();
  });

  it("deletes a link after asking, and is back at the list", async () => {
    const s = await links();
    await press("link-sl1");
    await press("link-delete");
    expect(screen.getByText("The link stops working for good. Hoa won't be removed.")).toBeTruthy();
    // The name may be too long for a title, and nobody should delete the wrong one.
    expect(screen.getByRole("header", { name: "Delete this link?" })).toBeTruthy();
    expect(screen.getByText("Customer").props.numberOfLines).toBeUndefined();
    await press("link-yes");
    await waitFor(() => expect(s.calls("share-link-delete")).toHaveLength(1));
    expect(await screen.findByRole("header", { name: "Links" })).toBeTruthy();
    await waitFor(() => expect(screen.queryByTestId("link-sl1")).toBeNull());
  });

  it("makes another one with a name and opens it", async () => {
    const s = await links();
    await press("link-new");
    await fireEvent.changeText(screen.getByTestId("share-link-name"), "Partners");
    await tab("1 day");
    const before = Date.now();
    await press("link-make");
    await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledWith("https://cadenza.test/l/made"));
    const [body] = bodies(s.calls("share-link-create")) as [{ name: string; ends_at: number }];
    expect(body.name).toBe("Partners");
    expect(body.ends_at).toBeGreaterThanOrEqual(before + DAY);
    expect(await screen.findByRole("header", { name: "Link “Partners”" })).toBeTruthy();
    await press("sheet-back");
    expect(screen.getByRole("header", { name: "Links" })).toBeTruthy();
  });

  it("shows no URL and no switch on a used link", async () => {
    const s = await links({ mode: "public", sharing: { ...SHARING, links: [{ ...LINK, one_person: true, state: "used" }] } });
    await press("link-sl1");
    expect(screen.getByText("one person")).toBeTruthy();
    expect(screen.getByText("Reset the link to let one more person join.")).toBeTruthy();
    expect(screen.queryByTestId("link-copy")).toBeNull();
    expect(screen.queryByTestId("link-switch")).toBeNull();
    expect(s.calls("share-link-address")).toEqual([]);
  });

  it("can't be copied before the link loads", async () => {
    const answer = held<unknown>();
    await links({ ...full, over: { "share-link-address": () => answer.promise } } as typeof full);
    await press("link-sl1");
    await press("link-copy");
    expect(Clipboard.setStringAsync).not.toHaveBeenCalled();
    await act(async () => answer.resolve({ ...LINK, address: "https://cadenza.test/l/late" }));
    expect(screen.getByText("cadenza.test/l/late")).toBeTruthy();
  });
});

it("keeps the confirmed role while the next read is pending", async () => {
  const next = held<unknown>();
  let changed = false;
  const s = await who({
    ...full,
    over: {
      sharing: () => (changed ? next.promise : SHARING),
      "share-person-set": () => {
        changed = true;
        return { with: { ...SHARING.people[1], role: "edit" } };
      },
    },
  });
  await press("who-p2");
  await press("role-edit");
  await waitFor(() => expect(s.calls("sharing").length).toBeGreaterThan(1));
  await press("role-view");
  expect(s.calls("share-person-set")).toHaveLength(2);
});

it("keeps the made link when the clipboard fails", async () => {
  const s = await who();
  await press("who-links");
  await press("link-new");
  jest.mocked(Clipboard.setStringAsync).mockRejectedValueOnce(new Error("Clipboard unavailable"));
  await press("link-make");
  await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalled());
  expect(screen.queryAllByTestId("link-make")).toHaveLength(0);
  await press("link-copy");
  await waitFor(() => expect(Clipboard.setStringAsync).toHaveBeenCalledTimes(2));
  expect(s.calls("share-link-create")).toHaveLength(1);
});

it("keeps the first link waiting for the check from Links too", async () => {
  const look = held<unknown>();
  const s = await who({ mode: "public", sharing: {}, copies: [SENT], over: { "first-share": () => look.promise } });
  await press("who-links");
  await press("link-new");
  await press("link-make");
  await act(async () => look.resolve({ versions: 1, files: 0, comments: 0, pages: 0, check: { state: "clean" } }));
  expect(s.calls("share-link-create")).toHaveLength(0);
});

it("offers no new link for a closed artifact in Links", async () => {
  await who({ ...full, sharing: { ...SHARING, taken_down: true } });
  await press("who-links");
  expect(screen.queryAllByTestId("link-new")).toHaveLength(0);
});

it("checks the open link again at Copy in its details", async () => {
  let state = "open";
  await who({ ...full, over: { "share-link-address": () => ({ ...LINK, state, address: "https://cadenza.test/l/old" }) } });
  await press("who-links");
  await press("link-sl1");
  await screen.findByText("cadenza.test/l/old");
  state = "off";
  await press("link-copy");
  await screen.findByTestId("link-error");
  expect(Clipboard.setStringAsync).not.toHaveBeenCalled();
});

it("offers no new link through sent copies on a local server", async () => {
  await open({ mode: "local", sharing: {}, copies: [SENT] });
  await tab("Share");
  await fireEvent.press(await screen.findByTestId("share-who-row"));
  await press("who-links");
  expect(screen.queryAllByTestId("link-new")).toHaveLength(0);
});
