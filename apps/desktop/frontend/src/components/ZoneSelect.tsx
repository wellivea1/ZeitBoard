import { timeZones } from "../data/reachingHours";

// A time zone, chosen by the place people know it by. The list holds what this
// computer knows, its own first.

const place = (zone: string) => zone.slice(zone.lastIndexOf("/") + 1).replace(/_/g, " ");

let known: { zone: string; label: string }[] | undefined;

function choices() {
  if (known) return known;
  const zones = timeZones();
  const shared = new Set<string>();
  const seen = new Set<string>();
  for (const zone of zones) (seen.has(place(zone)) ? shared : seen).add(place(zone));
  const [own, ...others] = zones.map((zone) => ({
    zone,
    // Two places of one name are told apart by the region.
    label: shared.has(place(zone))
      ? `${place(zone)}, ${zone.slice(0, zone.indexOf("/"))}`
      : place(zone),
  }));
  others.sort((one, other) => one.label.localeCompare(other.label));
  known = own ? [own, ...others] : others;
  return known;
}

export function ZoneSelect({
  value,
  onChange,
  ...field
}: {
  id?: string;
  "aria-label"?: string;
  "aria-describedby"?: string;
  value: string;
  disabled?: boolean;
  onChange: (zone: string) => void;
}) {
  const zones = choices();
  return (
    <select {...field} value={value} onChange={(event) => onChange(event.target.value)}>
      {value && !zones.some((choice) => choice.zone === value) && (
        <option value={value}>{place(value)}</option>
      )}
      {zones.map((choice) => (
        <option key={choice.zone} value={choice.zone}>
          {choice.label}
        </option>
      ))}
    </select>
  );
}
