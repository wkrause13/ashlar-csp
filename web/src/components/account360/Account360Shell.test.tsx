import { describe, it, expect, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { MemoryRouter } from "react-router-dom";
import { Account360Shell } from "./Account360Shell";
import {
  Account360PageSidebar,
  Account360SidebarFilterSelect,
} from "./Account360PageSidebar";

describe("Account360 shell components", () => {
  it("renders the branded sidebar frame and shared styled filter select", async () => {
    const user = userEvent.setup();
    const handleValueChange = vi.fn();

    render(
      <MemoryRouter>
        <Account360Shell
          sidebar={
            <Account360PageSidebar
              subtitle="Territory"
              searchSlot={<input aria-label="Search accounts" />}
              filtersSlot={
                <Account360SidebarFilterSelect
                  ariaLabel="Qualified trend"
                  value="all"
                  onValueChange={handleValueChange}
                  options={[
                    { value: "all", label: "Q Trend: All" },
                    { value: "up", label: "Trending Up" },
                  ]}
                />
              }
              bodySlot={<div>Grouped accounts</div>}
              footerSlot={<button type="button">Ask AI</button>}
            />
          }
        >
          <div>Territory content</div>
        </Account360Shell>
      </MemoryRouter>
    );

    const sidebar = screen.getByTestId("account360-sidebar");
    expect(sidebar).toHaveClass("bg-card/50", "border-r", "border-border/50", "backdrop-blur-sm");
    expect(screen.getByText("Customer360")).toBeInTheDocument();
    expect(screen.getByText("Territory")).toBeInTheDocument();
    expect(screen.getByText("Territory content")).toBeInTheDocument();

    const trendSelect = screen.getByRole("combobox", { name: "Qualified trend" });
    expect(trendSelect).toHaveClass("appearance-none", "bg-muted/30", "border-border/60");

    await user.selectOptions(trendSelect, "up");
    expect(handleValueChange).toHaveBeenCalledWith("up");
  });
});
