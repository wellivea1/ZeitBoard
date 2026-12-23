import { useState } from "react";
import {
  canSaveClaudePackages,
  saveClaudeExtension,
  saveClaudeSkill,
  type SavedPackage,
} from "../../data/claudePackages";

// Two files that add ZeitBoard to Claude (ADR-0061). Where the data goes once
// they are used is said here, before either is saved.

export function ClaudePackagesCard() {
  const available = canSaveClaudePackages();
  const [busy, setBusy] = useState(false);
  const [status, setStatus] = useState("");
  const [error, setError] = useState("");

  const run = async (save: () => Promise<SavedPackage>, next: string) => {
    setBusy(true);
    setStatus("");
    setError("");
    try {
      const saved = await save();
      if (saved.saved) setStatus(`Saved ${saved.fileName}. ${next}`);
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : "It could not be saved.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <section className="data-control-card" aria-labelledby="claude-packages-title">
      <div>
        <h3 id="claude-packages-title">Use ZeitBoard with Claude</h3>
        <p>The extension connects the two, and the skill tells Claude how to use ZeitBoard.</p>
      </div>
      <p className="settings-copy">
        What Claude reads from ZeitBoard goes to Anthropic, under your Anthropic account.
      </p>
      <div className="claude-package-actions">
        <button
          type="button"
          className="button secondary"
          disabled={!available || busy}
          onClick={() =>
            void run(saveClaudeExtension, "Open it to add ZeitBoard to Claude Desktop.")
          }
        >
          Save the Claude Desktop extension
        </button>
        <button
          type="button"
          className="button secondary"
          disabled={!available || busy}
          onClick={() =>
            void run(
              saveClaudeSkill,
              "Add it to your skills in Claude's settings, or unpack it into Claude Code's skills folder.",
            )
          }
        >
          Save the skill
        </button>
      </div>
      {!available && <p>Saving them needs the ZeitBoard app.</p>}
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {status && (
        <p className="form-status" role="status">
          {status}
        </p>
      )}
    </section>
  );
}
