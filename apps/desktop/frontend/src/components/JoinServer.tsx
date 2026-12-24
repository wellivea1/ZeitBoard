import { useId, useState } from "react";
import { joinServer, type Devices } from "../data/devices";

/**
 * Joining another ZeitBoard, or a server on its own, by the code it shows. An
 * address is only asked for when both are not on one network.
 */
export function JoinServer({
  verb = "Connect",
  help,
  onJoined,
  onCancel,
}: {
  verb?: string;
  /** Where the code comes from. */
  help?: string;
  onJoined: (devices: Devices) => void;
  onCancel?: () => void;
}) {
  const id = useId();
  const [code, setCode] = useState("");
  const [address, setAddress] = useState("");
  const [elsewhere, setElsewhere] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  // Letters and digits only count, however the code is spaced.
  const complete = code.replace(/[^0-9a-z]/gi, "").length === 16 || code.includes(":");

  const join = () => {
    setBusy(true);
    setError("");
    void joinServer(code, elsewhere ? address : "").then(
      (devices) => {
        setBusy(false);
        onJoined(devices);
      },
      (reason: unknown) => {
        setBusy(false);
        setError(reason instanceof Error ? reason.message : "That did not finish. Try again.");
      },
    );
  };

  return (
    <form
      className="join-server"
      aria-label="Your server's code"
      onSubmit={(event) => {
        event.preventDefault();
        if (complete && !busy) join();
      }}
    >
      <div className="join-code">
        <label htmlFor={`${id}-code`}>Code</label>
        <input
          id={`${id}-code`}
          type="text"
          placeholder="K7QM 2XPD 9RTA VHC4"
          autoComplete="off"
          autoCapitalize="characters"
          spellCheck={false}
          value={code}
          disabled={busy}
          aria-describedby={help ? `${id}-help` : undefined}
          onChange={(event) => setCode(event.target.value)}
        />
        <button className="button primary" type="submit" disabled={busy || !complete}>
          {busy ? "Looking for it…" : verb}
        </button>
        {onCancel && (
          <button className="button ghost" type="button" disabled={busy} onClick={onCancel}>
            Cancel
          </button>
        )}
      </div>
      {elsewhere && (
        <div className="join-code">
          <label htmlFor={`${id}-address`}>Address</label>
          <input
            id={`${id}-address`}
            type="text"
            placeholder="zeitboard.example.com"
            autoComplete="off"
            spellCheck={false}
            value={address}
            disabled={busy}
            onChange={(event) => setAddress(event.target.value)}
          />
        </div>
      )}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      <small id={`${id}-help`}>
        {help} {elsewhere ? "" : "Both have to be on the same network."}
      </small>
      {!elsewhere && (
        <span className="row-words">
          <button type="button" data-quiet onClick={() => setElsewhere(true)}>
            It is not on this network
          </button>
        </span>
      )}
    </form>
  );
}
