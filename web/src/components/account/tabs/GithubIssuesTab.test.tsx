import { beforeEach, describe, expect, it, vi, type Mock } from "vitest";
import { render, waitFor } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import type { GithubIssue, SurfaceContext } from "@/api/types";
import { api } from "@/api/client";
import { GithubIssuesTab } from "./GithubIssuesTab";

interface GithubIssueModalProps {
  issue: GithubIssue | null;
  open: boolean;
  onOpenChange: (open: boolean) => void;
  onAskAIAboutSurface?: (surface: SurfaceContext) => void;
}

const mockAskAIAboutSurface = vi.fn();
const githubIssueModalSpy = vi.fn<(props: GithubIssueModalProps) => void>();

vi.mock("@/api/client", () => ({
  api: {
    getCompanyGithubIssues: vi.fn(),
  },
}));

vi.mock("../AccountLayout", () => ({
  useAccountContext: () => ({
    company: { id: "company-1" },
    askAIAboutSurface: mockAskAIAboutSurface,
  }),
}));

vi.mock("@/hooks/useModalDeepLink", () => ({
  useModalDeepLink: () => ({
    modalType: null,
    itemId: null,
    commentId: null,
    highlightText: null,
    highlightTimeMs: null,
    openModal: vi.fn(),
    closeModal: vi.fn(),
    isOpen: () => false,
  }),
}));

vi.mock("../GithubIssueModal", () => ({
  GithubIssueModal: (props: GithubIssueModalProps) => {
    githubIssueModalSpy(props);
    return <div data-testid="github-issue-modal" />;
  },
}));

function renderTab() {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
    },
  });

  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <GithubIssuesTab />
      </MemoryRouter>
    </QueryClientProvider>
  );
}

describe("GithubIssuesTab", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("passes askAIAboutSurface to GithubIssueModal", async () => {
    (api.getCompanyGithubIssues as Mock).mockResolvedValue([]);

    renderTab();

    await waitFor(() => {
      expect(githubIssueModalSpy).toHaveBeenCalled();
    });

    const modalProps = githubIssueModalSpy.mock.lastCall?.[0];
    expect(modalProps?.onAskAIAboutSurface).toBe(mockAskAIAboutSurface);
  });
});
