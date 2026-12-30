import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { AuthPage } from "./AuthPage.tsx";
import { Button } from "./Button.tsx";
import { focusables } from "./focus.ts";
import { Segmented } from "./Segmented.tsx";
import { Select } from "./Select.tsx";
import { SwitchRow } from "./SwitchRow.tsx";
import { TextField } from "./TextField.tsx";

describe("Button", () => {
  it("draws the variants: a black primary, a secondary, a text link", () => {
    render(
      <>
        <Button variant="pri">Save</Button>
        <Button>Cancel</Button>
        <Button variant="link">Use a recovery code</Button>
        <Button variant="link-danger">Block and report</Button>
        <Button variant="danger" small block>
          Delete
        </Button>
      </>,
    );
    expect(screen.getByRole("button", { name: "Save" }).className).toBe("btn pri");
    expect(screen.getByRole("button", { name: "Cancel" }).className).toBe("btn");
    expect(screen.getByRole("button", { name: "Use a recovery code" }).className).toBe("linkbtn");
    expect(screen.getByRole("button", { name: "Block and report" }).className).toBe("linkbtn danger");
    expect(screen.getByRole("button", { name: "Delete" }).className).toBe("btn danger sm block");
  });

  it("is a plain button by default, and reads as busy without being disabled while its action runs", () => {
    const click = vi.fn();
    render(
      <Button busy onClick={click}>
        Send
      </Button>,
    );
    const b = screen.getByRole("button", { name: "Send" }) as HTMLButtonElement;
    expect(b.type).toBe("button");
    expect(b.disabled).toBe(false);
    expect(b.getAttribute("aria-busy")).toBe("true");
    fireEvent.click(b);
    expect(click).not.toHaveBeenCalled();
  });

  it("shows that it works while its action runs, and only then", () => {
    const { container, rerender } = render(<Button busy>Save password</Button>);
    expect(container.querySelector(".btn-busy")).toBeTruthy();
    rerender(<Button>Save password</Button>);
    expect(container.querySelector(".btn-busy")).toBeNull();
  });
});

describe("TextField", () => {
  it("is named by its label and reads its hint and error with it", () => {
    render(<TextField label="Email" hint="We never share it." error="Enter an email like you@acme.dev" />);
    const box = screen.getByLabelText("Email");
    expect(box.className).toBe("field");
    expect(box.getAttribute("aria-invalid")).toBe("true");
    const described = (box.getAttribute("aria-describedby") ?? "").split(" ").map((id) => document.getElementById(id)?.textContent);
    expect(described).toEqual(["We never share it.", "Enter an email like you@acme.dev"]);
  });

  it("says an error out loud as it comes", () => {
    const { rerender } = render(<TextField label="Email" />);
    expect(screen.queryByRole("alert")).toBeNull();
    rerender(<TextField label="Email" error="Enter an email like you@acme.dev" />);
    expect(screen.getByRole("alert").textContent).toBe("Enter an email like you@acme.dev");
  });

  it("says the same error again at each press on the form's button", () => {
    render(
      <form onSubmit={(e) => e.preventDefault()}>
        <TextField label="Email" error="Enter an email like you@acme.dev" />
      </form>,
    );
    const before = screen.getByRole("alert");
    fireEvent.submit(before.closest("form")!);
    expect(screen.getByRole("alert")).not.toBe(before);
    expect(screen.getByRole("alert").textContent).toBe("Enter an email like you@acme.dev");
  });

  it("can be monospace, for codes", () => {
    render(<TextField label="Setup token" mono />);
    expect(screen.getByLabelText("Setup token").className).toBe("field mono");
  });
});

describe("Select", () => {
  it("is the browser's own picker, drawn like a field, and reports the value", () => {
    const pick = vi.fn();
    render(
      <Select
        label="Role"
        value="member"
        onChange={pick}
        options={[
          { value: "member", label: "Member" },
          { value: "admin", label: "Admin" },
        ]}
      />,
    );
    const sel = screen.getByLabelText("Role") as HTMLSelectElement;
    expect(sel.className).toBe("select");
    fireEvent.change(sel, { target: { value: "admin" } });
    expect(pick).toHaveBeenCalledWith("admin");
  });
});

function SizeDemo() {
  const [v, setV] = useState<"s" | "m" | "l">("m");
  return (
    <Segmented
      label="Text size"
      value={v}
      onChange={setV}
      options={[
        { value: "s", label: "Small" },
        { value: "m", label: "Default" },
        { value: "l", label: "Large" },
      ]}
    />
  );
}

describe("Segmented", () => {
  it("steps from focus without choosing again if the next radio is already checked", () => {
    const change = vi.fn();
    const options = [
      { value: "1", label: "1 day" },
      { value: "0", label: "Never" },
    ];
    render(<Segmented label="Ends" value="0" onChange={change} options={options} />);
    const day = screen.getByRole("radio", { name: "1 day" });
    day.focus();
    fireEvent.keyDown(day, { key: "ArrowRight" });
    expect(document.activeElement).toBe(screen.getByRole("radio", { name: "Never" }));
    expect(change).not.toHaveBeenCalled();
  });

  it("does not offer a disabled choice for the dialog's initial focus", () => {
    const options = [{ value: "0", label: "Never" }];
    const { container } = render(<Segmented label="Ends" value="0" options={options} onChange={vi.fn()} disabled />);
    expect(focusables(container)).toHaveLength(0);
  });

  it("lets Tab in on the first one while none is chosen, and chooses nothing by it", () => {
    const change = vi.fn();
    const options = [
      { value: "1", label: "1 day" },
      { value: "0", label: "Never" },
    ];
    render(<Segmented label="Ends" value="" onChange={change} options={options} />);
    expect(screen.getAllByRole("radio").map((r) => r.tabIndex)).toEqual([0, -1]);
    screen.getByRole("radio", { name: "1 day" }).focus();
    expect(screen.queryByRole("radio", { checked: true })).toBeNull();
    expect(change).not.toHaveBeenCalled();
  });

  it("is a radio group: one chosen, in the Tab order alone; arrows move and choose", () => {
    render(<SizeDemo />);
    expect(screen.getByRole("radiogroup", { name: "Text size" })).toBeTruthy();
    const def = screen.getByRole("radio", { name: "Default" });
    expect(def.getAttribute("aria-checked")).toBe("true");
    expect(def.tabIndex).toBe(0);
    expect(screen.getByRole("radio", { name: "Small" }).tabIndex).toBe(-1);
    fireEvent.keyDown(def, { key: "ArrowRight" });
    const large = screen.getByRole("radio", { name: "Large" });
    expect(large.getAttribute("aria-checked")).toBe("true");
    expect(document.activeElement).toBe(large);
    fireEvent.keyDown(large, { key: "ArrowRight" });
    expect(screen.getByRole("radio", { name: "Small" }).getAttribute("aria-checked")).toBe("true");
    fireEvent.click(screen.getByRole("radio", { name: "Default" }));
    expect(screen.getByRole("radio", { name: "Default" }).getAttribute("aria-checked")).toBe("true");
  });
});

it("keeps the focus while a choice is saved, and takes no other until then", () => {
  const change = vi.fn();
  const options = [
    { value: "s", label: "Small" },
    { value: "l", label: "Large" },
  ];
  render(<Segmented label="Size" value="s" onChange={change} options={options} busy />);
  const small = screen.getByRole("radio", { name: "Small" }) as HTMLButtonElement;
  const large = screen.getByRole("radio", { name: "Large" }) as HTMLButtonElement;
  expect([small.disabled, large.disabled]).toEqual([false, false]);
  expect(screen.getByRole("radiogroup").getAttribute("aria-busy")).toBe("true");
  small.focus();
  fireEvent.keyDown(small, { key: "ArrowRight" });
  fireEvent.click(large);
  expect(change).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(small);
});

describe("SwitchRow", () => {
  it("names its switch by the setting and shows what it means", () => {
    const toggle = vi.fn();
    render(<SwitchRow label="Quiet hours" hint="22:00 to 07:00" on={false} onToggle={toggle} />);
    const sw = screen.getByRole("switch", { name: "Quiet hours" });
    expect(sw.getAttribute("aria-checked")).toBe("false");
    expect(screen.getByText("22:00 to 07:00")).toBeTruthy();
    fireEvent.click(sw);
    expect(toggle).toHaveBeenCalledTimes(1);
  });
});

describe("AuthPage", () => {
  it("shows the mark, the title as the page heading and the server's address", () => {
    render(
      <AuthPage title="Sign in" where="cadenza.example.com" fine="Trouble signing in? Ask your admin.">
        <p>form</p>
      </AuthPage>,
    );
    expect(screen.getByRole("main")).toBeTruthy();
    expect(screen.getByRole("heading", { level: 1, name: "Sign in" })).toBeTruthy();
    expect(screen.getByText("cadenza.example.com")).toBeTruthy();
    expect(screen.getByText("Trouble signing in? Ask your admin.")).toBeTruthy();
  });

  it("names the browser tab after its screen, with the app's name once", () => {
    const { rerender } = render(<AuthPage title="Set up Cadenza">form</AuthPage>);
    expect(document.title).toBe("Set up Cadenza");
    rerender(<AuthPage title="Two-step verification">form</AuthPage>);
    expect(document.title).toBe("Two-step verification · Cadenza");
  });
});
