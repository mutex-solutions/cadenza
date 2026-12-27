// The note page on the screen, and what a person does and reads there. The test mocks the editor's page and the note files.
import { jest } from "@jest/globals";
import { act, render, screen } from "@testing-library/react-native";
import { NoteScreen, type NotePlace } from "../features/note/NoteScreen";
import { NOTE_PAUSE_MS } from "../lib/notes/timing";
import { notePage } from "./notePage";
import { HOME, type source } from "./noteSource";
import { shellOf } from "./shellSources";

export async function show(at: Parameters<typeof NoteScreen>[0]["at"], place?: NotePlace, client = place?.client) {
  const s = shellOf([HOME], { signedIn: [HOME.id], client });
  const view = await render(<NoteScreen at={at} place={place} />, { wrapper: s.Wrapper });
  return { ...s, ...view };
}

/** The person types and stops. */
export async function type(text: string) {
  await act(async () => notePage.type(text));
  await act(async () => jest.advanceTimersByTimeAsync(NOTE_PAUSE_MS));
}

export const status = () => screen.getByTestId("note-status").props.accessibilityLabel as string;
export const publishes = (s: ReturnType<typeof source>) => s.server.calls.filter((c) => c.path.endsWith("/publish"));
