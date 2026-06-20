import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import "@testing-library/jest-dom";
import { CitationList } from "./CitationList";
import type { DocCitation } from "@/api/types";

const mockCitations: DocCitation[] = [
  {
    doc_slug: "getting-started",
    doc_title: "Getting Started",
    heading: "Introduction",
    heading_anchor: "introduction",
    section_path: "Getting Started > Introduction",
  },
];

describe("CitationList", () => {
  it("renders nothing when citations are empty", () => {
    const { container } = render(
      <MemoryRouter>
        <CitationList citations={[]} />
      </MemoryRouter>
    );
    expect(container.firstChild).toBeNull();
  });

  it("renders citation metadata with a View source link", () => {
    render(
      <MemoryRouter>
        <CitationList citations={mockCitations} />
      </MemoryRouter>
    );

    expect(screen.getByText("Getting Started")).toBeInTheDocument();
    expect(screen.getByText("Introduction")).toBeInTheDocument();
    const viewSource = screen.getByText(/View source/i);
    const link = viewSource.closest("a");
    expect(link).toHaveAttribute("href", "/docs/getting-started#introduction");
  });

  it("emits hover callbacks when hovering a citation", () => {
    const handleHover = vi.fn();
    render(
      <MemoryRouter>
        <CitationList citations={mockCitations} onCitationHover={handleHover} />
      </MemoryRouter>
    );

    const viewSource = screen.getByText(/View source/i);
    const link = viewSource.closest("a");
    if (!link) {
      throw new Error("Expected citation link to exist");
    }
    fireEvent.mouseEnter(link);
    expect(handleHover).toHaveBeenCalledWith(0);
    fireEvent.mouseLeave(link);
    expect(handleHover).toHaveBeenCalledWith(null);
  });
});
