import { expect, it } from "@jest/globals";
import { render } from "@testing-library/react-native";
import { useApp } from "../context";
import { devicesOf } from "../lib/sourceStore";
import { fakeClient } from "../test/artifact";
import { aSource, shellOf } from "../test/shellSources";
import { SourceScope } from "./shell";

it("gives a source's settings the queue of its stored registration, whatever client it has", async () => {
  const seen: object[] = [];
  function Settings() {
    seen.push(useApp().devices.queue);
    return null;
  }
  const source = aSource("https://home.example");
  const { shell, Wrapper } = shellOf([source], { client: fakeClient() });
  await render(
    <Wrapper>
      <SourceScope sourceId={source.id}>
        <Settings />
      </SourceScope>
    </Wrapper>,
  );
  expect(seen.map((queue) => queue === devicesOf(shell.store, source.id).queue)).toEqual([true]);
});
