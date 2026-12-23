import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

import type { ShareLinksData, ShareLinksStatus } from "../data/sharing";
import { ShareLinkList } from "./ShareLinkList";

function data(status: ShareLinksStatus): ShareLinksData {
  return { status, disclosure: "", links: [], minPasscodeLength: 8, maxDays: 30 };
}

describe("ShareLinkList", () => {
  // The page's own headline says that nothing is shared, and why.
  it("adds nothing to what the page says when it has no links to list", () => {
    const states: ShareLinksStatus[] = ["off", "unavailable", "error", "ok"];
    for (const status of states) {
      const { container, unmount } = render(
        <ShareLinkList data={data(status)} busy={false} onRevoke={vi.fn()} onErase={vi.fn()} />,
      );
      expect(container).toBeEmptyDOMElement();
      unmount();
    }
  });
});
