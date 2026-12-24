import { useState, type ReactNode } from "react";
import { ConnectDevice } from "../../components/ConnectDevice";
import { JoinServer } from "../../components/JoinServer";
import { loadBackendSyncStatus, syncNow, type BackendSyncStatus } from "../../data/backendSync";
import {
  allowDevices,
  answerDevicesHere,
  devicesChangedEvent,
  leaveServer,
  loadDevices,
  notifyDevicesChanged,
  removeDevice,
  renameDevice,
  serveFromHere,
  type Device,
  type Devices,
} from "../../data/devices";
import { useLoaded } from "../../state/useLoaded";
import { usePairing } from "../../state/usePairing";
import { momentInSentence } from "../../utils/relativeTime";
import { seenWords } from "../../utils/seenWords";
import { SettingRow, SettingsGroup } from "./SettingRow";

// Settings › Devices: one row for each device, this computer first, and what
// can be done about it at its end.

/** What a row is asked to do, one at a time, and how it went. */
interface Doing {
  busy: boolean;
  run: (action: () => Promise<Devices>) => void;
}

const failed = (reason: unknown) =>
  reason instanceof Error ? reason.message : "That did not finish. Try again.";

function RenameRow({
  device,
  doing,
  onClose,
}: {
  device: Device;
  doing: Doing;
  onClose: () => void;
}) {
  const [name, setName] = useState(device.name);
  return (
    <form
      onSubmit={(event) => {
        event.preventDefault();
        if (name.trim() && name.trim() !== device.name)
          doing.run(() => renameDevice(device.id, name));
        onClose();
      }}
    >
      <SettingRow
        title="A name for this computer"
        field={(props) => (
          <>
            <input
              {...props}
              type="text"
              maxLength={80}
              autoFocus
              value={name}
              onChange={(event) => setName(event.target.value)}
            />
            <button className="button primary compact" type="submit" disabled={!name.trim()}>
              Save
            </button>
            <button className="button ghost compact" type="button" onClick={onClose}>
              Cancel
            </button>
          </>
        )}
      />
    </form>
  );
}

/** Asked before something ends that takes a phone in hand to begin again. */
function EndRow({
  question,
  verb,
  busy,
  onEnd,
  onClose,
}: {
  question: string;
  verb: string;
  busy: boolean;
  onEnd: () => void;
  onClose: () => void;
}) {
  return (
    <div className="setting-submit" role="group" aria-label={verb}>
      <span>{question}</span>
      <button className="button primary compact" type="button" disabled={busy} onClick={onEnd}>
        {verb}
      </button>
      <button className="button ghost compact" type="button" disabled={busy} onClick={onClose}>
        Keep it
      </button>
    </div>
  );
}

function DeviceRow({
  device,
  server,
  doing,
}: {
  device: Device;
  server: Devices["server"];
  doing: Doing;
}) {
  const [open, setOpen] = useState(false);
  const close = () => setOpen(false);
  if (device.thisComputer) {
    if (open) return <RenameRow device={device} doing={doing} onClose={close} />;
    return (
      <SettingRow
        title={device.name}
        about={
          server === "here"
            ? "This computer. It keeps the others in step while ZeitBoard runs."
            : "This computer"
        }
      >
        {device.id && (
          <span className="row-words">
            <button type="button" data-quiet disabled={doing.busy} onClick={() => setOpen(true)}>
              Rename
            </button>
          </span>
        )}
      </SettingRow>
    );
  }
  return (
    <>
      <SettingRow title={device.name} about={seenWords(device, new Date())}>
        <span className="row-words">
          <button
            type="button"
            data-quiet
            aria-expanded={open}
            disabled={doing.busy}
            onClick={() => setOpen(!open)}
          >
            Remove
          </button>
        </span>
      </SettingRow>
      {open && (
        <EndRow
          question={`${device.name} keeps what it has, and is no longer kept in step.`}
          verb={`Remove ${device.name}`}
          busy={doing.busy}
          onEnd={() => doing.run(() => removeDevice(device.id))}
          onClose={close}
        />
      )}
    </>
  );
}

function ConnectRow() {
  const pairing = usePairing();
  return (
    <div className="setting-more">
      <ConnectDevice
        pairing={pairing}
        title="Connect it to this ZeitBoard"
        scan="On the phone, choose Connect to my computer, then scan this QR Code."
        type="On the other computer, choose I already use ZeitBoard, then type this code. On a phone, choose Type the code."
      />
      {pairing.connected && (
        <span className="row-words">
          <button type="button" data-quiet onClick={pairing.restart}>
            Connect another
          </button>
        </span>
      )}
    </div>
  );
}

/** A server elsewhere: how it stands, and leaving it. */
function ServerRow({
  devices,
  sync,
  doing,
  onSync,
}: {
  devices: Devices;
  sync: BackendSyncStatus | undefined;
  doing: Doing;
  onSync: () => void;
}) {
  const [leaving, setLeaving] = useState(false);
  return (
    <>
      <SettingRow
        title={devices.serverName || "Your ZeitBoard server"}
        about={`Keeps your devices in step. ${
          sync?.lastSyncAt
            ? `This computer last was ${momentInSentence(new Date(sync.lastSyncAt), new Date())}.`
            : "This computer is getting in step for the first time."
        }`}
      >
        <button
          className="button secondary compact"
          type="button"
          disabled={doing.busy}
          onClick={onSync}
        >
          Sync now
        </button>
        <span className="row-words">
          <button
            type="button"
            data-quiet
            aria-expanded={leaving}
            disabled={doing.busy}
            onClick={() => setLeaving(!leaving)}
          >
            Disconnect
          </button>
        </span>
      </SettingRow>
      {leaving && (
        <EndRow
          question="Everything recorded stays, here and there. This computer is no longer kept in step."
          verb="Disconnect this computer"
          busy={doing.busy}
          onEnd={() => doing.run(leaveServer)}
          onClose={() => setLeaving(false)}
        />
      )}
    </>
  );
}

/** Two versions of one task, which only the owner can choose between. */
function ConflictRow({ count }: { count: number }) {
  if (count === 0) return null;
  return (
    <SettingRow title={`${count} ${count === 1 ? "task has" : "tasks have"} two versions`}>
      <span className="row-words">
        <a href="#/plan/tasks">Choose one in Plan</a>
      </span>
    </SettingRow>
  );
}

function Opening({
  title,
  about,
  words,
  children,
}: {
  title: string;
  about: string;
  words: string;
  children: (close: () => void) => ReactNode;
}) {
  const [open, setOpen] = useState(false);
  return (
    <>
      <SettingRow title={title} about={about}>
        <button
          className="button secondary compact"
          type="button"
          aria-expanded={open}
          onClick={() => setOpen(!open)}
        >
          {open ? "Close" : words}
        </button>
      </SettingRow>
      {open && children(() => setOpen(false))}
    </>
  );
}

/** Joining the server that setup said is on another computer. */
function JoinGroup({ devices, doing }: { devices: Devices; doing: Doing }) {
  return (
    <SettingsGroup title="Your ZeitBoard server">
      <div className="setting-more">
        <JoinServer
          help="On that computer, the Start menu shows a new code any time."
          onJoined={() => undefined}
        />
        {devices.appOnly && (
          <span className="row-words">
            <button
              type="button"
              data-quiet
              disabled={doing.busy}
              onClick={() => doing.run(serveFromHere)}
            >
              Use this computer instead
            </button>
          </span>
        )}
      </div>
    </SettingsGroup>
  );
}

export function DevicesSettings() {
  const { data: devices, reload } = useLoaded(loadDevices, {
    events: [devicesChangedEvent],
    expires: true,
  });
  const { data: sync, set: setSync } = useLoaded(loadBackendSyncStatus, {
    events: [devicesChangedEvent],
    expires: true,
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [message, setMessage] = useState("");

  const doing: Doing = {
    busy,
    run: (action) => {
      setBusy(true);
      setError("");
      setMessage("");
      void action().then(
        () => setBusy(false),
        (reason: unknown) => {
          setBusy(false);
          setError(failed(reason));
          reload();
        },
      );
    },
  };

  const onSync = () => {
    setBusy(true);
    setError("");
    setMessage("");
    void syncNow().then(
      (status) => {
        setBusy(false);
        setSync(status);
        if (status.status !== "error") {
          setMessage(`In step. Sent ${status.pushedCount}, received ${status.pulledCount}.`);
        }
        reload();
      },
      (reason: unknown) => {
        setBusy(false);
        setError(failed(reason));
      },
    );
  };

  if (!devices) {
    return (
      <SettingsGroup title="Your devices">
        <SettingRow title="Checking…" />
      </SettingsGroup>
    );
  }
  const apart = devices.server === "none" && devices.appOnly;
  const problem = devices.problem || (sync?.status === "error" ? sync.lastError : "");
  return (
    <>
      {apart && <JoinGroup devices={devices} doing={doing} />}
      <SettingsGroup title="Your devices">
        {devices.server === "elsewhere" && (
          <ServerRow devices={devices} sync={sync} doing={doing} onSync={onSync} />
        )}
        {problem && (
          <p className="form-error" role="alert">
            {problem}
          </p>
        )}
        {devices.devices.map((device) => (
          <DeviceRow
            key={`${device.id} ${device.name}`}
            device={device}
            server={devices.server}
            doing={doing}
          />
        ))}
        {devices.blocked && (
          <SettingRow
            title="Windows is keeping your devices out"
            about="It was told No when it asked about ZeitBoard, or was never asked."
          >
            <button
              className="button secondary compact"
              type="button"
              disabled={busy}
              onClick={() =>
                doing.run(async () => {
                  await allowDevices();
                  notifyDevicesChanged();
                  return loadDevices();
                })
              }
            >
              {busy ? "Waiting for Windows…" : "Ask Windows again"}
            </button>
          </SettingRow>
        )}
        {devices.unanswered && (
          <SettingRow
            title="Your devices cannot reach this computer here"
            about="It is on a network where none was ever connected, and ZeitBoard says nothing there."
          >
            <button
              className="button secondary compact"
              type="button"
              disabled={busy}
              onClick={() => doing.run(answerDevicesHere)}
            >
              Answer on this network too
            </button>
          </SettingRow>
        )}
        <ConflictRow count={sync?.taskConflictCount ?? 0} />
        {!apart && (
          <Opening
            title="Add a phone or computer"
            about="Shows a QR Code to scan, or a code to type"
            words="Show the QR Code"
          >
            {() => <ConnectRow />}
          </Opening>
        )}
        {error && (
          <p className="form-error" role="alert">
            {error}
          </p>
        )}
        <p className="form-status" role="status" aria-live="polite">
          {message}
        </p>
      </SettingsGroup>
      {devices.server !== "elsewhere" && !apart && (
        <SettingsGroup title="Without this computer">
          <Opening
            title="A ZeitBoard server of your own"
            about={`For a small computer that is always on. It then does what ${devices.devices[0]?.name ?? "this computer"} does now.`}
            words="Connect one"
          >
            {(close) => (
              <div className="setting-more">
                {devices.server === "here" && (
                  <p>
                    Everything here goes to it. Connect your phone again there, and sign in to
                    ChatGPT again.
                  </p>
                )}
                <JoinServer
                  help="Its setup ended with a code. zeitboardd pair shows a new one."
                  onJoined={() => {
                    close();
                    notifyDevicesChanged();
                  }}
                  onCancel={close}
                />
              </div>
            )}
          </Opening>
        </SettingsGroup>
      )}
    </>
  );
}
