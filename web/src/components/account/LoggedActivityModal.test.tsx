import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import type { ActivityLog, Goal } from "@/api/types";
import { api } from "@/api/client";
import { LoggedActivityModal } from "./LoggedActivityModal";

vi.mock("@/api/client", () => ({
  api: {
    listActivityTypes: vi.fn(),
    listUsers: vi.fn(),
    getCompanyContacts: vi.fn(),
    listCompanyGoals: vi.fn(),
    updateActivityLog: vi.fn(),
    deleteActivityLog: vi.fn(),
  },
}));

function buildGoal(overrides: Partial<Goal> = {}): Goal {
  return {
    id: "goal-1",
    companyId: "company-1",
    title: "Reduce escalations",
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
  } as Goal;
}

function buildLog(): ActivityLog {
  return {
    id: "log-1",
    companyId: "company-1",
    activityTypeId: null,
    activityTypeName: "Call",
    activityTypeIcon: null,
    activityTypeColor: null,
    subject: "QBR recap",
    content: "Sent recap",
    activityDate: "2026-03-10T12:00:00Z",
    customFieldValues: {},
    createdByUserId: "user-1",
    createdByName: "Taylor Owner",
    createdByEmail: "taylor@example.com",
    internalAttendees: [],
    externalAttendees: [],
    goals: [
      { id: "goal-1", title: "Reduce escalations", status: "on_track" },
      { id: "goal-2", title: "Improve onboarding", status: "at_risk" },
    ],
    createdAt: "2026-03-10T12:00:00Z",
    updatedAt: "2026-03-10T12:00:00Z",
  } as ActivityLog;
}

function renderModal(log: ActivityLog) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <LoggedActivityModal
          log={log}
          open
          onOpenChange={vi.fn()}
        />
      </MemoryRouter>
    </QueryClientProvider>
  );
}

describe("LoggedActivityModal", () => {
  beforeEach(() => {
    vi.stubGlobal(
      "ResizeObserver",
      class ResizeObserver {
        observe() {}
        unobserve() {}
        disconnect() {}
      }
    );
    Element.prototype.hasPointerCapture ??= () => false;
    Element.prototype.setPointerCapture ??= () => {};
    Element.prototype.releasePointerCapture ??= () => {};
    Element.prototype.scrollIntoView ??= () => {};
    vi.clearAllMocks();

    (api.listActivityTypes as Mock).mockResolvedValue([]);
    (api.listUsers as Mock).mockResolvedValue([]);
    (api.getCompanyContacts as Mock).mockResolvedValue({ data: [] });
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal(),
      buildGoal({ id: "goal-2", title: "Improve onboarding" }),
      buildGoal({ id: "goal-3", title: "Expand adoption" }),
    ]);
    (api.updateActivityLog as Mock).mockResolvedValue(buildLog());
    (api.deleteActivityLog as Mock).mockResolvedValue({ message: "deleted" });
  });

  it("clears linked goals when saved with no selected goals", async () => {
    const user = userEvent.setup();

    renderModal(buildLog());

    await user.click(screen.getByRole("button", { name: "Edit activity" }));

    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Goals" })).toBeInTheDocument();
    });

    await user.click(screen.getByRole("button", { name: "Clear goals" }));
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => {
      expect(api.updateActivityLog).toHaveBeenCalledWith(
        "company-1",
        "log-1",
        expect.objectContaining({
          goalIds: [],
        })
      );
    });
  });
});
