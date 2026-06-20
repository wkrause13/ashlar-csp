import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import { AccountSignalGroup } from "./AccountSignalGroup";
import type { DigestAccount } from "@/api/types";

const mockNavigate = vi.fn();
vi.mock("react-router-dom", async (importOriginal) => {
  const actual = await importOriginal<typeof import("react-router-dom")>();
  return { ...actual, useNavigate: () => mockNavigate };
});

const account: DigestAccount = {
  companyId: "c1",
  companyName: "Acme Corp",
  worstSeverity: "critical",
  signals: [
    {
      type: "churn_interaction",
      id: "i1",
      occurredAt: new Date().toISOString(),
      title: "competitor_preference, formal_evaluation",
      evidence: "We're evaluating CompetitorX next quarter",
      severity: "critical",
      score: 0.85,
      companyId: "c1",
      companyName: "Acme Corp",
    },
    {
      type: "support_ticket",
      id: "42",
      occurredAt: new Date().toISOString(),
      title: "Prod gateway down",
      severity: "high",
      link: "https://example.zendesk.com/tickets/42",
      companyId: "c1",
      companyName: "Acme Corp",
    },
  ],
};

const escalationAccount: DigestAccount = {
  companyId: "c2",
  companyName: "Globex",
  worstSeverity: "high",
  signals: [
    {
      type: "escalation",
      id: "e1",
      occurredAt: new Date().toISOString(),
      title: "Exec escalation: renewal at risk",
      severity: "high",
      companyId: "c2",
      companyName: "Globex",
    },
  ],
};

function renderCard(
  acct: DigestAccount = account,
  onAck = vi.fn(),
  onDismiss = vi.fn(),
) {
  render(
    <MemoryRouter>
      <AccountSignalGroup account={acct} onAck={onAck} onDismiss={onDismiss} />
    </MemoryRouter>,
  );
  return { onAck, onDismiss };
}

describe("AccountSignalGroup", () => {
  beforeEach(() => mockNavigate.mockClear());

  it("renders company name and all signals", () => {
    renderCard();
    expect(screen.getByText("Acme Corp")).toBeInTheDocument();
    expect(screen.getByText(/competitor_preference/)).toBeInTheDocument();
    expect(screen.getByText("Prod gateway down")).toBeInTheDocument();
  });

  it("fires onAck with signal identity", () => {
    const { onAck } = renderCard();
    const ackButtons = screen.getAllByRole("button", { name: /acknowledge/i });
    fireEvent.click(ackButtons[0]);
    expect(onAck).toHaveBeenCalledWith("churn_interaction", "i1");
  });

  it("shows a not-applicable action on every signal", () => {
    renderCard();
    // Both the churn and the support_ticket signal get a 👎 button now.
    expect(
      screen.getAllByRole("button", { name: /not applicable/i }),
    ).toHaveLength(2);
  });

  it("fires onDismiss with signal identity", () => {
    const { onDismiss } = renderCard();
    const dismissButtons = screen.getAllByRole("button", {
      name: /not applicable/i,
    });
    // Second signal in the account is the support ticket (id "42").
    fireEvent.click(dismissButtons[1]);
    expect(onDismiss).toHaveBeenCalledWith("support_ticket", "42");
  });

  it("navigates to the sentiment view when a churn signal title is clicked", () => {
    renderCard();
    fireEvent.click(screen.getByText(/competitor_preference/));
    expect(mockNavigate).toHaveBeenCalledWith("/accounts/c1/sentiment");
  });

  it("opens the ticket link in a new tab when a support_ticket signal is clicked", () => {
    const openSpy = vi.spyOn(window, "open").mockImplementation(() => null);
    try {
      renderCard();
      fireEvent.click(screen.getByText("Prod gateway down"));
      expect(openSpy).toHaveBeenCalledWith(
        "https://example.zendesk.com/tickets/42",
        "_blank",
        "noopener,noreferrer",
      );
    } finally {
      openSpy.mockRestore();
    }
  });

  it("renders a not-applicable button for escalation signals and navigates to overview", () => {
    const { onDismiss } = renderCard(escalationAccount);
    const dismissButton = screen.getByRole("button", { name: /not applicable/i });
    fireEvent.click(dismissButton);
    expect(onDismiss).toHaveBeenCalledWith("escalation", "e1");
    fireEvent.click(screen.getByText("Exec escalation: renewal at risk"));
    expect(mockNavigate).toHaveBeenCalledWith("/accounts/c2/overview");
  });
});
