import { describe, expect, it, jest } from "@jest/globals";
import { act, fireEvent, render, screen } from "@testing-library/react-native";
import { shellOf } from "../../test/shellSources";
import { fakeClient, InSource } from "../../test/source";
import { AccessSection } from "./AccessSection";

async function show(access: { level: number } | Error) {
  const { client, call } = fakeClient({ access, "access-level": ({ body }: { body: { level: number } }) => body });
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
  });

  it("shows the load error instead of offering a guessed level", async () => {
    await show(new Error("access unavailable"));
    expect(await screen.findByText("Access unavailable.")).toBeTruthy();
    expect(screen.queryByRole("radio")).toBeNull();
  });
});
