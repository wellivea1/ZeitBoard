import { describe, expect, it, vi } from "vitest";
import { connectDesktop, type DesktopTarget } from "./desktopRuntime";
import { findWailsMethod } from "./wailsBridge";

function script(answer: (name: string, ...args: unknown[]) => Promise<unknown>) {
  const heard = new Map<string, (event: { data?: unknown }) => void>();
  const stop = vi.fn();
  return {
    heard,
    stop,
    Call: { ByName: vi.fn(answer) },
    Events: {
      On: (name: string, callback: (event: { data?: unknown }) => void) => {
        heard.set(name, callback);
        return stop;
      },
    },
  };
}

describe("connecting the window to the app", () => {
  it("leaves a browser preview alone", async () => {
    const target: DesktopTarget = {};
    expect(await connectDesktop(target, () => Promise.reject(new Error("404")))).toBe(false);
    expect(target).toEqual({});
  });

  it("calls a method of the app by name and hands over its answer", async () => {
    const target: DesktopTarget = {};
    const toolkit = script(async (_name, input) => ({ got: input }));
    expect(await connectDesktop(target, async () => toolkit)).toBe(true);
    const method = findWailsMethod(target, ["AddTask"]);
    await expect(method?.({ title: "Water the plants" })).resolves.toEqual({
      got: { title: "Water the plants" },
    });
    expect(toolkit.Call.ByName).toHaveBeenCalledWith("main.App.AddTask", {
      title: "Water the plants",
    });
    await method?.();
    // A method that takes nothing is given nothing, not an undefined.
    expect(toolkit.Call.ByName).toHaveBeenLastCalledWith("main.App.AddTask");
  });

  it("shows the owner the sentence a Go error was written with, and nothing else", async () => {
    const target: DesktopTarget = {};
    const failure = (message: string) =>
      Object.assign(new Error(message), { name: "RuntimeError" });
    let message = "save task: That task changed meanwhile.";
    await connectDesktop(target, async () => script(() => Promise.reject(failure(message))));
    const method = findWailsMethod(target, ["AddTask"]);
    await expect(method?.({})).rejects.toThrow("That task changed meanwhile.");
    message = "task revision conflict";
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    await expect(method?.({})).rejects.not.toBeInstanceOf(Error);
    logged.mockRestore();
  });

  it("hears an announcement with what it carries, until it stops listening", async () => {
    const target: DesktopTarget = {};
    const toolkit = script(async () => null);
    await connectDesktop(target, async () => toolkit);
    const heard = vi.fn();
    const runtime = target.runtime as {
      EventsOn: (name: string, callback: (data: unknown) => void) => () => void;
    };
    const dispose = runtime.EventsOn("zeitboard:sync-applied", heard);
    toolkit.heard.get("zeitboard:sync-applied")?.({ data: { revision: 3 } });
    expect(heard).toHaveBeenCalledWith({ revision: 3 });
    dispose();
    expect(toolkit.stop).toHaveBeenCalledOnce();
  });
});
