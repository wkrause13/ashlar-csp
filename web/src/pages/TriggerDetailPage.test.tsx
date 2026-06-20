import { describe, it, expect, vi, beforeAll } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter, Route, Routes } from "react-router-dom";
import "@testing-library/jest-dom";
import { TriggerDetailPage } from "./TriggerDetailPage";
import { api } from "@/api";

vi.mock("@/api", () => ({
  api: {
    getTrigger: vi.fn(),
    listTriggerExecutions: vi.fn(),
    enableTrigger: vi.fn(),
    disableTrigger: vi.fn(),
    deleteTrigger: vi.fn(),
    testTrigger: vi.fn(),
  },
}));

beforeAll(() => {
  Element.prototype.hasPointerCapture = vi.fn(() => false);
  Element.prototype.setPointerCapture = vi.fn();
  Element.prototype.releasePointerCapture = vi.fn();
  Element.prototype.scrollIntoView = vi.fn();
});

function createQueryClient() {
  return new QueryClient({
    defaultOptions: {
      queries: {
        retry: false,
        staleTime: 0,
      },
    },
  });
}

function renderPage() {
  const queryClient = createQueryClient();
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/triggers/trigger-1"]}>
        <Routes>
          <Route path="/triggers/:id" element={<TriggerDetailPage />} />
        </Routes>
      </MemoryRouter>
    </QueryClientProvider>
  );
}

describe("TriggerDetailPage", () => {
  it("shows wouldFire result from test endpoint", async () => {
    vi.mocked(api.getTrigger).mockResolvedValue({
      id: "trigger-1",
      name: "Test Trigger",
      description: "",
      entityType: "company",
      scope: "personal",
      status: "disabled",
      cooldownHours: 1,
      scheduleIntervalMinutes: 5,
      maxFiresPerHour: 100,
      conditions: {
        type: "field_equals",
        config: { field: "account_rating", value: "At Risk" },
        order: 0,
      },
      actions: [
        {
          type: "slack_message",
          config: { message_template: "" },
          order: 0,
        },
      ],
      createdAt: "2024-01-01T00:00:00Z",
      updatedAt: "2024-01-01T00:00:00Z",
    });

    vi.mocked(api.listTriggerExecutions).mockResolvedValue({
      executions: [],
      total: 0,
      limit: 10,
      offset: 0,
    });

    vi.mocked(api.testTrigger).mockResolvedValue({
      wouldFire: true,
      matchingEntities: 3,
    });

    renderPage();

    await waitFor(() => {
      expect(screen.getByText("Test Trigger")).toBeInTheDocument();
    });

    const user = userEvent.setup();
    await user.click(screen.getByRole("button", { name: "Test" }));

    expect(await screen.findByText("Trigger would fire for 3 entities")).toBeInTheDocument();
  });

  it("renders condition summaries for current schema", async () => {
    vi.mocked(api.getTrigger).mockResolvedValue({
      id: "trigger-1",
      name: "Condition Trigger",
      description: "",
      entityType: "company",
      scope: "personal",
      status: "disabled",
      cooldownHours: 1,
      scheduleIntervalMinutes: 5,
      maxFiresPerHour: 100,
      conditions: {
        type: "and",
        config: {},
        order: 0,
        children: [
          {
            type: "field_equals",
            config: { field: "account_rating", value: "At Risk" },
            order: 0,
          },
          {
            type: "time_before_date",
            config: { field: "term_end_date", days: 30 },
            order: 1,
          },
        ],
      },
      actions: [
        {
          type: "slack_message",
          config: { message_template: "" },
          order: 0,
        },
      ],
      createdAt: "2024-01-01T00:00:00Z",
      updatedAt: "2024-01-01T00:00:00Z",
    });

    vi.mocked(api.listTriggerExecutions).mockResolvedValue({
      executions: [],
      total: 0,
      limit: 10,
      offset: 0,
    });

    renderPage();

    await waitFor(() => {
      expect(screen.getByText("Condition Trigger")).toBeInTheDocument();
    });

    expect(screen.getByText('account_rating = "At Risk"')).toBeInTheDocument();
    expect(screen.getByText("30 days before term_end_date")).toBeInTheDocument();
  });
});
