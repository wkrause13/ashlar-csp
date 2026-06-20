import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import {
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import type { Activity, Company, Goal, Task, ZendeskTicket } from "@/api/types";
import { api } from "@/api/client";
import { TooltipProvider } from "@/components/ui/tooltip";
import { OverviewTab } from "./OverviewTab";

vi.mock("@/api/client", () => ({
  api: {
    getCompanyTasks: vi.fn(),
    getCompanyTickets: vi.fn(),
    getCompanyActivities: vi.fn(),
    listCompanyGoals: vi.fn(),
    getActivityById: vi.fn(),
    getActivityLog: vi.fn(),
  },
}));

const openModalMock = vi.fn();
let modalTypeMock: string | null = null;
let itemIdMock: string | null = null;
let lastTicketModalProps: {
  ticket: ZendeskTicket | null;
  open: boolean;
} | null = null;

vi.mock("../AccountLayout", () => ({
  useAccountContext: () => ({
    company: buildCompany(),
    askAIAboutSurface: vi.fn(),
  }),
}));

vi.mock("@/hooks/useModalDeepLink", () => ({
  useModalDeepLink: () => ({
    modalType: modalTypeMock,
    itemId: itemIdMock,
    commentId: null,
    highlightText: null,
    openModal: openModalMock,
    closeModal: vi.fn(),
    isOpen: (type: string) => modalTypeMock === type,
  }),
}));

vi.mock("../EmailModal", () => ({ EmailModal: () => null }));
vi.mock("../CalendarEventModal", () => ({ CalendarEventModal: () => null }));
vi.mock("../TicketModal", () => ({
  TicketModal: (props: { ticket: ZendeskTicket | null; open: boolean }) => {
    lastTicketModalProps = props;
    return null;
  },
}));
vi.mock("../GongCallModal", () => ({ GongCallModal: () => null }));
vi.mock("../LoggedActivityModal", () => ({ LoggedActivityModal: () => null }));
vi.mock("../GithubIssueModal", () => ({ GithubIssueModal: () => null }));
vi.mock("../CreateTaskModal", () => ({ CreateTaskModal: () => null }));
vi.mock("../TaskDetailModal", () => ({ TaskDetailModal: () => null }));
vi.mock("../CreateGoalModal", () => ({ CreateGoalModal: () => null }));
vi.mock("../SentimentTrendCard", () => ({
  SentimentTrendCard: () => <div>sentiment</div>,
}));
vi.mock("../activity", () => ({
  ActivityWidget: () => <div>activity widget</div>,
}));

function buildCompany(overrides: Partial<Company> = {}): Company {
  return {
    id: "company-1",
    sourceId: "sf-1",
    name: "Acme Corp",
    website: null,
    description: null,
    icpFireLabel: null,
    icpIntentLabel: null,
    icpEngagementLabel: null,
    propensityType: null,
    churn: null,
    businessUseCases: null,
    clusterPoolSizeCores: null,
    cloudProviders: null,
    observabilitySolutions: null,
    architectureNotesProfileLink: null,
    csComments: null,
    csTop30: null,
    syncCadence: null,
    cseOwner: null,
    region: null,
    billingState: null,
    implementationOwnerRole: null,
    corpSlackChannels: null,
    publicSlackChannels: null,
    productsInProduction: null,
    csaOwner: null,
    csmOwner: null,
    csmOwnerExternalId: null,
    ownerEmail: null,
    featuresUtilized: null,
    successPlanUrl: null,
    logoUsage: null,
    referenceAssetsStatus: null,
    assetNotes: null,
    productionStatusNotes: null,
    productionStatus: null,
    lifecyclePhase: null,
    territoryName: null,
    accountRating: null,
    legalNotes: null,
    companyDomains: null,
    territoryRegion: null,
    geoAreaPuddle: null,
    ownerName: null,
    sfLastModified: null,
    localLastModified: null,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
    closedWonArr: 100000,
    csmHealthScore: 4,
    csmRenewalNotes: null,
    enhancedSupportPresent: null,
    aiExcluded: false,
    aiExclusionRestrictions: null,
    ...overrides,
  };
}

function buildTask(overrides: Partial<Task> = {}): Task {
  return {
    id: "task-1",
    title: "Standalone follow-up",
    description: null,
    dueDate: "2026-03-20T00:00:00Z",
    status: "in_progress",
    priority: "medium",
    assigneeId: null,
    assigneeName: null,
    externalAssignee: null,
    companyId: "company-1",
    contactId: null,
    asanaGid: null,
    goalId: null,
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
    title: "Reduce support escalations",
    description: null,
    status: "on_track",
    ownerUserId: "user-1",
    ownerName: "Taylor Owner",
    startDate: null,
    targetDate: "2026-04-15",
    sortOrder: 0,
    tasks: [],
    activities: [],
    createdAt: "2026-03-01T00:00:00Z",
    updatedAt: "2026-03-01T00:00:00Z",
    ...overrides,
  } as Goal;
}

function buildGoalActivity(
  overrides: Partial<{
    id: string;
    sourceType: string;
    sourceRecordId: string | null;
    conversationKey: string | null;
    rationale: string | null;
    evidenceStrength: "low" | "medium" | "high";
    title: string;
    preview: string | null;
    activityDate: string;
    activityTypeName: string | null;
    activityTypeIcon: string | null;
    activityTypeColor: string | null;
  }> = {},
) {
  return {
    id: "email-1",
    sourceType: "gmail_email",
    sourceRecordId: "email-1",
    conversationKey: "thread-123",
    rationale: null,
    evidenceStrength: "medium",
    title: "Sent recap",
    preview: "Captured next steps",
    activityDate: "2026-03-11T12:00:00Z",
    activityTypeName: null,
    activityTypeIcon: null,
    activityTypeColor: null,
    ...overrides,
  };
}

function buildActivity(overrides: Partial<Activity> = {}): Activity {
  return {
    id: "activity-1",
    companyId: "company-1",
    companyName: "Acme Corp",
    type: "calendar_event",
    title: "Weekly check-in",
    description: null,
    occurredAt: "2026-03-18T15:00:00Z",
    timestamp: "2026-03-18T15:00:00Z",
    lastActivityAt: "2026-03-18T15:00:00Z",
    contactId: null,
    contactName: null,
    userId: null,
    userName: null,
    metadata: {},
    pinned: false,
    ...overrides,
  } as Activity;
}

function renderTab() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter initialEntries={["/accounts/company-1/overview"]}>
        <TooltipProvider>
          <OverviewTab />
        </TooltipProvider>
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("OverviewTab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    openModalMock.mockReset();
    modalTypeMock = null;
    itemIdMock = null;
    lastTicketModalProps = null;

    const linkedTask = buildTask({
      id: "task-goal-1",
      title: "Linked goal task",
      goalId: "goal-1",
    });

    (api.getCompanyTasks as Mock).mockResolvedValue([
      buildTask(),
      linkedTask,
    ] satisfies Task[]);
    (api.getCompanyTickets as Mock).mockResolvedValue(
      [] satisfies ZendeskTicket[],
    );
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal({ tasks: [linkedTask] }),
      buildGoal({
        id: "goal-2",
        title: "Completed migration",
        status: "complete",
      }),
    ] satisfies Goal[]);
    (api.getCompanyActivities as Mock).mockImplementation(
      (_companyId: string, params?: { types?: string; sortBy?: string }) => {
        if (params?.types === "calendar_event") {
          return Promise.resolve({ activities: [buildActivity()] });
        }
        if (params?.sortBy === "updated") {
          return Promise.resolve({
            activities: [
              buildActivity({
                id: "touch-1",
                type: "gmail_email",
                title: "Last touch",
                lastActivityAt: "2026-03-12T12:00:00Z",
              }),
            ],
          });
        }
        return Promise.resolve({ activities: [] });
      },
    );
    (api.getActivityById as Mock).mockResolvedValue(
      buildActivity({
        id: "email-1",
        type: "email",
        title: "Sent recap",
        metadata: { threadId: "thread-123" },
      }),
    );
    (api.getActivityLog as Mock).mockResolvedValue(null);
  });

  it("renders goals between meetings and standalone tasks, hides completed goals, and excludes linked tasks from standalone task sections", async () => {
    renderTab();

    await waitFor(() => {
      expect(
        screen.getByText("Reduce support escalations"),
      ).toBeInTheDocument();
    });

    expect(screen.queryByText("Completed migration")).not.toBeInTheDocument();
    expect(screen.getByText("Upcoming Meetings")).toBeInTheDocument();
    expect(screen.getByText("Upcoming Tasks")).toBeInTheDocument();

    const textContent = document.body.textContent || "";
    expect(textContent.indexOf("Upcoming Meetings")).toBeLessThan(
      textContent.indexOf("Reduce support escalations"),
    );
    expect(textContent.indexOf("Reduce support escalations")).toBeLessThan(
      textContent.indexOf("Upcoming Tasks"),
    );

    const upcomingTasksSection =
      screen.getByText("Upcoming Tasks").parentElement?.parentElement;
    expect(upcomingTasksSection).not.toBeNull();
    expect(
      within(upcomingTasksSection as HTMLElement).getByRole("button", {
        name: "Create Task",
      }),
    ).toBeInTheDocument();
    expect(
      within(upcomingTasksSection as HTMLElement).queryByText(
        "Linked goal task",
      ),
    ).not.toBeInTheDocument();
    expect(
      within(upcomingTasksSection as HTMLElement).getByText(
        "Standalone follow-up",
      ),
    ).toBeInTheDocument();
  });

  it("renders linked activity beneath expanded goal cards", async () => {
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal({
        tasks: [
          buildTask({
            id: "task-goal-1",
            title: "Linked goal task",
            goalId: "goal-1",
          }),
        ],
        activities: [buildGoalActivity()],
      }),
    ] satisfies Goal[]);

    renderTab();

    const expandButton = await screen.findByRole("button", {
      name: "Expand goal",
    });
    fireEvent.click(expandButton);

    await waitFor(() => {
      expect(screen.getByText("Sent recap")).toBeInTheDocument();
    });

    expect(screen.getByText("Linked Activity")).toBeInTheDocument();
    expect(screen.getByText("Email Thread")).toBeInTheDocument();
    expect(screen.getByText("Captured next steps")).toBeInTheDocument();
  });

  it("renders structured goal evidence and attribution rationale in expanded goal cards", async () => {
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal({
        goalStatement: "Enable production use of Gloo Gateway.",
        whyThisMatters: "Production adoption proves retained value.",
        evidenceSummary:
          "Architecture doc and recent calls identify production readiness.",
        successIndicators: [
          "Production environment identified",
          "Cutover complete",
        ],
        priority: "high",
        activities: [
          buildGoalActivity({
            rationale: "Call confirmed production rollout blockers.",
            evidenceStrength: "high",
          }),
        ],
      }),
    ] satisfies Goal[]);

    renderTab();

    const expandButton = await screen.findByRole("button", {
      name: "Expand goal",
    });
    fireEvent.click(expandButton);

    await waitFor(() => {
      expect(
        screen.getByText("Enable production use of Gloo Gateway."),
      ).toBeInTheDocument();
    });

    expect(screen.getByText("Why This Matters")).toBeInTheDocument();
    expect(
      screen.getByText("Production adoption proves retained value."),
    ).toBeInTheDocument();
    expect(screen.getByText("Evidence Summary")).toBeInTheDocument();
    expect(
      screen.getByText(
        "Architecture doc and recent calls identify production readiness.",
      ),
    ).toBeInTheDocument();
    expect(
      screen.getByText("Production environment identified"),
    ).toBeInTheDocument();
    expect(screen.getByText("Cutover complete")).toBeInTheDocument();
    expect(screen.getAllByText("High confidence").length).toBeGreaterThan(0);
    expect(
      screen.getByText("Call confirmed production rollout blockers."),
    ).toBeInTheDocument();
  });

  it("opens linked synced activity from a goal card", async () => {
    (api.listCompanyGoals as Mock).mockResolvedValue([
      buildGoal({
        activities: [buildGoalActivity()],
      }),
    ] satisfies Goal[]);

    renderTab();

    const expandButton = await screen.findByRole("button", {
      name: "Expand goal",
    });
    fireEvent.click(expandButton);

    const linkedActivity = await screen.findByRole("button", {
      name: /sent recap/i,
    });
    fireEvent.click(linkedActivity);

    await waitFor(() => {
      expect(api.getActivityById).toHaveBeenCalledWith("company-1", "email-1");
    });
    expect(openModalMock).toHaveBeenCalledWith("email", "email-1");
  });

  it("uses the source record id when opening a deep-linked ticket modal", async () => {
    modalTypeMock = "ticket";
    itemIdMock = "interaction-1";

    (api.getActivityById as Mock).mockResolvedValue(
      buildActivity({
        id: "interaction-1",
        type: "zendesk_ticket",
        sourceType: "zendesk_ticket",
        sourceRecordId: "ticket-source-1",
        title: "Escalation thread",
        metadata: {
          ticketId: "ZD-123",
          status: "open",
          priority: "high",
        },
      }),
    );

    renderTab();

    await waitFor(() => {
      expect(api.getActivityById).toHaveBeenCalledWith(
        "company-1",
        "interaction-1",
      );
    });

    await waitFor(() => {
      expect(lastTicketModalProps?.open).toBe(true);
      expect(lastTicketModalProps?.ticket?.id).toBe("ticket-source-1");
    });
  });
});
