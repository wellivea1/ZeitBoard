import type {
  MedicationDefinition,
  MedicationForecastStatus,
  MedicationReminderStatus,
} from "../data/medications";

function forecastStatusLabel(status: MedicationForecastStatus): string {
  switch (status) {
    case "collision":
      return "Some fall in likely sleep";
    case "no_overlap":
      return "None fall in likely sleep";
    case "not_applicable":
      return "No set times";
    default:
      return "Nothing to compare with yet";
  }
}

function reminderLabel(medication: MedicationDefinition): string {
  if (!medication.active) return "No reminders while archived";
  return medication.schedule?.reminderEnabled ? "Reminders on" : "Reminders off";
}

export function MedicationFeasibility({
  medications,
  reminderStatus,
  reminderMessage,
}: {
  medications: MedicationDefinition[];
  reminderStatus: MedicationReminderStatus;
  reminderMessage: string;
}) {
  const scheduled = medications.filter((medication) => medication.schedule !== undefined);
  const total = (count: "collisionCount" | "coveredCount" | "outsideHorizonCount") =>
    scheduled.reduce((sum, medication) => sum + (medication.schedule?.forecast[count] ?? 0), 0);

  return (
    // Occasional reading, so it opens on request. The summary still says
    // whether any set time lands in likely sleep.
    <details className="medication-feasibility" aria-labelledby="medication-feasibility-title">
      <summary>
        <h2 id="medication-feasibility-title">Your set times beside your sleep</h2>
        <span>
          {scheduled.length === 0
            ? "No set times"
            : total("coveredCount") === 0
              ? "Nothing to compare with yet"
              : `${total("collisionCount") || "None"} in likely sleep ${
                  total("outsideHorizonCount") > 0
                    ? "as far as the forecast reaches"
                    : "in the next 14 days"
                }`}
        </span>
      </summary>

      <div className="medication-reminder-state" data-status={reminderStatus}>
        <strong>Reminders</strong>
        <span>{reminderMessage}</span>
      </div>

      {scheduled.length === 0 ? (
        <div className="medication-feasibility-empty">
          <strong>No medication has set times yet</strong>
          <p>Use Schedule on a medication to see its times beside your likely sleep.</p>
        </div>
      ) : (
        <div className="medication-feasibility-list">
          {scheduled.map((medication) => {
            const schedule = medication.schedule!;
            const forecast = schedule.forecast;
            // Only a clock change makes this column say anything.
            const clockChange = forecast.occurrences.some((occurrence) => occurrence.dstNote);
            return (
              <article key={medication.medicationId} data-forecast={forecast.status}>
                <header className="medication-feasibility-record-header">
                  <div>
                    <strong>{medication.label}</strong>
                    <span>{schedule.summary}</span>
                  </div>
                  <div>
                    <span>{forecastStatusLabel(forecast.status)}</span>
                    <small>{reminderLabel(medication)}</small>
                  </div>
                </header>

                {medication.clinicianRule && medication.clinicianRuleAttribution && (
                  <div className="medication-clinician-rule">
                    <span>{medication.clinicianRuleAttribution}</span>
                    <blockquote>{medication.clinicianRule}</blockquote>
                  </div>
                )}

                <div className="medication-forecast-summary">
                  <p>{forecast.message}</p>
                  <dl>
                    <div>
                      <dt>Within the forecast</dt>
                      <dd>{forecast.coveredCount}</dd>
                    </div>
                    <div>
                      <dt>In likely sleep</dt>
                      <dd>{forecast.collisionCount}</dd>
                    </div>
                    <div>
                      <dt>After the forecast</dt>
                      <dd>{forecast.outsideHorizonCount}</dd>
                    </div>
                    <div>
                      <dt>Forecast ends</dt>
                      <dd>{forecast.coverageLabel ?? "Not known"}</dd>
                    </div>
                  </dl>
                </div>

                {forecast.occurrences.length > 0 && (
                  <div
                    className="medication-forecast-table-wrap"
                    role="region"
                    aria-label={`The next doses of ${medication.label}`}
                    tabIndex={0}
                  >
                    <table className="medication-forecast-table">
                      <thead>
                        <tr>
                          <th scope="col">Set for</th>
                          <th scope="col">Beside your sleep</th>
                          {clockChange && <th scope="col">Clock change</th>}
                        </tr>
                      </thead>
                      <tbody>
                        {forecast.occurrences.map((occurrence) => (
                          <tr
                            key={`${occurrence.at}-${occurrence.civilTime}`}
                            data-status={occurrence.status}
                          >
                            <td>
                              <time dateTime={occurrence.at}>{occurrence.civilLabel}</time>
                            </td>
                            <td>{occurrence.context}</td>

                            {clockChange && <td>{occurrence.dstNote ?? "No clock change"}</td>}
                          </tr>
                        ))}
                      </tbody>
                    </table>
                  </div>
                )}

                {forecast.gaps.length > 0 && (
                  <div className="medication-schedule-gaps" aria-label="Times the clocks skip">
                    {forecast.gaps.map((gap) => (
                      <div key={`${gap.civilDate}-${gap.civilTime}`}>
                        <strong>{gap.civilLabel}</strong>
                        <span>{gap.message}</span>
                      </div>
                    ))}
                  </div>
                )}
              </article>
            );
          })}
        </div>
      )}
    </details>
  );
}
