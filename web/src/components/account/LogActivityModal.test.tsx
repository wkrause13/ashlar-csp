import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { ActivityLog, Goal } from "@/api/types";
import { api } from "@/api/client";
import { LogActivityModal } from "./LogActivityModal";

vi.mock("@/api/client", () => ({
  api: {
    listActivityTypes: vi.fn(),
    listUsers: vi.fn(),
    getCompanyContacts: vi.fn(),
    listCompanyGoals: vi.fn(),
    createActivityLog: vi.fn(),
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

function buildActivityLog(): ActivityLog {
  return {
    id: "log-1",
    companyId: "company-1",
    activityTypeId: null,
    activityTypeName: null,
    activityTypeIcon: null,
    activityTypeColor: null,
    subject: "QBR",
    content: null,
    activityDate: "2026-03-10T12:00:00Z",
    customFieldValues: {},
    createdByUserId: null,
    createdByName: null,
    createdByEmail: null,
    internalAttendees: [],
    externalAttendees: [],
    goals: [],
    createdAt: "2026-03-10T12:00:00Z",
    updatedAt: "2026-03-10T12:00:00Z",
  } as ActivityLog;
}

function renderModal() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <LogActivityModal
        companyId="company-1"
        open
        onOpenChange={vi.fn()}
      />
    </QueryClientProvider>
  );
}

describe("LogActivityModal", () => {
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
    ]);
    (api.createActivityLog as Mock).mockResolvedValue(buildActivityLog());
  });

  it("submits selected goal ids when logging activity", async () => {
    const user = userEvent.setup();

    renderModal();

    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Goals" })).toBeInTheDocument();
    });

    await user.type(screen.getByLabelText("Subject"), "QBR");
    await user.click(screen.getByRole("combobox", { name: "Goals" }));
    await user.click(screen.getByText("Reduce escalations"));
    await user.click(screen.getByText("Improve onboarding"));
    await user.click(screen.getByRole("button", { name: "Log Activity" }));

    await waitFor(() => {
      expect(api.createActivityLog).toHaveBeenCalledWith(
        "company-1",
        expect.objectContaining({
          subject: "QBR",
          goalIds: ["goal-1", "goal-2"],
        })
      );
    });
  });
});
