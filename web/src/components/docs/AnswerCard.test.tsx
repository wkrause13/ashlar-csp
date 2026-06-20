import { describe, it, expect, vi } from "vitest";
import { render, screen, fireEvent } from "@testing-library/react";
import "@testing-library/jest-dom";
import { AnswerCard } from "./AnswerCard";

describe("AnswerCard", () => {
  it("shows typing indicator when loading without content", () => {
    render(<AnswerCard content="" isLoading />);

    expect(screen.getByText(/Thinking.../i)).toBeInTheDocument();
  });

  it("highlights citation references and emits hover callbacks", () => {
    const handleHover = vi.fn();
    render(
      <AnswerCard
        content="See [1] and [2] for details."
        highlightedCitationIndex={1}
        onCitationHover={handleHover}
      />
    );

    const firstCitation = screen.getByText("[1]");
    const secondCitation = screen.getByText("[2]");

    fireEvent.mouseEnter(firstCitation);
    expect(handleHover).toHaveBeenCalledWith(0);

    fireEvent.mouseLeave(firstCitation);
    expect(handleHover).toHaveBeenCalledWith(null);

    expect(secondCitation).toHaveClass("ring-1");
  });

  it("shows streaming indicator when loading with content", () => {
    render(<AnswerCard content="Streaming answer" isLoading />);

    expect(screen.getByText(/Generating response.../i)).toBeInTheDocument();
  });
});
