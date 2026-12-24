import { fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SharingScreen } from "./SharingScreen";

afterEach(() => {
  delete (globalThis as { go?: unknown }).go;
  vi.restoreAllMocks();
});

const activeLink = {
  profileId: "prof_abc123",
  label: "Mum",
  state: "active",
  stateLabel: "Working now",
  createdLabel: "Created Aug 1, 2026",
  expiresLabel: "Expires Sep 1, 2026",
  grants: { wakingWindows: true, allowRequests: true, allowMessages: false },
  grantSummary: "Shows when you are likely awake; can ask for a time",
  access: [
    {
      event: "availability_read",
      label: "Opened the page",
      count: 4,
      lastLabel: "last Aug 3, 9:12 AM",
    },
  ],
};

function connected(overrides: Record<string, unknown> = {}) {
  return {
    status: "ok",
    disclosure:
      "Anyone with this link and passcode can see broad windows when you are likely awake.",
    links: [activeLink],
    minPasscodeLength: 6,
    maxDays: 90,
    ...overrides,
  };
}

function mount(app: Record<string, unknown>) {
  (globalThis as { go?: unknown }).go = { main: { App: app } };
}

describe("SharingScreen", () => {
  it("previews the recipient's page from the server, without its links or scripts", async () => {
    const preview = vi.fn(async (input: { profileId: string }) => ({
      status: "ok",
      profileId: input.profileId,
      state: "active",
      html:
        '<div class="page"><header class="masthead">Availability</header><main>' +
        '<h1 class="lead">Likely awake now</h1>' +
        '<a class="button" href="/p/secret-token/requests">Ask for a time</a>' +
        '<img src="x" onerror="window.__previewRan = true"><script>window.__previewRan = true</script>' +
        "</main></div>",
      stylesheet:
        ':root, :host { --ink: #221f1a; } .x { background: url("https://example.test/p.png"); }',
    }));
    mount({ GetBackendShareLinks: async () => connected(), PreviewBackendShareLink: preview });
    const { container } = render(<SharingScreen />);

    fireEvent.click(await screen.findByRole("button", { name: "Preview what Mum sees" }));
    await waitFor(() => expect(preview).toHaveBeenCalledWith({ profileId: "prof_abc123" }));
    const figure = await screen.findByRole("figure", { name: "What Mum sees" });
    const host = container.querySelector(".share-preview-page");
    await waitFor(() => expect(host?.shadowRoot?.textContent).toContain("Likely awake now"));
    const shadow = host?.shadowRoot as ShadowRoot;
    expect(shadow.innerHTML).toContain("Ask for a time");
    for (const banned of ["href", "<img", "onerror", "<script", "url("]) {
      expect(shadow.innerHTML).not.toContain(banned);
    }
    expect((window as { __previewRan?: boolean }).__previewRan).toBeUndefined();
    expect(within(figure).getByText(/Nothing here is recorded as a visit/)).toBeVisible();

    fireEvent.click(screen.getByRole("button", { name: "Hide what Mum sees" }));
    expect(screen.queryByRole("figure", { name: "What Mum sees" })).toBeNull();
  });

  // The defect this slice closes: the screen claimed the system could not do
  // something it had been able to do since P5-a. Honest about the user's
  // experience, wrong about the system — and that is the worse way round.
  it("no longer claims link creation is unbuilt", async () => {
    mount({ GetBackendShareLinks: async () => connected() });
    render(<SharingScreen />);

    await screen.findByText("Mum");
    expect(screen.queryByText(/not connected in this build/i)).toBeNull();
    expect(screen.queryByText("Example only")).toBeNull();
    expect(screen.getByText("One link is working right now")).toBeVisible();
  });

  // "Sync is off" and "your server's portal is off" are different problems with
  // different fixes, and the screen has to say which.
  it.each([
    ["off", "Connect it in Settings"],
    ["unavailable", "Turn shared pages on there"],
  ])("distinguishes the %s state", async (status, message) => {
    mount({
      GetBackendShareLinks: async () => ({
        status,
        message: `Sharing runs on your own server. ${message}.`,
        disclosure: "",
        links: [],
        minPasscodeLength: 6,
        maxDays: 90,
      }),
    });
    render(<SharingScreen />);

    expect(await screen.findByText(new RegExp(message, "i"))).toBeVisible();
    // No create form when there is nowhere to create it.
    expect(screen.queryByRole("button", { name: "Create link" })).toBeNull();
  });

  // Exposure gate item 7: an owner must not be able to create a link without
  // having seen what it reveals.
  it("shows the disclosure above the create button", async () => {
    mount({ GetBackendShareLinks: async () => connected() });
    const { container } = render(<SharingScreen />);

    const disclosure = await screen.findByRole("note");
    const button = screen.getByRole("button", { name: "Create link" });
    expect(container).toContainElement(disclosure);
    expect(disclosure.compareDocumentPosition(button) & Node.DOCUMENT_POSITION_FOLLOWING).not.toBe(
      0,
    );
  });

  // The server keeps only a hash of the address, so this is genuinely the one
  // and only showing and the screen must say so.
  it("says the new link cannot be shown again", async () => {
    const create = vi.fn(async () => ({
      status: "ok",
      linkUrl: "https://share.example.test/p/opaque-token",
      expiresLabel: "Expires Sep 1, 2026",
      links: connected(),
    }));
    mount({ GetBackendShareLinks: async () => connected(), CreateBackendShareLink: create });
    render(<SharingScreen />);

    fireEvent.change(await screen.findByLabelText(/Name/), { target: { value: "Clinician" } });
    fireEvent.change(screen.getByLabelText(/Passcode/), { target: { value: "long-enough" } });
    fireEvent.click(screen.getByRole("button", { name: "Create link" }));

    expect(await screen.findByText(/cannot be shown again/i)).toBeVisible();
    expect(screen.getByText("https://share.example.test/p/opaque-token")).toBeVisible();
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({ label: "Clinician", passcode: "long-enough" }),
    );
  });

  // Revoking stops access. Erasing removes the record that the link existed,
  // and must not be reachable by the same single click.
  it("asks for DELETE before erasing the record", async () => {
    const erase = vi.fn(async () => connected({ links: [] }));
    mount({ GetBackendShareLinks: async () => connected(), EraseBackendShareLink: erase });
    render(<SharingScreen />);

    fireEvent.click(await screen.findByRole("button", { name: "Delete record" }));
    const panel = screen.getByRole("group", { name: /Delete the record of Mum/ });
    const confirm = within(panel).getByRole("button", { name: "Delete record" });
    expect(confirm).toBeDisabled();

    fireEvent.change(within(panel).getByLabelText("Type DELETE to confirm"), {
      target: { value: "wrong" },
    });
    expect(confirm).toBeDisabled();

    fireEvent.change(within(panel).getByLabelText("Type DELETE to confirm"), {
      target: { value: "DELETE" },
    });
    expect(confirm).toBeEnabled();
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(erase).toHaveBeenCalledWith({
        profileId: "prof_abc123",
        confirmation: "prof_abc123",
      }),
    );
  });

  it("revokes without a confirmation step", async () => {
    const revoke = vi.fn(async () =>
      connected({ links: [{ ...activeLink, state: "revoked", stateLabel: "Revoked" }] }),
    );
    mount({ GetBackendShareLinks: async () => connected(), RevokeBackendShareLink: revoke });
    render(<SharingScreen />);

    fireEvent.click(await screen.findByRole("button", { name: "Revoke" }));
    await waitFor(() => expect(revoke).toHaveBeenCalledWith({ profileId: "prof_abc123" }));
    expect(await screen.findByText("Revoked")).toBeVisible();
  });

  // Messages belong to a request: the grant says so, and it cannot be given
  // to a link that takes no requests.
  // What the grant reveals is said before it can be ticked (ADR-0058), and the
  // choice reaches the server.
  it("says what showing skipped doses reveals, and sends the choice", async () => {
    const create = vi.fn(async () => ({
      status: "ok",
      linkUrl: "https://share.example.test/p/opaque-token",
      links: connected(),
    }));
    mount({ GetBackendShareLinks: async () => connected(), CreateBackendShareLink: create });
    render(<SharingScreen />);

    const doses = await screen.findByRole("checkbox", { name: /doses you log as skipped/ });
    expect(doses).not.toBeChecked();
    expect(screen.getByText(/that you take a medication.*Never which one/)).toBeVisible();
    // What no choice here would show stays in view beside the choices.
    expect(screen.getByText(/^Never shown: your medications by name, diagnoses/)).toBeVisible();

    fireEvent.change(screen.getByLabelText(/Name/), { target: { value: "My sister" } });
    fireEvent.change(screen.getByLabelText(/Passcode/), { target: { value: "long-enough" } });
    fireEvent.click(doses);
    fireEvent.click(screen.getByRole("button", { name: "Create link" }));
    await screen.findByText(/cannot be shown again/i);
    expect(create).toHaveBeenCalledWith(
      expect.objectContaining({
        grants: expect.objectContaining({ wakingWindows: true, skippedDoses: true }),
      }),
    );
  });

  it("offers messages only with requests", async () => {
    mount({ GetBackendShareLinks: async () => connected() });
    render(<SharingScreen />);
    const messages = await screen.findByRole("checkbox", {
      name: /Write to you about a time they asked for/,
    });
    const requests = screen.getByRole("checkbox", { name: /Ask you for a time/ });
    expect(messages).toBeDisabled();
    fireEvent.click(requests);
    expect(messages).toBeEnabled();
    fireEvent.click(messages);
    fireEvent.click(requests);
    expect(messages).not.toBeChecked();
    expect(messages).toBeDisabled();
  });
});
