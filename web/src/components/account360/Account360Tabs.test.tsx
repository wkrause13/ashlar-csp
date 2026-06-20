import { describe, it, expect } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter, Route, Routes, useLocation } from "react-router-dom";
import { Account360Tabs } from "./Account360Tabs";

function LocationDisplay() {
  const location = useLocation();
  return <div data-testid="location-path">{location.pathname}</div>;
}

function renderTabs({
  initialEntry = "/account360/accounts/account-123/plan",
  hasCompany = true,
}: {
  initialEntry?: string;
  hasCompany?: boolean;
} = {}) {
  return render(
    <MemoryRouter initialEntries={[initialEntry]}>
      <Routes>
        <Route
          path="/account360/accounts/:id/:tab?"
          element={
            <>
              <Account360Tabs hasCompany={hasCompany} />
              <LocationDisplay />
            </>
          }
        />
      </Routes>
    </MemoryRouter>
  );
}

describe("Account360Tabs", () => {
  it("reads the active tab from the URL, uses the standard account tab styling, and navigates on click", async () => {
    const user = userEvent.setup();
    renderTabs();

    const tabsScroll = screen.getByTestId("account360-tabs-scroll");
    expect(tabsScroll).toHaveClass("overflow-x-auto", "-mx-4", "px-4");

    const tabList = screen.getByRole("tablist");
    expect(tabList).toHaveClass("h-auto", "p-1", "bg-muted/50", "inline-flex");

    const planTab = screen.getByRole("tab", { name: "Plan on a Page" });
    expect(planTab).toHaveAttribute("data-state", "active");

    await user.click(screen.getByRole("tab", { name: "Signals" }));
    expect(screen.getByTestId("location-path")).toHaveTextContent("/account360/accounts/account-123/hivemind");
  });

  it("keeps company-dependent tabs disabled when company data is unavailable", async () => {
    const user = userEvent.setup();
    renderTabs({
      initialEntry: "/account360/accounts/account-123/overview",
      hasCompany: false,
    });

    const companyOverviewTab = screen.getByRole("tab", { name: "Company Overview" });
    expect(companyOverviewTab).toBeDisabled();

    await user.click(companyOverviewTab);
    expect(screen.getByTestId("location-path")).toHaveTextContent("/account360/accounts/account-123/overview");
  });
});
