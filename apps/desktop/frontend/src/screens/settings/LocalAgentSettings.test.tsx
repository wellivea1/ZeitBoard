import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import type { LocalAgentStatus } from "../../data/localAgent";
import { LocalAgentSettings } from "./LocalAgentSettings";

const readyStatus: LocalAgentStatus = {
  schemaVersion: "v1",
  mode: "desktop_local",
  running: true,
  endpoint: "http://127.0.0.1:43123/mcp",
  message: "Ready for another assistant to connect.",
  backendProposalsAvailable: false,
  localStoreAvailable: true,
  appearanceStatus: "ready",
};

const whatTheySee = () => fireEvent.click(screen.getByRole("button", { name: "What they see" }));

describe("LocalAgentSettings", () => {
  it("does not say where the connection stands until it is known", () => {
    render(<LocalAgentSettings status={null} error="" />);
    expect(screen.getByText("Checking…")).toBeInTheDocument();
    expect(screen.queryByText(/Ready|Not running/)).not.toBeInTheDocument();
  });

  it("gives the address, and what an assistant may do and is never given", () => {
    render(<LocalAgentSettings status={readyStatus} error="" />);
    expect(screen.getByText("Ready to connect at http://127.0.0.1:43123/mcp")).toBeInTheDocument();
    expect(screen.queryByText("They are never given")).toBeNull();
    whatTheySee();
    expect(screen.getByText(/only with your own server connected/)).toBeInTheDocument();
    expect(screen.getByText("Your sleep records, night by night.")).toBeInTheDocument();
    expect(screen.queryByText(/token/i)).not.toBeInTheDocument();
  });

  it("shows repair and startup errors explicitly", () => {
    render(
      <LocalAgentSettings
        status={{
          ...readyStatus,
          running: false,
          endpoint: undefined,
          appearanceStatus: "error",
          message: "The endpoint is not running.",
        }}
        error="Could not read desktop-local agent status."
      />,
    );

    expect(screen.getByText("The endpoint is not running.")).toBeInTheDocument();
    expect(screen.queryByText(/Ready to connect/)).toBeNull();
    whatTheySee();
    expect(screen.getByText("Change how ZeitBoard looks. Not just now.")).toBeInTheDocument();
    expect(screen.getByRole("alert")).toHaveTextContent(
      "Could not read desktop-local agent status.",
    );
  });
});
