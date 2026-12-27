import { PlainError } from "@cadenza/app-transport";
import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { NameField } from "./NameField.tsx";

function setup(save = vi.fn(async () => {}), value = "Mutex") {
  render(<NameField value={value} label="Name of the source" placeholder="Name this server" save={save} />);
  return { save, field: screen.getByLabelText("Name of the source") as HTMLInputElement };
}

function type(field: HTMLInputElement, text: string) {
  fireEvent.change(field, { target: { value: text } });
  fireEvent.blur(field);
}

describe("NameField", () => {
  it("saves a full name with its marks composed", async () => {
    const { field, save } = setup();
    expect(field.hasAttribute("maxlength")).toBe(false);
    type(field, "ế".repeat(80).normalize("NFD"));
    await waitFor(() => expect(save).toHaveBeenCalledWith("ế".repeat(80)));
  });

  it("keeps focus through composition", () => {
    const { field } = setup();
    field.focus();
    fireEvent.keyDown(field, { key: "Enter", isComposing: true });
    expect(document.activeElement).toBe(field);
  });

  it("saves the trimmed name when you leave the field and says it was saved", async () => {
    const { save, field } = setup();
    type(field, "  Team  ");
    await waitFor(() => expect(screen.getByRole("status").textContent).toBe("Name saved"));
    expect(save).toHaveBeenCalledWith("Team");
    expect(field.value).toBe("Team");
    fireEvent.change(field, { target: { value: "Team 2" } });
    expect(screen.queryByRole("status")).toBeNull();
  });

  it("puts an emptied name back and says why, without saving", () => {
    const { save, field } = setup();
    type(field, "   ");
    expect(field.value).toBe("Mutex");
    expect(screen.getByRole("alert").textContent).toBe("Enter a name. It is still called Mutex.");
    expect(save).not.toHaveBeenCalled();
  });

  it("saves nothing when the name didn't change, and a server with no name can stay unnamed", () => {
    const same = setup();
    type(same.field, "Mutex ");
    expect(same.save).not.toHaveBeenCalled();
    expect(same.field.value).toBe("Mutex");
    expect(screen.queryByRole("status")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("leaves a server that came with no name unnamed without complaint", () => {
    const { save, field } = setup(undefined, "");
    type(field, " ");
    expect(save).not.toHaveBeenCalled();
    expect(screen.queryByRole("alert")).toBeNull();
    expect(field.placeholder).toBe("Name this server");
  });

  it("shows why a save failed and keeps what was typed", async () => {
    const { field } = setup(vi.fn(async () => Promise.reject(new PlainError("That name is taken"))));
    type(field, "Team");
    expect((await screen.findByRole("alert")).textContent).toContain("That name is taken");
    expect(field.value).toBe("Team");
    expect(screen.queryByRole("status")).toBeNull();
  });
});
