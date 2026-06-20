import { beforeAll, describe, expect, it, vi, type Mock } from "vitest";
import { render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { MemoryRouter } from "react-router-dom";
import { GlobalSearch } from "./GlobalSearch";
import { api } from "@/api/client";

beforeAll(() => {
  Element.prototype.scrollIntoView = vi.fn();
  // cmdk uses ResizeObserver, which JSDOM does not implement.
  globalThis.ResizeObserver = class ResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  } as unknown as typeof ResizeObserver;
});

vi.mock("@/api/client", () => ({
  api: {
    globalSearch: vi.fn(),
  },
}));

function renderSearch() {
  const queryClient = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  return render(
    <QueryClientProvider client={queryClient}>
      <MemoryRouter>
        <GlobalSearch open={true} onOpenChange={() => {}} />
      </MemoryRouter>
    </QueryClientProvider>,
  );
}

describe("GlobalSearch Ex-Customer marker", () => {
  it("renders Ex-Customer badge on company results whose sfAccountType is Ex-Customer", async () => {
    (api.globalSearch as Mock).mockResolvedValue({
      query: "co",
      results: {
        companies: [
          { id: "c1", name: "Active Co", type: "company", sfAccountType: "Customer" },
          { id: "c2", name: "Former Co", type: "company", sfAccountType: "Ex-Customer" },
        ],
        contacts: [],
        opportunities: [],
      },
      totalCount: 2,
    });

    renderSearch();

    const input = screen.getByPlaceholderText(/Search accounts/i);
    await userEvent.type(input, "co");

    await waitFor(() => {
      expect(screen.getByText("Active Co")).toBeInTheDocument();
      expect(screen.getByText("Former Co")).toBeInTheDocument();
    });

    // Only the ex-customer row gets the badge
    const badges = screen.getAllByText("Ex-Customer");
    expect(badges).toHaveLength(1);
  });
});
