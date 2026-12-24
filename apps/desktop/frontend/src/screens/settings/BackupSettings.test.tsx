import { fireEvent, render, screen, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { BackupSettings } from "./BackupSettings";

function install(methods: Record<string, unknown>) {
  vi.stubGlobal("go", { main: { App: methods } });
}
const type = (label: string, value: string) =>
  fireEvent.change(screen.getByLabelText(label), { target: { value } });
const press = (name: string) => fireEvent.click(screen.getByRole("button", { name }));

afterEach(() => vi.unstubAllGlobals());

describe("BackupSettings", () => {
  it("saves a backup under a password typed twice", async () => {
    const save = vi.fn(async () => ({
      fileName: "ZeitBoard 2026-12-23.zeitboard",
      size: "1.2 MB",
    }));
    install({ SaveBackup: save });
    render(<BackupSettings />);
    press("Save");
    type("Its password", "short");
    type("The same again", "short");
    press("Choose where, and save");
    expect(screen.getByRole("alert")).toHaveTextContent("at least 8 characters");
    type("Its password", "long enough");
    press("Choose where, and save");
    expect(screen.getByRole("alert")).toHaveTextContent("not the same");
    expect(save).not.toHaveBeenCalled();
    type("The same again", "long enough");
    press("Choose where, and save");
    expect(
      await screen.findByText("Saved as ZeitBoard 2026-12-23.zeitboard, 1.2 MB."),
    ).toBeVisible();
    expect(save).toHaveBeenCalledWith({ password: "long enough" });
    expect(screen.queryByLabelText("Its password")).toBeNull();
  });

  it("asks before a backup takes the place of what is here", async () => {
    const restore = vi
      .fn()
      .mockRejectedValueOnce("That password does not open this backup.")
      .mockResolvedValueOnce({ ready: false, madeLabel: "December 20, 2026", nights: 8, here: 3 })
      .mockResolvedValueOnce({ ready: true, madeLabel: "December 20, 2026", nights: 8, here: 3 });
    install({
      ChooseBackup: async () => ({ token: "backup_1", fileName: "mine.zeitboard", problem: "" }),
      RestoreBackup: restore,
    });
    render(<BackupSettings />);
    press("Put back");
    press("Choose a file");
    await screen.findByLabelText("The password you gave it");
    type("The password you gave it", "guess");
    press("Put it back");
    expect(await screen.findByRole("alert")).toHaveTextContent("does not open this backup");
    type("The password you gave it", "long enough");
    press("Put it back");
    const ask = await screen.findByRole("group", { name: "Replace what is here" });
    expect(ask).toHaveTextContent("3 nights are here already");
    expect(restore).toHaveBeenLastCalledWith({
      token: "backup_1",
      password: "long enough",
      replace: false,
    });
    fireEvent.click(within(ask).getByRole("button", { name: "Replace what is here" }));
    expect(
      await screen.findByText("ZeitBoard opens again with 8 nights from December 20, 2026."),
    ).toBeVisible();
    expect(restore).toHaveBeenLastCalledWith(expect.objectContaining({ replace: true }));
  });

  it("hears of a dropped file, and says when it is no backup", async () => {
    let announce: (value: unknown) => void = () => undefined;
    vi.stubGlobal("runtime", {
      EventsOn: (_: string, heard: (value: unknown) => void) => {
        announce = heard;
        return () => undefined;
      },
    });
    install({});
    render(<BackupSettings />);
    press("Put back");
    announce({ token: "", fileName: "photo.jpg", problem: "This is not a ZeitBoard backup." });
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "photo.jpg: This is not a ZeitBoard backup.",
    );
    announce({ token: "backup_1", fileName: "mine.zeitboard", problem: "" });
    expect(await screen.findByLabelText("The password you gave it")).toBeVisible();
  });
});
