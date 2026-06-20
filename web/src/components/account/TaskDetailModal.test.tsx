import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import type { Goal, Task, TaskDetail } from "@/api/types";
import { api } from "@/api/client";
import { TaskDetailModal } from "./TaskDetailModal";

vi.mock("@/api/client", () => ({
  api: {
    getTask: vi.fn(),
    getActiveUsers: vi.fn(),
    listCompanyGoals: vi.fn(),
    updateTask: vi.fn(),
    createTaskComment: vi.fn(),
  },
}));

function buildTask(overrides: Partial<Task> = {}): Task {
  return {
    id: "task-1",
    title: "Existing task",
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

function buildTaskDetail(overrides: Partial<TaskDetail> = {}): TaskDetail {
  return {
    ...buildTask(),
    comments: [],
    accounts: [{ id: "company-1", name: "Acme Corp" }],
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

function renderModal(task: Task) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <TaskDetailModal
        task={task}
        open
        onOpenChange={vi.fn()}
      />
    </QueryClientProvider>
  );
}

describe("TaskDetailModal", () => {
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
    (api.getActiveUsers as Mock).mockResolvedValue([]);
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal(),
      buildGoal({ id: "goal-2", title: "Improve onboarding" }),
    ]);
    (api.updateTask as Mock).mockResolvedValue(buildTask());
    (api.createTaskComment as Mock).mockResolvedValue({
      id: "comment-1",
      asanaGid: "story-1",
      authorGid: null,
      authorName: null,
      text: "comment",
      htmlText: null,
      createdAt: "2026-03-01T00:00:00Z",
    });
  });

  it("shows helper text and disables goal editing for multi-account tasks", async () => {
    (api.getTask as Mock).mockResolvedValue(
      buildTaskDetail({
        accounts: [
          { id: "company-1", name: "Acme Corp" },
          { id: "company-2", name: "Beta Corp" },
        ],
      })
    );

    renderModal(buildTask());

    await waitFor(() => {
      expect(screen.getByText("Goal linking is unavailable for tasks linked to multiple accounts.")).toBeInTheDocument();
    });
  });

  it("clears the linked goal when an eligible task is saved with no goal selected", async () => {
    const user = userEvent.setup();
    (api.getTask as Mock).mockResolvedValue(buildTaskDetail());

    renderModal(buildTask());

    await waitFor(() => {
      expect(screen.getByRole("combobox", { name: "Goal" })).toBeInTheDocument();
    });

    await user.click(screen.getByRole("combobox", { name: "Goal" }));
    await user.click(await screen.findByRole("option", { name: "No goal" }));
    await user.click(screen.getByRole("button", { name: "Save Changes" }));

    await waitFor(() => {
      expect(api.updateTask).toHaveBeenCalledWith(
        "task-1",
        expect.objectContaining({
          goalId: "__clear__",
        })
      );
    });
  });
});
