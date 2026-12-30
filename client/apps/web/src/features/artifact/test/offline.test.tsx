// What a form says when the browser has no connection at all, and what stays in doubt.
import { act, fireEvent, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../../app/test/helpers.tsx";
import { KeyProvider } from "../../../app/keys.tsx";
import ArtifactPage from "../ArtifactPage.tsx";
import { question, threadView } from "./setup.tsx";

const online = vi.spyOn(navigator, "onLine", "get");
afterEach(() => {
  online.mockReturnValue(true);
  localStorage.clear();
});

/** The artifact on a server at an address, with a connection that goes once it is open. */
async function openAt(baseUrl: string) {
  online.mockReturnValue(true);
  const at = (path: string, body: unknown) => ({ [`GET ${baseUrl}${path}`]: () => ({ body }) });
  const { services } = makeServices(
    {
      ...at("/api/v1/threads/t1", threadView("t1", { questions: [question("q_1")] })),
      ...at("/api/v1/version", { server: "0.3.1" }),
      ...at("/api/v1/me", { owner_id: "o_1", csrf: "c" }),
      ...at("/api/v1/events", { events: [], last: 1 }),
      [`POST ${baseUrl}/api/v1/questions/q_1/answer`]: () => {
        throw new TypeError("Failed to fetch");
      },
    },
    { baseUrl },
  );
  renderWith(
    <KeyProvider>
      <ArtifactPage id="t1" />
    </KeyProvider>,
    services,
  );
  const card = await screen.findByRole("region", { name: /^Claude Code asks/ });
  return { services, card };
}
// Two lines: what happened, then what about the words.
const NOTHING = "No connection to the server. Nothing was sent.Your words are kept here.";

it("Send without a connection says that nothing was sent and the words are kept", async () => {
  const { card } = await openAt("https://cadenza.example.com");
  fireEvent.click(await within(card).findByRole("radio", { name: /Retry once/ }));
  online.mockReturnValue(false);
  fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
  await waitFor(() => expect(within(card).getByRole("alert").textContent).toBe(NOTHING));
  expect(
    within(card)
      .getByRole("radio", { name: /Retry once/ })
      .getAttribute("aria-checked"),
  ).toBe("true");
  // The answer still waits for Send, so the line stays when the outage is over.
  online.mockReturnValue(true);
  act(() => void window.dispatchEvent(new Event("online")));
  expect(within(card).getByRole("alert").textContent).toBe(NOTHING);
});

it("Send stays in doubt on a server beside you: it may answer while the browser says offline", async () => {
  const { card } = await openAt("http://192.168.1.20:7380");
  fireEvent.click(await within(card).findByRole("radio", { name: /Retry once/ }));
  online.mockReturnValue(false);
  fireEvent.click(within(card).getByRole("button", { name: /^Send/ }));
  await waitFor(() => expect(within(card).getByRole("alert").textContent).toContain("may have gone through"));
  act(() => void window.dispatchEvent(new Event("online")));
  expect(within(card).getByRole("alert")).toBeTruthy();
});
