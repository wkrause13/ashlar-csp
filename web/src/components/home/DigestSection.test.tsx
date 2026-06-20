import { describe, expect, it, vi, beforeEach, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { DigestSection } from "./DigestSection";
import { api } from "@/api/client";
import type { DigestResponse } from "@/api/types";

vi.mock("@/api/client", () => ({
  api: {
    getDigest: vi.fn(),
    ackSignal: vi.fn(),
    unackSignal: vi.fn(),
    dismissSignal: vi.fn(),
  },
}));

const digest: DigestResponse = {
  accounts: [
    {
      companyId: "c1",
      companyName: "Acme Corp",
      worstSeverity: "critical",
      signals: [
        {
          type: "churn_interaction",
          id: "i1",
          occurredAt: new Date().toISOString(),
          title: "competitor_preference",
          severity: "critical",
          companyId: "c1",
          companyName: "Acme Corp",
        },
      ],
    },
  ],
  acknowledged: [],
};

function renderSection() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <DigestSection />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("DigestSection", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("renders account cards and the unacknowledged count", async () => {
    (api.getDigest as Mock).mockResolvedValue(digest);

    renderSection();

    await waitFor(() => {
      expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    });
    expect(screen.getByText(/1 unacknowledged signal\b/)).toBeInTheDocument();
  });

  it("shows the caught-up empty state when there are no signals", async () => {
    (api.getDigest as Mock).mockResolvedValue({
      accounts: [],
      acknowledged: [],
    } satisfies DigestResponse);

    renderSection();

    await waitFor(() => {
      expect(screen.getByText("You're caught up")).toBeInTheDocument();
    });
  });

  it("optimistically removes a signal on acknowledge", async () => {
    (api.getDigest as Mock).mockResolvedValue(digest);
    // Keep the ack in flight so onSettled's invalidation/refetch does not
    // restore the card before we assert the optimistic removal.
    (api.ackSignal as Mock).mockReturnValue(new Promise(() => {}));

    renderSection();

    await waitFor(() => {
      expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    });

    await userEvent.click(
      screen.getByRole("button", { name: /acknowledge/i }),
    );

    // The card disappears immediately (optimistic), before the ack resolves.
    await waitFor(() => {
      expect(screen.queryByText("Acme Corp")).not.toBeInTheDocument();
    });
    expect(api.ackSignal).toHaveBeenCalledWith("churn_interaction", "i1");
  });

  it("optimistically removes a signal on not-applicable (dismiss)", async () => {
    (api.getDigest as Mock).mockResolvedValue(digest);
    // Keep the dismiss call in flight so onSettled's invalidation does not
    // restore the card before we assert the optimistic removal.
    (api.dismissSignal as Mock).mockReturnValue(new Promise(() => {}));

    renderSection();

    await waitFor(() => {
      expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    });

    await userEvent.click(
      screen.getByRole("button", { name: /not applicable/i }),
    );

    // The card disappears immediately (optimistic), before the call resolves.
    await waitFor(() => {
      expect(screen.queryByText("Acme Corp")).not.toBeInTheDocument();
    });
    expect(api.dismissSignal).toHaveBeenCalledWith("churn_interaction", "i1");
  });

  it("rolls back the optimistic removal when acknowledge fails", async () => {
    (api.getDigest as Mock).mockResolvedValue(digest);
    (api.ackSignal as Mock).mockRejectedValue(new Error("boom"));

    renderSection();

    await waitFor(() => {
      expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    });

    await userEvent.click(
      screen.getByRole("button", { name: /acknowledge/i }),
    );

    // The card is optimistically removed, then onError restores
    // context.previous once the rejection settles, so "Acme Corp" reappears.
    expect(await screen.findByText("Acme Corp")).toBeInTheDocument();
    expect(api.ackSignal).toHaveBeenCalledWith("churn_interaction", "i1");
  });
});
