import { act, renderHook, waitFor } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { useSystemStatus } from "./useSystemStatus";

const comeBack = () => act(() => void window.dispatchEvent(new Event("focus")));

it("reads again on coming back, and has no value while it cannot be read", async () => {
  const load = vi.fn(async () => "on");
  const { result } = renderHook(() => useSystemStatus(load));
  expect(result.current.status).toBeNull();
  await waitFor(() => expect(result.current.status).toBe("on"));

  load.mockRejectedValueOnce(new Error("Windows did not say."));
  comeBack();
  await waitFor(() => expect(result.current.error).toBe("Windows did not say."));
  // Not still "on", which nothing vouches for.
  expect(result.current.status).toBeNull();

  comeBack();
  await waitFor(() => expect(result.current.status).toBe("on"));
  expect(result.current.error).toBe("");
});

// It is read again every fifteen seconds, which could wipe the words a moment
// after they came.
it("still says why a change failed after the state is read again", async () => {
  const load = vi.fn(async () => ({ on: false }));
  const { result } = renderHook(() => useSystemStatus(load));
  await waitFor(() => expect(result.current.status).toEqual({ on: false }));

  await act(() => result.current.run(async () => Promise.reject(new Error("Not changed."))));
  expect(result.current.error).toBe("Not changed.");
  comeBack();
  await waitFor(() => expect(load).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(result.current.status).toEqual({ on: false }));
  expect(result.current.error).toBe("Not changed.");

  await act(() => result.current.run(async () => ({ on: true })));
  expect(result.current.status).toEqual({ on: true });
  expect(result.current.error).toBe("");
});
