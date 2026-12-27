import { beforeEach, describe, expect, it, jest } from "@jest/globals";
import { fireEvent, render, screen, waitFor } from "@testing-library/react-native";
import { screenReaderProblems } from "../../test/a11y";
import { noteMocks } from "../../test/noteMocks";
import { shellOf } from "../../test/shellSources";
import { NotesSection } from "./NotesSection";

type Mocks = typeof import("../../test/noteMocks");
jest.mock("../../native/secureStore", () => jest.requireActual<Mocks>("../../test/noteMocks").secureStoreModule);

const syncNow = jest.fn(async () => undefined);
const shell = shellOf([], { over: { settingsSync: { syncNow } as never } });

describe("Settings → Notes", () => {
  beforeEach(() => noteMocks.reset());

  it("starts new notes as Only you until the person chooses that agents see the title, and remembers it", async () => {
    await render(<NotesSection />, { wrapper: shell.Wrapper });
    expect(await screen.findByRole("radio", { name: /^Only you/ })).toBeChecked();
    await fireEvent.press(screen.getByRole("radio", { name: /^Agents see the title/ }));
    expect(screen.getByRole("radio", { name: /^Agents see the title/ })).toBeChecked();
    expect(noteMocks.flags.get("cadenza.notes.start")).toBe("level");
    // The other devices hear of it now, not at the next start.
    await waitFor(() => expect(syncNow).toHaveBeenCalledTimes(1));
    expect(screenReaderProblems()).toEqual([]);
  });

  it("shows the person at Only you, and the person with an agent at the other choice", async () => {
    const view = await render(<NotesSection />, { wrapper: shell.Wrapper });
    await screen.findByRole("radio", { name: /^Only you/ });
    expect(JSON.stringify(view.toJSON()).match(/M4 21a8|M1\.25 20/g)).toEqual(["M4 21a8", "M1.25 20"]);
  });

  it("keeps new notes on this phone only when switched on", async () => {
    await render(<NotesSection />, { wrapper: shell.Wrapper });
    await fireEvent.press(await screen.findByTestId("notes-on-phone"));
    expect(noteMocks.flags.get("cadenza.notes.onPhone")).toBe("1");
    await fireEvent.press(screen.getByTestId("notes-on-phone"));
    expect(noteMocks.flags.has("cadenza.notes.onPhone")).toBe(false);
  });
});
