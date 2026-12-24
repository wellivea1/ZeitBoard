import { useEffect, useRef, useState } from "react";
import { PageHeader } from "../components/AppShell";
import { ScreenTabPanel, ScreenTabs, type ScreenTab } from "../components/ScreenTabs";
import { devicesChangedEvent, loadDevices } from "../data/devices";
import { loadLocalAgentStatus, type LocalAgentStatus } from "../data/localAgent";
import { useLoaded } from "../state/useLoaded";
import { BackupSettings } from "./settings/BackupSettings";
import { UpdateSettings } from "./settings/UpdateSettings";
import { AppearanceSettings } from "./settings/AppearanceSettings";
import { HiddenNotesSettings } from "./settings/HiddenNotesSettings";
import { ActivityCollectionSettings } from "./settings/ActivityCollectionSettings";
import { StartupSettings } from "./settings/StartupSettings";
import { AssistantSettings } from "./settings/AssistantSettings";
import { DevicesSettings } from "./settings/DevicesSettings";
import { LocalAgentSettings } from "./settings/LocalAgentSettings";
import { ReachingHoursSettings } from "./settings/ReachingHoursSettings";
import { ClockSettings } from "./settings/ClockSettings";
import { SettingsGroup } from "./settings/SettingRow";
import { SleepDataSettings } from "./settings/SleepDataSettings";
import { createCoalescedRefresh, type CoalescedRefresh } from "../utils/coalescedRefresh";
import type { SettingsTab } from "../types";

// Settings was one page nine sections long, most of them paragraphs about
// consent and background behaviour. The sections are tabs now, grouped by what
// someone comes here to do, and each opens on something short.
const settingsTabs: ScreenTab<SettingsTab>[] = [
  { id: "display", label: "Display" },
  { id: "reaching", label: "Reaching people" },
  { id: "devices", label: "Devices" },
  { id: "assistant", label: "Assistant" },
  { id: "computer", label: "This computer" },
  { id: "data", label: "Your data" },
];

/** What other programs on this computer may ask, read again while it is shown. */
function useLocalAgent() {
  const [status, setStatus] = useState<LocalAgentStatus | null>(null);
  const [error, setError] = useState("");
  const refreshRef = useRef<CoalescedRefresh | null>(null);
  useEffect(() => {
    const refresh = createCoalescedRefresh(
      loadLocalAgentStatus,
      (next) => {
        setStatus(next);
        setError("");
      },
      (reason) =>
        setError(
          reason instanceof Error
            ? reason.message
            : "This could not be read just now. It is tried again by itself.",
        ),
    );
    refreshRef.current = refresh;
    const requestIfVisible = () => {
      if (document.visibilityState !== "hidden") refresh.request();
    };
    refresh.request();
    const interval = window.setInterval(requestIfVisible, 15_000);
    document.addEventListener("visibilitychange", requestIfVisible);
    window.addEventListener(devicesChangedEvent, requestIfVisible);
    return () => {
      window.clearInterval(interval);
      document.removeEventListener("visibilitychange", requestIfVisible);
      window.removeEventListener(devicesChangedEvent, requestIfVisible);
      refreshRef.current = null;
      refresh.dispose();
    };
  }, []);
  return { status, error };
}

export function SettingsScreen({
  tab = "display",
  onSelect = () => {},
}: { tab?: SettingsTab; onSelect?: (tab: SettingsTab) => void } = {}) {
  const localAgent = useLocalAgent();
  // The assistant runs on the server, so another one has another sign-in.
  const { data: devices } = useLoaded(loadDevices, { events: [devicesChangedEvent] });
  return (
    <>
      <PageHeader
        title="Settings"
        tabs={
          <ScreenTabs
            name="settings"
            label="Settings sections"
            tabs={settingsTabs}
            active={tab}
            onSelect={onSelect}
          />
        }
      />
      <section className="screen-tabbed" aria-label="Settings">
        <ScreenTabPanel name="settings" id="display" active={tab}>
          <div className="settings-stack">
            <SettingsGroup title="Look">
              <AppearanceSettings />
              <ClockSettings />
            </SettingsGroup>
            <HiddenNotesSettings />
          </div>
        </ScreenTabPanel>
        <ScreenTabPanel name="settings" id="reaching" active={tab}>
          <div className="settings-stack">
            <ReachingHoursSettings />
          </div>
        </ScreenTabPanel>
        <ScreenTabPanel name="settings" id="devices" active={tab}>
          <div className="settings-stack">
            <DevicesSettings />
          </div>
        </ScreenTabPanel>
        <ScreenTabPanel name="settings" id="assistant" active={tab}>
          <div className="settings-stack">
            <AssistantSettings syncKey={`${devices?.server ?? ""} ${devices?.serverName ?? ""}`} />
          </div>
        </ScreenTabPanel>
        <ScreenTabPanel name="settings" id="computer" active={tab}>
          <div className="settings-stack">
            <StartupSettings />
            <ActivityCollectionSettings />
            <LocalAgentSettings status={localAgent.status} error={localAgent.error} />
            <UpdateSettings />
          </div>
        </ScreenTabPanel>
        <ScreenTabPanel name="settings" id="data" active={tab}>
          <div className="settings-stack">
            <BackupSettings />
            <SleepDataSettings />
          </div>
        </ScreenTabPanel>
      </section>
    </>
  );
}
