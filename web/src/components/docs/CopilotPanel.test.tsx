import { describe, it, expect, vi, beforeAll, beforeEach } from "vitest";
import { render, screen, fireEvent, waitFor } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import "@testing-library/jest-dom";
import { CopilotPanel } from "./CopilotPanel";
import { sendDocsMessageStream } from "@/services/docsChatService";
import type { DocCitation } from "@/api/types";

vi.mock("@/services/docsChatService", () => ({
  sendDocsMessageStream: vi.fn(),
}));

const mockSendDocsMessageStream = vi.mocked(sendDocsMessageStream);

beforeAll(() => {
  global.ResizeObserver = class ResizeObserver {
    observe() {}
    unobserve() {}
    disconnect() {}
  };
  Element.prototype.scrollIntoView = vi.fn();
});

describe("CopilotPanel", () => {
  beforeEach(() => {
    localStorage.removeItem("copilot-panel-collapsed");
    mockSendDocsMessageStream.mockReset();
  });

  it("streams responses and renders citations", async () => {
    const citations: DocCitation[] = [
      {
        doc_slug: "getting-started",
        doc_title: "Getting Started",
        heading: "Introduction",
        heading_anchor: "introduction",
        section_path: "Getting Started > Introduction",
      },
    ];

    mockSendDocsMessageStream.mockImplementation(async (_message, _history, callbacks) => {
      callbacks.onResponse?.("Streaming answer");
      callbacks.onCitations?.(citations);
    });

    render(
      <MemoryRouter>
        <CopilotPanel />
      </MemoryRouter>
    );

    const textarea = screen.getByPlaceholderText(/Ask a question/i);
    fireEvent.change(textarea, { target: { value: "What is Customer360?" } });
    fireEvent.keyDown(textarea, { key: "Enter", code: "Enter" });

    await waitFor(() => {
      expect(screen.getByText("Streaming answer")).toBeInTheDocument();
    });

    expect(mockSendDocsMessageStream).toHaveBeenCalledWith(
      "What is Customer360?",
      [],
      expect.any(Object),
      expect.any(AbortSignal)
    );

    expect(screen.getByText(/View source/i)).toBeInTheDocument();
  });
});
