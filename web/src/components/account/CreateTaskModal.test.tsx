import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { Goal, Task } from "@/api/types";
import { api } from "@/api/client";
import { CreateTaskModal } from "./CreateTaskModal";

vi.mock("@/api/client", () => ({
  api: {
    getActiveUsers: vi.fn(),
    listCompanyGoals: vi.fn(),
    createTask: vi.fn(),
  },
}));

function buildTask(overrides: Partial<Task> = {}): Task {
  return {
    id: "task-1",
    title: "New linked task",
    description: null,
    dueDate: null,
    status: "in_progress",
    priority: "medium",
    assigneeId: null,
    assigneeName: null,
    externalAssignee: null,
    companyId: "company-1",
    contactId: null,
    asanaGid: null,
    goalId: "goal-1",
    tags: [],
    source: "local",
    sourceId: "source-1",
    createdAt: "2026-03-01T00:00:00Z",
    updatedAt: "2026-03-01T00:00:00Z",
    ...overrides,
  };
}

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
  };
}

function renderModal() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <CreateTaskModal
        companyId="company-1"
        initialGoalId="goal-1"
        open
        onOpenChange={vi.fn()}
        onTaskCreated={vi.fn()}
      />
    </QueryClientProvider>
  );
}

describe("CreateTaskModal", () => {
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
    vi.clearAllMocks();
    (api.getActiveUsers as Mock).mockResolvedValue([]);
    (api.listCompanyGoals as Mock).mockResolvedValue([buildGoal()]);
    (api.createTask as Mock).mockResolvedValue(buildTask());
  });

  it("submits the preselected goal when launched from a goal row", async () => {
    const user = userEvent.setup();

    renderModal();

    await user.type(screen.getByLabelText("Title *"), "New linked task");
    await user.click(screen.getByRole("button", { name: "Create Task" }));

    await waitFor(() => {
      expect(api.createTask).toHaveBeenCalledWith(
        expect.objectContaining({
          title: "New linked task",
          goalId: "goal-1",
        })
      );
    });
  });
});
