import { expect, it, jest } from "@jest/globals";
import { act, render } from "@testing-library/react-native";
import { aSource, shellOf } from "../test/shellSources";
import { useLinkOpener } from "./useLinkOpener";

it("says that a sign-in for a link is on the way to something, so that it asks nothing else", async () => {
  const { Wrapper, shell } = shellOf([aSource("https://home.test")]);
  const ref: { open?: (text: string) => boolean } = {};
  function Probe() {
    ref.open = useLinkOpener().open;
    return null;
  }
  await render(
    <Wrapper>
      <Probe />
    </Wrapper>,
  );
  await act(async () => void ref.open?.("https://home.test/a/a_81"));
  expect(shell.nav).toHaveBeenCalledWith({ type: "push", screen: { name: "add-source", url: "https://home.test", toOpen: true } });
  expect(jest.mocked(shell.nav)).toHaveBeenCalledTimes(1);
});
