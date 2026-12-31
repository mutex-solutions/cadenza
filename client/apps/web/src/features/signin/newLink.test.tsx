/** A second link pasted into a tab that has one open: only what follows # changes, and the browser loads nothing by itself. */
import { act, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { makeServices, renderWith } from "../../app/test/helpers.tsx";
import { EmailLinkPage } from "./EmailLinkPage.tsx";
import { VerifyEmailPage } from "./VerifyEmailPage.tsx";

afterEach(() => {
  vi.restoreAllMocks();
  history.replaceState(null, "", "/");
  sessionStorage.clear();
});

const reloads = () => vi.spyOn(location, "reload").mockImplementation(() => undefined);
/** What a browser does with an address that differs only after #. */
const paste = (hash: string) =>
  act(() => {
    history.pushState(null, "", location.pathname + hash);
    window.dispatchEvent(new Event("hashchange"));
  });

async function joinPage() {
  history.replaceState(null, "", "/signin/email#token=cz_join_one");
  const { services } = makeServices({ "GET /api/v1/version": () => ({ body: { mode: "public" } }) });
  const page = renderWith(<EmailLinkPage onDone={vi.fn()} />, services);
  const name = await screen.findByLabelText<HTMLInputElement>("Your name");
  fireEvent.change(name, { target: { value: "Bo" } });
  return { page, name };
}

it.each(["#token=cz_join_two", "#token=code&invite=cz_in_x"])("a new link loads the join page anew: %s", async (hash) => {
  const reload = reloads();
  const { page } = await joinPage();
  expect(reload).not.toHaveBeenCalled();
  paste(hash);
  expect(reload).toHaveBeenCalledTimes(1);
  expect(location.hash).toBe(hash);
  page.unmount();
  paste("#token=cz_join_three");
  expect(reload).toHaveBeenCalledTimes(1);
});

it("the same invite link again leaves the address and keeps the name typed", async () => {
  const reload = reloads();
  const { name } = await joinPage();
  paste("#token=cz_join_one");
  expect(location.hash).toBe("");
  expect(name.value).toBe("Bo");
  expect(reload).not.toHaveBeenCalled();
});

it("a jump inside the page loads nothing", async () => {
  const reload = reloads();
  const { name } = await joinPage();
  for (const hash of ["#main", "", "#token="]) paste(hash);
  expect(name.value).toBe("Bo");
  expect(reload).not.toHaveBeenCalled();
});

it("a new link loads the page that verifies an address anew, the same one does not", async () => {
  const reload = reloads();
  history.replaceState(null, "", "/account/verify-email#token=tok1");
  const { services } = makeServices({ "POST /api/v1/auth/email/verify": () => ({ body: {} }) });
  renderWith(<VerifyEmailPage />, services);
  await screen.findByRole("heading", { name: "Email verified" });
  paste("#token=tok1");
  expect(location.hash).toBe("");
  expect(reload).not.toHaveBeenCalled();
  paste("#token=tok2");
  expect(reload).toHaveBeenCalledTimes(1);
});
