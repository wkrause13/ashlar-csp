import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { fireEvent, render, screen } from "@testing-library/react"
import { type ReactNode } from "react"
import { describe, expect, it } from "vitest"

import { InlineEditableCell } from "./InlineEditableCell"

function renderWithQueryClient(ui: ReactNode) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })

  return render(<QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>)
}

describe("InlineEditableCell", () => {
  it("focuses the markdown editor when entering edit mode", () => {
    renderWithQueryClient(
      <InlineEditableCell value={null} companyId="company-1" field="notes" />
    )

    fireEvent.click(screen.getByText("Click to add notes..."))

    expect(screen.getByLabelText("Company notes markdown editor")).toHaveFocus()
  })
})
