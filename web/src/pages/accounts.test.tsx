import { beforeAll, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor, within } from "@testing-library/react";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { AccountsPage } from "./accounts";
import { api } from "@/api/client";
import type { CompanyListItem } from "@/api/types";

beforeAll(() => {
  Element.prototype.scrollIntoView = vi.fn();
});

vi.mock("@/api/client", () => ({
  api: {
    listCompanies: vi.fn(),
  },
}));

function makeCompany(overrides: Partial<CompanyListItem> = {}): CompanyListItem {
  return {
    id: overrides.id ?? "co-1",
    sourceId: overrides.sourceId ?? "001xx0",
    name: overrides.name ?? "Acme Corp",
    productionStatus: null,
    lifecyclePhase: null,
    hasLocalChanges: false,
    closedWonArr: null,
    sfAccountType: overrides.sfAccountType ?? "Customer",
    ...overrides,
  };
}

function renderPage() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <AccountsPage />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("AccountsPage Ex-Customer badge", () => {
  it("renders the Ex-Customer badge only on Ex-Customer rows", async () => {
    (api.listCompanies as Mock).mockResolvedValue({
      companies: [
        makeCompany({ id: "co-1", name: "Active Co", sfAccountType: "Customer" }),
        makeCompany({ id: "co-2", name: "Former Co", sfAccountType: "Ex-Customer" }),
      ],
      total: 2,
      limit: 25,
      offset: 0,
    });

    renderPage();

    await waitFor(() => {
      expect(screen.getByText("Active Co")).toBeInTheDocument();
    });

    const activeRow = screen.getByText("Active Co").closest("tr");
    const formerRow = screen.getByText("Former Co").closest("tr");
    expect(activeRow).not.toBeNull();
    expect(formerRow).not.toBeNull();

    expect(within(activeRow as HTMLElement).queryByText("Ex-Customer")).toBeNull();
    expect(within(formerRow as HTMLElement).getByText("Ex-Customer")).toBeInTheDocument();
  });

  it("does not render Ex-Customer badge when sfAccountType is null", async () => {
    (api.listCompanies as Mock).mockResolvedValue({
      companies: [makeCompany({ id: "co-3", name: "Mystery Co", sfAccountType: null })],
      total: 1,
      limit: 25,
      offset: 0,
    });

    renderPage();

    await waitFor(() => {
      expect(screen.getByText("Mystery Co")).toBeInTheDocument();
    });

    expect(screen.queryByText("Ex-Customer")).toBeNull();
  });
});
