import { describe, expect, it, jest } from "@jest/globals";
import { PlainError } from "@cadenza/app-transport";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { AccessSection } from "./AccessSection";
import { screenReaderProblems } from "../../test/a11y";

async function show(access: { level: number; agents_edit?: string } | Error) {
  const { client, call } = fakeClient({
    access,
    "access-level": ({ body }: { body: { level: number } }) => body,
    "access-agents-edit": ({ body }: { body: { agents_edit: string } }) => ({ level: 2, ...body }),
  });
  const { Wrapper, shell } = shellOf([]);
  await render(
    <Wrapper>
      <InSource client={client}>
        <AccessSection title="Access" />
      </InSource>
    </Wrapper>,
  );
  return { call, toast: jest.mocked(shell.toast) };
}

describe("AccessSection", () => {
  it("checks the server's level, changes it and restores it from the toast", async () => {
    const { call, toast } = await show({ level: 3 });
    expect(await screen.findAllByRole("radio")).toHaveLength(4);
    expect(screen.getByRole("radio", { checked: true })).toHaveTextContent(/^3\. All agents' work/);

    await fireEvent.press(screen.getByRole("radio", { name: /^1\. Own work/ }));
    expect(call).toHaveBeenCalledWith("access-level", { body: { level: 1 } });
    expect(screen.getByRole("radio", { checked: true })).toHaveTextContent(/^1\. Own work/);
    expect(toast).toHaveBeenCalledWith("Agents read without asking: Own work", expect.any(Function));

    const undo = toast.mock.calls[0]?.[1] as () => void;
    await act(undo);
    expect(call).toHaveBeenLastCalledWith("access-level", { body: { level: 3 } });
    expect(screen.getByRole("radio", { checked: true })).toHaveTextContent(/^3\. All agents' work/);
    expect(toast).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("chooses whether agents edit each other's work, and restores it from the toast", async () => {
    const { call, toast } = await show({ level: 2, agents_edit: "own" });
    expect(await screen.findAllByRole("radio")).toHaveLength(6);
    expect(screen.getByText("Agents can edit")).toBeTruthy();
    const checked = () => screen.getAllByRole("radio", { checked: true }).map((r) => r.props.accessibilityLabel ?? "");
    expect(screen.getByRole("radio", { name: /^Only their own work/ })).toBeChecked();

    await fireEvent.press(screen.getByRole("radio", { name: /^Each other's work too/ }));
    expect(call).toHaveBeenCalledWith("access-agents-edit", { body: { agents_edit: "each_other" } });
    expect(screen.getByRole("radio", { name: /^Each other's work too/ })).toBeChecked();
    expect(checked()).toHaveLength(2);
    expect(toast).toHaveBeenCalledWith("Agents edit each other's work too", expect.any(Function));

    await act(toast.mock.calls[0]?.[1] as () => void);
    expect(call).toHaveBeenLastCalledWith("access-agents-edit", { body: { agents_edit: "own" } });
    expect(screen.getByRole("radio", { name: /^Only their own work/ })).toBeChecked();
    expect(toast).toHaveBeenCalledTimes(1);
    expect(screenReaderProblems()).toEqual([]);
  });

  it("leaves the choice out on a server that doesn't know it", async () => {
    await show({ level: 2 });
    expect(await screen.findAllByRole("radio")).toHaveLength(4);
    expect(screen.queryByText("Agents can edit")).toBeNull();
  });

  it("shows the load error instead of offering a guessed level", async () => {
    await show(new PlainError("access unavailable"));
    expect(await screen.findByText("Access unavailable.")).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });

  it("after narrowing, says how many stay readable through your permissions, with Review", async () => {
    const g = (id: string, artifact_id: string) => ({
      id,
      artifact_id,
      scope: "machine",
      subject_id: "m1",
      origin: "owner",
      created_at: 1,
    });
    const { client } = fakeClient({
      access: { level: 3 },
      "access-level": ({ body }: { body: { level: number } }) => body,
      grants: { grants: [g("g1", "a1"), g("g2", "a2"), g("g3", "a2")] },
    });
    const { Wrapper } = shellOf([]);
    await render(
      <Wrapper>
        <InSource client={client}>
          <AccessSection title="Access" />
        </InSource>
      </Wrapper>,
    );
    await fireEvent.press(await screen.findByRole("radio", { name: /^1\. Own work/ }));
    const kept = await screen.findByText("2 artifacts are still readable because you gave access.");
    expect(kept.props.accessibilityLiveRegion).toBe("polite");
    expect(screen.getByTestId("review-kept")).toBeTruthy();
  });
});
