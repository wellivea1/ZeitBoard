import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";

// The visitor's request form, on a link that shows no waking times to take a
// time zone from. Its script lives with the server that serves it, and is run
// here as a browser runs it.

const script = readFileSync(
  resolve(import.meta.dirname, "../../../../server/internal/portal/assets/request-form.js"),
  "utf8",
);

function form(ownZone: boolean) {
  document.body.innerHTML = `
    <input type="hidden" name="zone_id" value="UTC"${ownZone ? " data-own-zone" : ""}>
    ${ownZone ? '<p id="form-zone">Times are in UTC.</p>' : ""}
    <input id="window_start" type="datetime-local" min="2026-08-03T15:00">`;
  new Function(script)();
  return {
    zone: document.querySelector<HTMLInputElement>('[name="zone_id"]')!.value,
    said: document.getElementById("form-zone")?.textContent,
    earliest: document.querySelector<HTMLInputElement>("#window_start")!.min,
  };
}

afterEach(() => vi.restoreAllMocks());

describe("the request form's time zone", () => {
  it("reads the times in the visitor's own zone, and says so", () => {
    const resolved = Intl.DateTimeFormat().resolvedOptions();
    vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
      ...resolved,
      timeZone: "America/Los_Angeles",
    });
    const shown = form(true);
    expect(shown.zone).toBe("America/Los_Angeles");
    expect(shown.said).toBe("Times are in your own time zone, America/Los Angeles.");
    expect(shown.earliest).toMatch(/^\d{4}-\d\d-\d\dT\d\d:\d\d$/);
    expect(shown.earliest).not.toBe("2026-08-03T15:00");
  });

  it("keeps UTC, as the page says, when the browser does not know its zone", () => {
    const resolved = Intl.DateTimeFormat().resolvedOptions();
    vi.spyOn(Intl.DateTimeFormat.prototype, "resolvedOptions").mockReturnValue({
      ...resolved,
      timeZone: "",
    });
    expect(form(true)).toEqual({
      zone: "UTC",
      said: "Times are in UTC.",
      earliest: "2026-08-03T15:00",
    });
  });

  it("leaves a form beside waking times in the zone they are listed in", () => {
    expect(form(false).zone).toBe("UTC");
  });
});
