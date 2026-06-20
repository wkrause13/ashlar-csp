import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { describe, expect, it, vi, beforeEach, type Mock } from "vitest";
import type { Activity, Goal } from "@/api/types";
import { api } from "@/api/client";
import { TooltipProvider } from "@/components/ui/tooltip";
import { GoalLinkControl } from "./GoalLinkControl";
import { buildGoalActivityLinkTarget } from "./goalLinkTarget";

vi.mock("@/api/client", () => ({
  api: {
    listCompanyGoals: vi.fn(),
    getGoalActivityLinks: vi.fn(),
    replaceGoalActivityLinks: vi.fn(),
  },
}));

function buildGoal(overrides: Partial<Goal> = {}): Goal {
  return {
    id: "goal-1",
    companyId: "company-1",
    title: "Drive expansion",
    description: null,
    status: "on_track",
    ownerUserId: "user-1",
    ownerName: "Taylor Owner",
    startDate: null,
    targetDate: null,
    sortOrder: 0,
    tasks: [],
    activities: [],
    createdAt: "2026-03-01T00:00:00Z",
    updatedAt: "2026-03-01T00:00:00Z",
    ...overrides,
  };
}

function renderControl() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <TooltipProvider>
        <GoalLinkControl
          companyId="company-1"
          target={{
            sourceType: "gmail_email",
            conversationKey: "thread-123",
          }}
        />
      </TooltipProvider>
    </QueryClientProvider>,
  );
}

describe("GoalLinkControl", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "ResizeObserver",
      class ResizeObserver {
        observe() {}
        unobserve() {}
        disconnect() {}
      },
    );
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.setPointerCapture ??= () => {};
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
    vi.clearAllMocks();

    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal(),
      buildGoal({ id: "goal-2", title: "Reduce risk" }),
    ] satisfies Goal[]);

    (api.getGoalActivityLinks as Mock).mockResolvedValue({
      goals: [
        {
          id: "goal-1",
          title: "Drive expansion",
          status: "on_track",
        },
      ],
    });

    (api.replaceGoalActivityLinks as Mock).mockResolvedValue({
      goals: [
        {
          id: "goal-1",
          title: "Drive expansion",
          status: "on_track",
        },
        {
          id: "goal-2",
          title: "Reduce risk",
          status: "at_risk",
        },
      ],
    });
  });

  it("builds an email-thread target from activity metadata", () => {
    const activity = {
      id: "email-1",
      type: "email",
      title: "Thread item",
      description: null,
      timestamp: "2026-03-12T00:00:00Z",
      occurredAt: "2026-03-12T00:00:00Z",
      lastActivityAt: "2026-03-12T00:00:00Z",
      contactId: null,
      contactName: null,
      userId: null,
      userName: null,
      metadata: { threadId: "thread-123" },
      pinned: false,
    } satisfies Activity;

    expect(buildGoalActivityLinkTarget(activity)).toEqual({
      sourceType: "gmail_email",
      conversationKey: "thread-123",
    });
  });

  it("builds an email-thread target from canonical activity fields", () => {
    const activity = {
      id: "interaction-1",
      type: "email",
      title: "Thread item",
      description: null,
      timestamp: "2026-03-12T00:00:00Z",
      occurredAt: "2026-03-12T00:00:00Z",
      lastActivityAt: "2026-03-12T00:00:00Z",
      contactId: null,
      contactName: null,
      userId: null,
      userName: null,
      metadata: {},
      pinned: false,
      sourceType: "gmail_email",
      conversationKey: "thread-123",
    } as Activity;

    expect(buildGoalActivityLinkTarget(activity)).toEqual({
      sourceType: "gmail_email",
      conversationKey: "thread-123",
    });
  });

  it("prefers the canonical source record id for synced activities", () => {
    const activity = {
      id: "interaction-1",
      type: "call",
      title: "Customer call",
      description: null,
      timestamp: "2026-03-12T00:00:00Z",
      occurredAt: "2026-03-12T00:00:00Z",
      lastActivityAt: "2026-03-12T00:00:00Z",
      contactId: null,
      contactName: null,
      userId: null,
      userName: null,
      metadata: {},
      pinned: false,
      sourceType: "gong_call",
      sourceRecordId: "call-123",
    } as Activity;

    expect(buildGoalActivityLinkTarget(activity)).toEqual({
      sourceType: "gong_call",
      sourceRecordId: "call-123",
    });
  });

  it("loads and saves linked goals for an email thread", async () => {
    renderControl();

    fireEvent.click(screen.getByRole("button", { name: /goals/i }));

    expect(
      (await screen.findAllByText("Drive expansion")).length,
    ).toBeGreaterThan(0);

    fireEvent.click(screen.getByText("Reduce risk"));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(api.replaceGoalActivityLinks).toHaveBeenCalledWith("company-1", {
        sourceType: "gmail_email",
        conversationKey: "thread-123",
        goalIds: ["goal-1", "goal-2"],
      });
    });
  });

  it("saves rationale and evidence strength for selected goals", async () => {
    renderControl();

    fireEvent.click(screen.getByRole("button", { name: /goals/i }));

    expect(
      (await screen.findAllByText("Drive expansion")).length,
    ).toBeGreaterThan(0);

    fireEvent.change(screen.getByLabelText("Rationale for Drive expansion"), {
      target: { value: "Thread confirmed expansion use case." },
    });
    fireEvent.click(
      screen.getByRole("combobox", {
        name: "Evidence strength for Drive expansion",
      }),
    );
    fireEvent.click(await screen.findByRole("option", { name: "High" }));
    fireEvent.click(screen.getByRole("button", { name: "Save" }));

    await waitFor(() => {
      expect(api.replaceGoalActivityLinks).toHaveBeenCalledWith("company-1", {
        sourceType: "gmail_email",
        conversationKey: "thread-123",
        goalAttributions: [
          {
            goalId: "goal-1",
            rationale: "Thread confirmed expansion use case.",
            evidenceStrength: "high",
          },
        ],
      });
    });
  });
});
