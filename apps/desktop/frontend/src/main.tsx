import { StrictMode } from "react";
import { createRoot } from "react-dom/client";

import App from "./App";
import { addingAddress, addingService } from "./data/adding";
import { connectDesktop } from "./data/desktopRuntime";
import { AddingPage } from "./screens/AddingPage";
import { AppearanceProvider } from "./theme/AppearanceProvider";
import { loadAndApplyReducedStimulation } from "./theme/reducedStimulation";
import { loadAndApplyTheme } from "./theme/theme";
import "./styles/fonts.css";
import "./styles.css";
import "./styles/outlook.css";
import "./styles/overview.css";
import "./styles/rhythm.css";
import "./styles/rhythm-markers.css";
import "./styles/settings.css";
import "./styles/setup.css";
import "./styles/tasks.css";
import "./styles/data-sources.css";
import "./styles/sharing.css";
import "./styles/calendar.css";
import "./styles/week.css";
import "./styles/weeks-ahead.css";
import "./styles/assistant.css";
import "./styles/assistant-answers.css";
import "./styles/medications.css";
import "./styles/medication-report.css";
import "./styles/medication-schedules.css";
import "./styles/adding.css";

loadAndApplyTheme();
loadAndApplyReducedStimulation();

const root = document.getElementById("root");

if (!root) throw new Error("Application root is missing");

// A downloaded ZeitBoard on Linux first offers to add itself. That window has a
// service of its own behind it, and knows nothing of what is recorded.
const adding = window.location.hash === addingAddress;

const show = () =>
  createRoot(root).render(
    <StrictMode>
      {adding ? (
        <AddingPage />
      ) : (
        <AppearanceProvider>
          <App />
        </AppearanceProvider>
      )}
    </StrictMode>,
  );

// The first screen reads the app at once, so the way to it comes first.
void connectDesktop(undefined, undefined, adding ? addingService : undefined).then(show, show);
