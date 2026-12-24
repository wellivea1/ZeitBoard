import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { HomeNewVersion } from "../../components/HomeNewVersion";
import { UpdateSettings } from "./UpdateSettings";

const now = { version: "0.1.0", daily: false, newest: "", asked: false, hidden: false };

function install(methods: Record<string, unknown>) {
  vi.stubGlobal("go", { main: { App: methods } });
}

afterEach(() => vi.unstubAllGlobals());

describe("UpdateSettings", () => {
  it("names this version, and asks GitHub only when told to", async () => {
    const look = vi.fn().mockRejectedValueOnce("GitHub could not be reached. Try again later.");
    const daily = vi.fn(async () => ({ ...now, daily: true }));
    install({ GetUpdate: async () => now, LookForUpdate: look, SetDailyUpdates: daily });
    render(<UpdateSettings />);
    expect(await screen.findByText("ZeitBoard 0.1.0")).toBeVisible();
    const tick = screen.getByRole("checkbox", { name: "Tell me about new versions" });
    expect(tick).not.toBeChecked();
    expect(look).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole("button", { name: "Look for a newer one" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("could not be reached");
    look.mockResolvedValueOnce({ ...now, asked: true });
    fireEvent.click(screen.getByRole("button", { name: "Look for a newer one" }));
    expect(await screen.findByText("The newest one")).toBeVisible();
    fireEvent.click(tick);
    await waitFor(() => expect(tick).toBeChecked());
    expect(daily).toHaveBeenCalledWith({ daily: true });
  });

  it("offers the download of a newer one, on Home until it is hidden", async () => {
    const open = vi.fn(async () => undefined);
    let state = { ...now, asked: true, newest: "0.2.0" };
    const hide = vi.fn(async () => (state = { ...state, hidden: true }));
    install({ GetUpdate: async () => state, OpenUpdatePage: open, HideUpdate: hide });
    const { unmount } = render(<UpdateSettings />);
    expect(await screen.findByText("0.2.0 is out")).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Open the download" }));
    expect(open).toHaveBeenCalled();
    unmount();

    render(<HomeNewVersion />);
    expect(await screen.findByText(/ZeitBoard 0\.2\.0 is out/)).toBeVisible();
    fireEvent.click(screen.getByRole("button", { name: "Hide" }));
    await waitFor(() => expect(screen.queryByText(/is out/)).toBeNull());
  });

  // Opened without adding it, on Linux, it can be added later. It closes then,
  // so nothing is said unless it did not work.
  it("adds a file that was opened as it is", async () => {
    const add = vi.fn().mockRejectedValueOnce("The file could not be moved.");
    install({ GetUpdate: async () => ({ ...now, addable: true }), AddZeitBoard: add });
    render(<UpdateSettings />);
    const button = await screen.findByRole("button", { name: "Add it" });
    expect(screen.queryByText("Remove ZeitBoard")).toBeNull();
    fireEvent.click(button);
    expect(await screen.findByRole("alert")).toHaveTextContent("The file could not be moved.");
    add.mockResolvedValueOnce(undefined);
    fireEvent.click(button);
    expect(add).toHaveBeenCalledTimes(2);
    expect(screen.queryByRole("alert")).toBeNull();
  });

  it("shows the licences that came with it", async () => {
    const read = vi.fn(async () => "React 19\n\nMIT License");
    install({ GetUpdate: async () => ({ ...now, licences: true }), GetLicences: read });
    render(<UpdateSettings />);
    const word = await screen.findByRole("button", { name: "Licences" });
    expect(read).not.toHaveBeenCalled();
    fireEvent.click(word);
    expect(await screen.findByText(/MIT License/)).toBeVisible();
    fireEvent.click(word);
    expect(screen.queryByRole("region", { name: "Licences" })).toBeNull();
  });

  it("says nothing outside the app", async () => {
    const { container } = render(<UpdateSettings />);
    await new Promise((resolve) => setTimeout(resolve, 0));
    expect(container).toBeEmptyDOMElement();
  });
});
