import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { medicationDataChangedEvent } from "../data/medications";
import { rhythmMarkersChangedEvent } from "../data/rhythmMarkers";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";
import {
  medicationClinicalDoublePlotFixture,
  medicationClinicalReportExportFixture,
  medicationClinicalReportFixture,
} from "../test/medicationReportFixture";
import { saveClinicalChartImage } from "../utils/clinicalChartImage";
import { MedicationClinicalReport } from "./MedicationClinicalReport";

// jsdom draws no canvas; the drawing itself is tested in clinicalChartImage.
vi.mock("../utils/clinicalChartImage", () => ({ saveClinicalChartImage: vi.fn() }));
import {
  MedicationReportActogram,
  MedicationReportDrift,
  MedicationReportTables,
} from "./MedicationClinicalReportPreview";

type GlobalWithGo = typeof globalThis & { go?: unknown };

afterEach(() => {
  delete (globalThis as GlobalWithGo).go;
});

describe("MedicationClinicalReport", () => {
  it("renders a paged, accessible real-data preview with forecast off", async () => {
    const getReport = vi.fn(async () => structuredClone(medicationClinicalReportFixture()));
    (globalThis as GlobalWithGo).go = {
      main: {
        App: {
          GetMedicationClinicianReport: getReport,
          ExportMedicationClinicianReport: vi.fn(async () =>
            structuredClone(medicationClinicalReportExportFixture()),
          ),
        },
      },
    };

    render(<MedicationClinicalReport available />);

    expect(screen.queryByText("Doses taken and skipped")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Make a report" }));

    expect(
      await screen.findByText("Doses taken and skipped", undefined, { timeout: 5_000 }),
    ).toBeInTheDocument();
    expect(getReport).toHaveBeenCalledWith(
      expect.objectContaining({
        dayStartHour: 18,
        includeForecast: false,
        includeMedicationLabels: false,
        includeMedicationNotes: false,
        includeRhythmContextNotes: false,
      }),
    );
    expect(screen.getByText("Days 1-31 of 32")).toBeInTheDocument();
    expect(screen.getByText("June 2026")).toBeInTheDocument();
    expect(screen.getByText("July 2026")).toBeInTheDocument();
    expect(
      screen.getByRole("table", { name: /the chart as text, days 1 to 31/i }),
    ).toBeInTheDocument();
    expect(screen.getByText("Does not show a cause")).toBeInTheDocument();
    expect(screen.getByText(/A dose nobody recorded is not counted as missed/)).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Past 7 days" }));
    const from = screen.getByLabelText("From") as HTMLInputElement;
    const through = screen.getByLabelText("Through") as HTMLInputElement;
    expect(
      (Date.parse(`${through.value}T00:00:00Z`) - Date.parse(`${from.value}T00:00:00Z`)) /
        86_400_000,
    ).toBe(6);
    expect(screen.getByText("You changed what the report shows")).toBeInTheDocument();

    fireEvent.click(screen.getByRole("button", { name: "Next 31 days" }));
    expect(screen.getByText("Days 32-32 of 32")).toBeInTheDocument();
    expect(screen.getByText("July 2026")).toBeInTheDocument();
    expect(
      screen.getByRole("table", { name: /the chart as text, days 32 to 32/i }),
    ).toBeInTheDocument();
  });

  it("draws the double plot on request and still names each night once", async () => {
    const getReport = vi.fn(async () => structuredClone(medicationClinicalDoublePlotFixture(3)));
    (globalThis as GlobalWithGo).go = {
      main: {
        App: {
          GetMedicationClinicianReport: getReport,
          ExportMedicationClinicianReport: vi.fn(async () =>
            structuredClone(medicationClinicalReportExportFixture()),
          ),
        },
      },
    };
    const { container } = render(<MedicationClinicalReport available />);

    fireEvent.click(screen.getByRole("button", { name: "Make a report" }));
    await screen.findByText("Doses taken and skipped", undefined, { timeout: 5_000 });
    expect(getReport).toHaveBeenLastCalledWith(expect.objectContaining({ orientation: "24h" }));
    fireEvent.change(screen.getByLabelText("Each row shows"), { target: { value: "48h" } });
    fireEvent.click(screen.getByRole("button", { name: "Update the preview" }));
    await waitFor(() =>
      expect(getReport).toHaveBeenLastCalledWith(expect.objectContaining({ orientation: "48h" })),
    );

    const chart = container.querySelector(".clinical-actogram");
    expect(chart).toHaveAttribute("data-orientation", "48h");
    expect(screen.getByText(/shows two days/)).toBeInTheDocument();
    // Nine hours, the first at the row's start and the last at its end.
    const ticks = [...container.querySelectorAll<HTMLElement>(".clinical-actogram-ticks span")];
    expect(ticks.map((tick) => tick.style.left)).toEqual([
      "0%",
      "12.5%",
      "25%",
      "37.5%",
      "50%",
      "62.5%",
      "75%",
      "87.5%",
      "100%",
    ]);
    // Row one draws its own night and the next; its text names only its own.
    expect(
      container
        .querySelectorAll(".clinical-actogram-row")[0]!
        .querySelectorAll(".clinical-sleep-segment"),
    ).toHaveLength(2);
    const table = screen.getByRole("table", { name: /the chart as text/i });
    const firstRow = within(table).getAllByRole("row")[1]!;
    expect(firstRow.textContent?.match(/Recorded sleep/g)).toHaveLength(1);
  });

  it("marks changed controls stale and gates local HTML export behind exact confirmation", async () => {
    const getReport = vi.fn(async () => structuredClone(medicationClinicalReportFixture()));
    const exportReport = vi.fn(async () =>
      structuredClone(medicationClinicalReportExportFixture()),
    );
    (globalThis as GlobalWithGo).go = {
      main: {
        App: {
          GetMedicationClinicianReport: getReport,
          ExportMedicationClinicianReport: exportReport,
        },
      },
    };

    render(<MedicationClinicalReport available />);
    fireEvent.click(screen.getByRole("button", { name: "Make a report" }));
    expect(await screen.findByText("Doses taken and skipped")).toBeInTheDocument();

    fireEvent.click(screen.getByLabelText("The names and strengths of medications"));
    expect(screen.getByText("You changed what the report shows")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Print or save…" })).toBeDisabled();

    fireEvent.click(screen.getByRole("button", { name: "Update the preview" }));
    await waitFor(() => expect(getReport).toHaveBeenCalledTimes(2));
    expect(getReport).toHaveBeenLastCalledWith(
      expect.objectContaining({ includeMedicationLabels: true }),
    );

    fireEvent.click(screen.getByRole("button", { name: "Print or save…" }));
    // The frame's window stands in for the system print dialog.
    const printed = vi.fn();
    const frameWindow = { print: printed, focus: vi.fn(), addEventListener: vi.fn() };
    vi.spyOn(HTMLIFrameElement.prototype, "contentWindow", "get").mockReturnValue(
      frameWindow as unknown as Window,
    );
    const exportRegion = screen.getByRole("region", { name: "Print or save it" });
    const printButton = within(exportRegion).getByRole("button", { name: "Print or save as PDF" });
    const saveButton = within(exportRegion).getByRole("button", { name: "Save as a web page" });
    expect(printButton).toBeDisabled();
    expect(saveButton).toBeDisabled();
    fireEvent.change(within(exportRegion).getByLabelText("Type EXPORT to print or save it"), {
      target: { value: "export" },
    });
    expect(printButton).toBeDisabled();
    fireEvent.change(within(exportRegion).getByLabelText("Type EXPORT to print or save it"), {
      target: { value: "EXPORT" },
    });
    expect(saveButton).toBeEnabled();
    expect(printButton).toBeEnabled();
    fireEvent.click(printButton);

    await waitFor(() => expect(exportReport).toHaveBeenCalledTimes(1));
    expect(exportReport).toHaveBeenCalledWith({
      report: expect.objectContaining({ includeMedicationLabels: true }),
      confirmation: "EXPORT",
    });
    // The page goes to the print dialog from a frame; no HTML file is saved.
    const frame = await waitFor(() => document.querySelector("iframe[data-report-print]")!);
    frame.dispatchEvent(new Event("load"));
    expect(printed).toHaveBeenCalledTimes(1);
    expect(await screen.findByText("The report is in the print window.")).toBeInTheDocument();
    vi.restoreAllMocks();
  });

  it("saves the chart alone as an image, behind the same confirmation", async () => {
    const getReport = vi.fn(async () => structuredClone(medicationClinicalReportFixture()));
    const exportReport = vi.fn();
    (globalThis as GlobalWithGo).go = {
      main: {
        App: {
          GetMedicationClinicianReport: getReport,
          ExportMedicationClinicianReport: exportReport,
        },
      },
    };
    const save = vi.mocked(saveClinicalChartImage);
    save.mockResolvedValueOnce("zeitboard-clinician-chart-2026-06-20-to-2026-07-21.png");

    render(<MedicationClinicalReport available />);
    fireEvent.click(screen.getByRole("button", { name: "Make a report" }));
    expect(await screen.findByText("Doses taken and skipped")).toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Print or save…" }));
    const exportRegion = screen.getByRole("region", { name: "Print or save it" });
    const pngButton = within(exportRegion).getByRole("button", {
      name: "Save the chart as a picture",
    });
    expect(pngButton).toBeDisabled();
    fireEvent.change(within(exportRegion).getByLabelText("Type EXPORT to print or save it"), {
      target: { value: "EXPORT" },
    });
    fireEvent.click(pngButton);

    expect(
      await screen.findByText(
        "The chart is saved as zeitboard-clinician-chart-2026-06-20-to-2026-07-21.png.",
      ),
    ).toBeInTheDocument();
    // Regenerated from the service before it is drawn; no HTML file is made.
    expect(getReport).toHaveBeenCalledTimes(2);
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ generatedAt: expect.any(String) }));
    expect(exportReport).not.toHaveBeenCalled();

    // Where no image can be made, it says so.
    save.mockResolvedValueOnce(undefined);
    fireEvent.click(screen.getByRole("button", { name: "Print or save…" }));
    fireEvent.change(screen.getByLabelText("Type EXPORT to print or save it"), {
      target: { value: "EXPORT" },
    });
    fireEvent.click(screen.getByRole("button", { name: "Save the chart as a picture" }));
    expect(await screen.findByRole("alert")).toHaveTextContent(
      "The picture of the chart could not be made on this computer.",
    );
  });

  it.each([
    ["medication", medicationDataChangedEvent],
    ["rhythm context", rhythmMarkersChangedEvent],
    ["sleep", sleepDataChangedEvent],
  ])("invalidates a generated preview when %s evidence changes", async (_label, eventName) => {
    (globalThis as GlobalWithGo).go = {
      main: {
        App: {
          GetMedicationClinicianReport: vi.fn(async () =>
            structuredClone(medicationClinicalReportFixture()),
          ),
          ExportMedicationClinicianReport: vi.fn(async () =>
            structuredClone(medicationClinicalReportExportFixture()),
          ),
        },
      },
    };

    render(<MedicationClinicalReport available />);
    fireEvent.click(screen.getByRole("button", { name: "Make a report" }));
    expect(await screen.findByText("Doses taken and skipped")).toBeInTheDocument();

    fireEvent(window, new Event(eventName));

    expect(screen.getByText("You changed what the report shows")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Print or save…" })).toBeDisabled();
  });

  it("stays explicitly unavailable without both clinician-report methods", () => {
    render(<MedicationClinicalReport available />);

    expect(screen.getByRole("button", { name: "Make a report" })).toBeDisabled();
    expect(
      screen.getByText("Reports are made in the ZeitBoard app, not in a preview."),
    ).toBeInTheDocument();
  });

  it("bounds drift graphics and paginates the complete evidence tables", () => {
    const report = medicationClinicalReportFixture();
    const point = report.drift.points[0]!;
    const medicationEvent = report.events[0]!;
    report.drift.points = Array.from({ length: 205 }, (_, index) => ({
      ...point,
      id: `point_${index + 1}`,
      day: `Day ${index + 1}`,
      civilDate: `Date ${index + 1}`,
      onsetLabel: `Onset ${index + 1}`,
      onsetHour: 20 + (index % 20) / 4,
      fitHour: 20 + (index % 20) / 4,
      bandLowHour: 19.75 + (index % 20) / 4,
      bandHighHour: 20.25 + (index % 20) / 4,
    }));
    report.events = Array.from({ length: 101 }, (_, index) => ({
      ...medicationEvent,
      medicationLabel: `Medication event ${index + 1}`,
      civilTime: `Event time ${index + 1}`,
    }));

    const { container } = render(
      <>
        <MedicationReportDrift report={report} />
        <MedicationReportTables report={report} />
      </>,
    );

    expect(container.querySelectorAll(".clinical-drift-point")).toHaveLength(180);
    expect(screen.getByText("Nights 1-100 of 205")).toBeVisible();
    expect(screen.getByText("Onset 1")).toBeInTheDocument();
    expect(screen.queryByText("Onset 101")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Later nights" }));
    expect(screen.getByText("Nights 101-200 of 205")).toBeVisible();
    expect(screen.getByText("Onset 101")).toBeInTheDocument();

    expect(screen.getByText("Doses 1-100 of 101")).toBeVisible();
    expect(screen.queryByText("Medication event 101")).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole("button", { name: "Later doses" }));
    expect(screen.getByText("Doses 101-101 of 101")).toBeVisible();
    expect(screen.getByText("Medication event 101")).toBeInTheDocument();
  });

  // The key drew naps in the colour of a night and every dose as the same bar.
  it("draws each mark in the key as the chart does, and says which days are still to come", () => {
    const report = medicationClinicalReportFixture();
    report.actogram.legend = [
      { kind: "sleep_nap", label: "Recorded nap" },
      { kind: "medication_skipped", label: "Dose skipped" },
      { kind: "context_illness", label: "Illness (self-reported)" },
    ];
    const tonight = { ...report.actogram.rows[0]!, sleep: [], annotations: [], noData: false };
    report.actogram.rows = [{ ...tonight, noData: true, civilDate: "2026-07-20" }, tonight];

    render(<MedicationReportActogram report={report} />);

    const key = (label: string) => screen.getByText(label).querySelector("i");
    expect(key("Recorded nap")).toHaveClass("clinical-sleep-segment");
    expect(key("Recorded nap")).toHaveAttribute("data-kind", "sleep_nap");
    expect(key("Dose skipped")).toHaveClass("clinical-annotation");
    expect(key("Dose skipped")).toHaveTextContent("S");
    expect(key("Illness (self-reported)")).toHaveTextContent("D");
    const rows = within(screen.getByRole("table", { name: /the chart as text/i })).getAllByRole(
      "row",
    );
    expect(rows[1]).toHaveTextContent("No recorded sleep");
    expect(rows[2]).toHaveTextContent("Not yet");
  });

  it("labels an empty drift evidence table without an invalid row range", () => {
    const report = medicationClinicalReportFixture();
    report.drift.points = [];

    render(<MedicationReportDrift report={report} />);

    expect(screen.getByRole("table", { name: "When sleep began" })).toBeVisible();
    expect(screen.queryByText(/1 through 0/)).not.toBeInTheDocument();
  });
});
