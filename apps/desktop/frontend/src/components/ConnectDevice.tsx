import { useState, type ReactNode } from "react";
import type { PairingState } from "../state/usePairing";
import { QRCode } from "./QRCode";

/** Windows has to be told Yes before a phone can reach this computer. */
export function AskSystem({ pairing }: { pairing: PairingState }) {
  const refused = pairing.error !== "";
  return (
    <div className="connect-ask">
      <h3>{refused ? "Windows is keeping your phone out" : "Windows asks you once"}</h3>
      <p>
        {refused
          ? "It was told No when it asked about ZeitBoard. Your phone cannot connect until it is told Yes."
          : "It asks whether ZeitBoard may answer your phone on this network. Choose Yes."}
      </p>
      <button
        className="button primary"
        type="button"
        disabled={pairing.busy}
        onClick={pairing.ask}
      >
        {pairing.busy ? "Waiting for Windows…" : refused ? "Ask Windows again" : "Ask Windows"}
      </button>
    </div>
  );
}

/** Where a firewall that nobody can ask may keep the device out. */
function LetIn({ command }: { command: string }) {
  const [copied, setCopied] = useState(false);
  return (
    <div className="connect-let-in">
      <small>
        If it does not connect, this computer's firewall may be keeping it out. This command lets it
        in, typed into a terminal.
      </small>
      <span className="row-words">
        <code>{command}</code>
        <button
          type="button"
          data-quiet
          onClick={() =>
            void navigator.clipboard?.writeText(command).then(
              () => setCopied(true),
              () => undefined,
            )
          }
        >
          {copied ? "Copied" : "Copy"}
        </button>
      </span>
    </div>
  );
}

/**
 * One new device: a QR Code to scan or a code to type, and whether it has come.
 * What is said beside the code depends on who is expected.
 */
export function ConnectDevice({
  pairing,
  kicker,
  title,
  scan,
  type,
  waiting = "Waiting for the device",
  end,
}: {
  pairing: PairingState;
  /** Where this stands among other steps, over the title. */
  kicker?: string;
  title: string;
  /** What to do with the QR Code, and with the typed code. */
  scan: string;
  type: string;
  waiting?: string;
  /** What else can be done, after the code. */
  end?: ReactNode;
}) {
  const [typed, setTyped] = useState(false);
  const { shown, connected } = pairing;
  if (pairing.blocked) return <AskSystem pairing={pairing} />;
  if (pairing.error) {
    return (
      <div className="connect-ask">
        <p className="form-error" role="alert">
          {pairing.error}
        </p>
        <button className="button secondary" type="button" onClick={pairing.restart}>
          Try again
        </button>
      </div>
    );
  }
  if (connected) {
    return (
      <p className="connect-done" role="status">
        {connected.name} is connected.
      </p>
    );
  }
  return (
    <div className="connect-device">
      {shown ? (
        <QRCode drawing={shown.qrCode} label="QR Code that connects the device" />
      ) : (
        <span className="qr-code" aria-hidden="true" />
      )}
      <div>
        {kicker && <span className="section-kicker">{kicker}</span>}
        <h3>{title}</h3>
        <p>{typed ? type : scan}</p>
        {typed && shown && (
          <p
            className="connect-code"
            aria-label={`Code ${[...shown.code.replaceAll(" ", "")].join(" ")}`}
          >
            {shown.code}
          </p>
        )}
        <small>
          Both have to be on the same network. The {typed ? "code" : "QR Code"} renews itself, so
          take your time.
        </small>
        <p className="connect-waiting" role="status">
          {shown ? waiting : "Making a code…"}
        </p>
        {shown?.letIn && <LetIn command={shown.letIn} />}
        <span className="row-words">
          <button type="button" data-quiet onClick={() => setTyped(!typed)}>
            {typed ? "Show only the QR Code" : "Type a code instead"}
          </button>
          {end}
        </span>
      </div>
    </div>
  );
}
