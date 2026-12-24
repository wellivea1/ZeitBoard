import { useState } from "react";
import { ConnectDevice } from "../../components/ConnectDevice";
import { QRCode } from "../../components/QRCode";
import { loadPhoneApp, openSetupPage, type PhoneApp } from "../../data/setup";
import { useLoaded } from "../../state/useLoaded";
import { usePairing } from "../../state/usePairing";

/** Getting the app onto the phone: a QR Code the phone's own camera reads. */
function GetTheApp({ onNext }: { onNext: () => void }) {
  const { data: app } = useLoaded<PhoneApp | null>(loadPhoneApp, { fallback: () => null });
  return (
    <div className="connect-device">
      {app ? (
        <QRCode drawing={app.qrCode} label="QR Code that opens the download on your phone" />
      ) : (
        <span className="qr-code" aria-hidden="true" />
      )}
      <div>
        <span className="section-kicker">1 of 2</span>
        <h3>Put the app on your phone</h3>
        <p>Scan this QR Code with the phone&apos;s camera. It opens the download.</p>
        <small>
          Android asks before it installs something from outside its store. Allow it for your
          browser, this once.
        </small>
        <div className="setup-actions">
          <button className="button primary" type="button" onClick={onNext}>
            The app is on my phone
          </button>
          <span className="row-words">
            <button
              type="button"
              data-quiet
              onClick={() => void openSetupPage("phone-app").catch(() => undefined)}
            >
              Open the download here
            </button>
          </span>
        </div>
      </div>
    </div>
  );
}

/** Connecting it: a code of its own for this one phone. */
function ConnectIt({ onConnected, onBack }: { onConnected: () => void; onBack: () => void }) {
  const pairing = usePairing(onConnected);
  return (
    <ConnectDevice
      pairing={pairing}
      kicker="2 of 2"
      title="Connect it to this computer"
      scan="In the app, choose Connect to my computer, then scan this QR Code."
      type="In the app, choose Connect to my computer, then Type the code instead."
      waiting="Waiting for your phone"
      end={
        <button type="button" data-quiet onClick={onBack}>
          Back
        </button>
      }
    />
  );
}

export function SetupPhone({ onConnected }: { onConnected: () => void }) {
  const [hasApp, setHasApp] = useState(false);
  return hasApp ? (
    <ConnectIt onConnected={onConnected} onBack={() => setHasApp(false)} />
  ) : (
    <GetTheApp onNext={() => setHasApp(true)} />
  );
}
