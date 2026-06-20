import { QueryClient, QueryClientProvider } from "@tanstack/react-query"
import { fireEvent, render, screen } from "@testing-library/react"
import { type ReactNode } from "react"
import { describe, expect, it } from "vitest"

import { RenewalNotesEditor } from "./RenewalNotesEditor"

function renderWithQueryClient(ui: ReactNode) {
  const queryClient = new QueryClient({
    defaultOptions: {
      queries: { retry: false },
      mutations: { retry: false },
    },
  })

  return render(<QueryClientProvider client={queryClient}>{ui}</QueryClientProvider>)
}

describe("RenewalNotesEditor", () => {
  it("focuses the markdown editor when entering edit mode", () => {
    renderWithQueryClient(
      <RenewalNotesEditor companyId="company-1" initialNotes={null} />
    )

    fireEvent.click(screen.getByText("Click to add notes..."))

    expect(screen.getByLabelText("Renewal notes markdown editor")).toHaveFocus()
  })
})
