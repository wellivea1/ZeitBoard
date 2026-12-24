import { afterEach, describe, expect, it, vi } from "vitest";
import {
  chooseSleepFile,
  loadSleepImports,
  normalizeSleepFile,
  onSleepFileDropped,
} from "./sleepFiles";

const file = {
  token: "sleep_file_1",
  fileName: "takeout.zip",
  layout: "fitbit",
  firstLabel: "March 4, 2023",
  lastLabel: "December 22, 2026",
  nights: 1130,
  naps: 74,
  here: 31,
  new: 1173,
  needsZone: true,
  zone: "America/New_York",
  unread: [{ where: "sleep-2023-03-04.json, 4", why: "It ends before it begins." }],
  unreadCount: 1,
};

function install(methods: Record<string, unknown>) {
  vi.stubGlobal("go", { main: { App: methods } });
}

afterEach(() => vi.unstubAllGlobals());

describe("files of sleep", () => {
  it("reads what a file holds, and refuses what it cannot make sense of", () => {
    expect(normalizeSleepFile(file)).toMatchObject({ nights: 1130, new: 1173, needsZone: true });
    expect(normalizeSleepFile({ ...file, token: "" })).toBeUndefined();
    expect(normalizeSleepFile({ ...file, layout: "garmin" })).toBeUndefined();
    // A table without its columns cannot be shown, so it is no answer.
    expect(normalizeSleepFile({ ...file, layout: "table" })).toBeUndefined();
  });

  it("tells a closed dialog from a file", async () => {
    install({ ChooseSleepFile: async () => ({ canceled: true, unread: [] }) });
    await expect(chooseSleepFile()).resolves.toBeNull();
    install({ ChooseSleepFile: async () => file });
    await expect(chooseSleepFile()).resolves.toMatchObject({ token: "sleep_file_1" });
  });

  it("lists the files brought in, or none", async () => {
    install({ GetSleepImports: async () => null });
    await expect(loadSleepImports()).resolves.toEqual([]);
    install({
      GetSleepImports: async () => [
        { id: "sleepfile_1", fileName: "a.zip", atLabel: "Today", sleeps: 3 },
      ],
    });
    await expect(loadSleepImports()).resolves.toHaveLength(1);
  });

  it("hears of dropped files, and of why one could not be read", () => {
    let announce: (value: unknown) => void = () => undefined;
    const stop = vi.fn();
    vi.stubGlobal("runtime", {
      EventsOn: (_: string, heard: (value: unknown) => void) => {
        announce = heard;
        return stop;
      },
    });
    const heard = vi.fn();
    const end = onSleepFileDropped(heard);
    announce({ file, problem: "" });
    announce({ problem: "This file holds no sleep that ZeitBoard can read." });
    expect(heard.mock.calls[0]?.[0]).toMatchObject({ fileName: "takeout.zip" });
    expect(heard.mock.calls[1]).toEqual([
      undefined,
      "This file holds no sleep that ZeitBoard can read.",
    ]);
    end();
    expect(stop).toHaveBeenCalled();
  });
});
