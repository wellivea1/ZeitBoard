import { JoinServer } from "../../components/JoinServer";
import { notifyDevicesChanged } from "../../data/devices";

/** For someone who already has a ZeitBoard elsewhere. */
export function AlreadyUse({ onJoined }: { onJoined: () => void }) {
  return (
    <div className="already-use">
      <section aria-labelledby="already-computer">
        <h2 id="already-computer">On another computer</h2>
        <p>Bring everything here from it, and keep the two in step.</p>
        <ol className="setup-steps">
          <li>
            <span>On that computer, open Settings, then Devices.</span>
          </li>
          <li>
            <span>Choose Add a phone or computer, then Type a code instead.</span>
          </li>
          <li>
            <span>Type its code here.</span>
          </li>
        </ol>
        <JoinServer
          verb="Join"
          onJoined={() => {
            notifyDevicesChanged();
            onJoined();
          }}
        />
      </section>
    </div>
  );
}
