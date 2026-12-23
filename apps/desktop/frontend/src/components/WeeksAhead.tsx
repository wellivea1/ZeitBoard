import { useState } from "react";
import { calendarDataChangedEvent } from "../data/calendar";
import { sleepDataChangedEvent } from "../data/sleepDataEvents";
import {
  loadWeeksAhead,
  type BookedFit,
  type DayAhead,
  type DayFit,
  type HourSpan,
} from "../data/weeksAhead";
import { useLoaded } from "../state/useLoaded";
import { appLocale } from "../utils/appLocale";
import { axisHour, momentInSentence } from "../utils/relativeTime";
import { Loading } from "./Loading";

// Which week to book something in. Each day is a row from midnight to midnight,
// so a drifting sleep reads as a band crossing the page, and the hours asked
// about stand in it as an outlined box: where the band is clear of the box, the
// day fits. The words beside each row say the same.

const fitWords: Record<DayFit, string> = {
  awake: "",
  part: "",
  unsure: "Could go either way",
  asleep: "Likely asleep",
  closed: "Closed",
};

const bookedWords: Record<BookedFit, string> = {
  awake: "You are likely to be awake.",
  unsure: "It could go either way.",
  asleep: "You are likely to be asleep then.",
};

const place = (span: HourSpan) => ({
  left: `${(span.fromHour / 24) * 100}%`,
  width: `${((span.toHour - span.fromHour) / 24) * 100}%`,
});

const dateOf = (civilDate: string) => new Date(`${civilDate}T12:00:00`);
const dayName = (civilDate: string) =>
  dateOf(civilDate).toLocaleDateString(appLocale, { weekday: "short", day: "numeric" });
const monthName = (civilDate: string) =>
  dateOf(civilDate).toLocaleDateString(appLocale, { month: "long" });

function DayRow({ day, first }: { day: DayAhead; first: boolean }) {
  // The month is said where it begins, as a calendar page does.
  const month = first || day.civilDate.endsWith("-01") ? monthName(day.civilDate) : "";
  return (
    <li className="ahead-row" data-fit={day.fit} data-week={day.weekday === 1 || undefined}>
      <span className="ahead-date">
        {month && <strong>{month} </strong>}
        {dayName(day.civilDate)}
      </span>
      <span className="ahead-track" aria-hidden="true">
        {day.bands.map((band) => (
          <i
            className="ahead-band"
            data-kind={band.kind}
            style={place(band)}
            key={`${band.kind}${band.fromHour}`}
          />
        ))}
        {day.open.map((open) => (
          <i className="ahead-open" style={place(open)} key={`open${open.fromHour}`} />
        ))}
        {day.events.map((event) => (
          <i
            className="ahead-event"
            style={place(event)}
            title={event.title}
            key={`${event.title}${event.fromHour}`}
          />
        ))}
      </span>
      <span className="ahead-words">{day.awakeLabel ?? fitWords[day.fit]}</span>
    </li>
  );
}

function Legend({ days, hoursLabel }: { days: DayAhead[]; hoursLabel: string }) {
  return (
    <p className="ahead-legend" aria-hidden="true">
      <span data-key="asleep">Likely asleep</span>
      <span data-key="uncertain">Could go either way</span>
      {days.some((day) => day.open.length > 0) && <span data-key="open">{hoursLabel}</span>}
      {days.some((day) => day.events.length > 0) && <span data-key="event">In your calendar</span>}
    </p>
  );
}

/**
 * Days from midnight to midnight, one under another. Compact is for a narrow
 * column, such as under an assistant's answer: the words beside each row are
 * then only for whoever does not see the rows.
 */
export function DayStrips({
  days,
  hoursLabel = "The hours to fit",
  compact = false,
}: {
  days: DayAhead[];
  hoursLabel?: string;
  compact?: boolean;
}) {
  return (
    <div className="ahead-strips" data-compact={compact || undefined}>
      <div className="ahead-axis" aria-hidden="true">
        {[0, 6, 12, 18, 24].map((hour) => (
          <span key={hour} style={{ left: `${(hour / 24) * 100}%` }}>
            {axisHour(hour)}
          </span>
        ))}
      </div>
      <ol className="ahead-days" aria-label="Each day, and when you are likely to be awake">
        {days.map((day, index) => (
          <DayRow day={day} first={index === 0 && !compact} key={day.civilDate} />
        ))}
      </ol>
      <Legend days={days} hoursLabel={hoursLabel} />
    </div>
  );
}

export function WeeksAhead() {
  const [hoursId, setHoursId] = useState("");
  const { data } = useLoaded(() => loadWeeksAhead(hoursId), {
    events: [sleepDataChangedEvent, calendarDataChangedEvent],
    expires: true,
    key: hoursId,
  });
  if (!data) return <Loading />;
  if (data.status === "unavailable") {
    return (
      <section className="empty-state" aria-labelledby="ahead-title">
        <h2 id="ahead-title">The weeks ahead are not known yet</h2>
        <p>{data.message}</p>
      </section>
    );
  }
  return (
    <section className="weeks-ahead" aria-labelledby="ahead-title">
      <div className="ahead-head">
        <h2 id="ahead-title" className="sr-only">
          Weeks ahead
        </h2>
        <label>
          Hours to fit
          <select value={data.hoursId} onChange={(event) => setHoursId(event.target.value)}>
            {data.choices.map((choice) => (
              <option value={choice.id} key={choice.id}>
                {choice.name}
              </option>
            ))}
            <option value="any">Any time of day</option>
          </select>
        </label>
        <a href="#/settings/reaching">Add a place and its hours</a>
      </div>
      <p className="ahead-summary" aria-live="polite">
        {data.summary}
      </p>
      {data.booked.length > 0 && (
        <div className="ahead-booked">
          <h3 className="section-title">Already in your calendar</h3>
          <ul>
            {data.booked.map((event) => (
              <li data-fit={event.fit} key={`${event.title}${event.startAt}`}>
                <strong>{event.title}</strong>,{" "}
                {momentInSentence(new Date(event.startAt), new Date())}. {bookedWords[event.fit]}
              </li>
            ))}
          </ul>
        </div>
      )}
      <DayStrips days={data.days} />
      {data.reach && <p className="ahead-note">{data.reach}</p>}
      <p className="ahead-note">{data.basis}</p>
    </section>
  );
}
