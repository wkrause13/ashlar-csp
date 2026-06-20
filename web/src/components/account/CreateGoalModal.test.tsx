import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { render, screen, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { api } from "@/api/client";
import type { Goal } from "@/api/types";
import { CreateGoalModal } from "./CreateGoalModal";

vi.mock("@/api/client", () => ({
  api: {
    getActiveUsers: vi.fn(),
    createGoal: vi.fn(),
    updateGoal: vi.fn(),
  },
}));

function renderModal() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <CreateGoalModal
        companyId="company-1"
        open
        onOpenChange={vi.fn()}
        onGoalCreated={vi.fn()}
      />
    </QueryClientProvider>,
  );
}

function renderEditModal(goal: Goal, onGoalUpdated = vi.fn()) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <CreateGoalModal
        companyId="company-1"
        open
        onOpenChange={vi.fn()}
        goal={goal}
        onGoalUpdated={onGoalUpdated}
      />
    </QueryClientProvider>,
  );
}

function buildGoal(overrides: Partial<Goal> = {}): Goal {
  return {
    id: "goal-1",
    companyId: "company-1",
    title: "Production adoption",
    description: null,
    goalStatement: "Enable production use of Gloo Gateway.",
    whyThisMatters: "Production adoption proves retained value.",
    evidenceSummary:
      "Architecture doc and recent calls identify production readiness.",
    successIndicators: ["Production environment identified", "Cutover complete"],
    priority: "medium",
    status: "on_track",
    ownerUserId: "user-1",
    ownerName: "Owner",
    startDate: null,
    targetDate: null,
    sortOrder: 0,
    tasks: [],
    activities: [],
    createdAt: "2026-04-01T00:00:00Z",
    updatedAt: "2026-04-01T00:00:00Z",
    ...overrides,
  };
}

describe("CreateGoalModal", () => {
  beforeEach(() => {
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.setPointerCapture ??= () => {};
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
    vi.clearAllMocks();
    (api.getActiveUsers as Mock).mockResolvedValue([]);
    (api.createGoal as Mock).mockResolvedValue({
      id: "goal-1",
      title: "Production adoption",
    });
    (api.updateGoal as Mock).mockResolvedValue(buildGoal());
  });

  it("submits structured goal evidence fields", async () => {
    const user = userEvent.setup();
    renderModal();

    await user.type(screen.getByLabelText("Title *"), "Production adoption");
    await user.type(
      screen.getByLabelText("Goal statement"),
      "Enable production use of Gloo Gateway.",
    );
    await user.type(
      screen.getByLabelText("Why this matters"),
      "Production adoption proves retained value.",
    );
    await user.type(
      screen.getByLabelText("Evidence summary"),
      "Architecture doc and recent calls identify production readiness.",
    );
    await user.type(
      screen.getByLabelText("Success indicators"),
      "Production environment identified\nCutover complete",
    );
    await user.click(screen.getAllByRole("radio", { name: "High" })[0]);

    await user.click(screen.getByRole("button", { name: /create goal/i }));

    await waitFor(() => {
      expect(api.createGoal).toHaveBeenCalledWith(
        "company-1",
        expect.objectContaining({
          title: "Production adoption",
          goalStatement: "Enable production use of Gloo Gateway.",
          whyThisMatters: "Production adoption proves retained value.",
          evidenceSummary:
            "Architecture doc and recent calls identify production readiness.",
          successIndicators: [
            "Production environment identified",
            "Cutover complete",
          ],
          priority: "high",
        }),
      );
    });
  });

  it("pre-populates fields and submits updates when given a goal", async () => {
    const user = userEvent.setup();
    const onGoalUpdated = vi.fn();
    renderEditModal(buildGoal(), onGoalUpdated);

    expect(screen.getByLabelText("Title *")).toHaveValue("Production adoption");
    expect(screen.getByLabelText("Goal statement")).toHaveValue(
      "Enable production use of Gloo Gateway.",
    );
    expect(screen.getByLabelText("Success indicators")).toHaveValue(
      "Production environment identified\nCutover complete",
    );
    expect(
      screen.getByRole("button", { name: /save changes/i }),
    ).toBeInTheDocument();

    const title = screen.getByLabelText("Title *");
    await user.clear(title);
    await user.type(title, "Production cutover");

    await user.click(screen.getByRole("button", { name: /save changes/i }));

    await waitFor(() => {
      expect(api.updateGoal).toHaveBeenCalledWith(
        "goal-1",
        expect.objectContaining({
          title: "Production cutover",
          goalStatement: "Enable production use of Gloo Gateway.",
          whyThisMatters: "Production adoption proves retained value.",
          successIndicators: [
            "Production environment identified",
            "Cutover complete",
          ],
        }),
      );
    });
    expect(api.createGoal).not.toHaveBeenCalled();
    expect(onGoalUpdated).toHaveBeenCalled();
  });
});
