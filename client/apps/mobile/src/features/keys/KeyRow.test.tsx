import { expect, it, jest } from "@jest/globals";
import { render, screen } from "@testing-library/react-native";
import { rowFace } from "@cadenza/app-state/keys/receipt";
import { endText } from "@cadenza/app-state/keys/times";
import { keyRow, NOW, signIn } from "@cadenza/app-state/test/keys";
import { KeyRow } from "./KeyRow";

it("reads the start and end of a page permission on the same local clock", async () => {
  const request = signIn({ duration: 900 });
  const until = NOW + 900;
  const row = keyRow(request, { given: NOW, duration: 900, until, state: "closed", result: "over", closed: until });
  const face = rowFace({ row, request, computer: "Studio" }, until);
  await render(<KeyRow face={face} onOpen={jest.fn()} />);
  const label = screen.getByRole("button").props.accessibilityLabel;
  expect(label).toContain(`Studio, ${endText(NOW, until)} until ${endText(until, until)} · Time over`);
  expect(label.split(endText(until, until))).toHaveLength(2);
});
