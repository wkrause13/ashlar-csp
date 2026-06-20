import { describe, it, expect, vi, beforeEach } from "vitest";
import { render, screen } from "@testing-library/react";
import { DocTOC } from "./DocTOC";
import type { DocTocEntry } from "@/api/types";

describe("DocTOC", () => {
  const mockToc: DocTocEntry[] = [
    { level: 2, text: "Getting Started", anchor: "getting-started" },
    { level: 3, text: "Installation", anchor: "installation" },
    { level: 3, text: "Configuration", anchor: "configuration" },
    { level: 2, text: "Advanced Usage", anchor: "advanced-usage" },
  ];

  beforeEach(() => {
    // IntersectionObserver is mocked globally in src/test/setup.ts
    vi.clearAllMocks();
  });

  describe("Rendering", () => {
    it("should render nothing when TOC is empty", () => {
      const { container } = render(<DocTOC toc={[]} />);
      expect(container.firstChild).toBeNull();
    });

    it("should render navigation with aria-label", () => {
      render(<DocTOC toc={mockToc} />);
      expect(screen.getByRole("navigation", { name: /table of contents/i })).toBeInTheDocument();
    });

    it("should render heading list with H2 and H3 items", () => {
      render(<DocTOC toc={mockToc} />);

      expect(screen.getByText("Getting Started")).toBeInTheDocument();
      expect(screen.getByText("Installation")).toBeInTheDocument();
      expect(screen.getByText("Configuration")).toBeInTheDocument();
      expect(screen.getByText("Advanced Usage")).toBeInTheDocument();
    });

    it("should render 'On this page' header", () => {
      render(<DocTOC toc={mockToc} />);
      expect(screen.getByText("On this page")).toBeInTheDocument();
    });

    it("should render H3 items indented under parent H2", () => {
      const { container } = render(<DocTOC toc={mockToc} />);

      const buttons = container.querySelectorAll("button");
      expect(buttons).toHaveLength(4);

      // H3 items should have indentation classes
      const h3Buttons = Array.from(buttons).filter((btn) =>
        btn.textContent?.match(/Installation|Configuration/)
      );

      h3Buttons.forEach((btn) => {
        expect(btn).toHaveClass("ml-3");
        expect(btn).toHaveClass("pl-2");
      });
    });
  });

  describe("Accessibility", () => {
    it("should render navigation with proper ARIA attributes", () => {
      render(<DocTOC toc={mockToc} />);

      const nav = screen.getByRole("navigation", { name: /table of contents/i });
      expect(nav).toBeInTheDocument();

      // Check for list role
      const list = nav.querySelector('ul[role="list"]');
      expect(list).toBeInTheDocument();
    });

    it("should have buttons with keyboard-accessible styling", () => {
      const { container } = render(<DocTOC toc={mockToc} />);

      const buttons = container.querySelectorAll("button");
      expect(buttons.length).toBeGreaterThan(0);

      // Check that buttons have focus-visible classes
      buttons.forEach((btn) => {
        expect(btn.className).toContain("focus-visible:");
      });
    });
  });

  describe("Click Handling", () => {
    it("should scroll to heading when clicked", () => {
      const mockElement = {
        scrollIntoView: vi.fn(),
      };
      const getElementByIdSpy = vi.spyOn(document, "getElementById").mockReturnValue(mockElement as unknown as HTMLElement);
      const replaceStateSpy = vi.spyOn(window.history, "replaceState");

      render(<DocTOC toc={mockToc} />);

      const installationButton = screen.getByText("Installation");
      installationButton.click();

      expect(mockElement.scrollIntoView).toHaveBeenCalledWith({
        behavior: "smooth",
        block: "start",
      });
      expect(replaceStateSpy).toHaveBeenCalledWith(null, "", "#installation");

      replaceStateSpy.mockRestore();
      getElementByIdSpy.mockRestore();
    });

    it("should update URL hash when clicking TOC item", () => {
      const mockElement = {
        scrollIntoView: vi.fn(),
      };
      const getElementByIdSpy = vi.spyOn(document, "getElementById").mockReturnValue(mockElement as unknown as HTMLElement);
      const replaceStateSpy = vi.spyOn(window.history, "replaceState");

      render(<DocTOC toc={mockToc} />);

      const advancedButton = screen.getByText("Advanced Usage");
      advancedButton.click();

      expect(replaceStateSpy).toHaveBeenCalledWith(null, "", "#advanced-usage");

      replaceStateSpy.mockRestore();
      getElementByIdSpy.mockRestore();
    });
  });

  describe("Styling", () => {
    it("should apply sticky positioning classes", () => {
      const { container } = render(<DocTOC toc={mockToc} />);
      const nav = container.querySelector("nav");

      expect(nav).toHaveClass("sticky");
      expect(nav).toHaveClass("top-20");
    });

    it("should apply mobile hidden classes", () => {
      const { container } = render(<DocTOC toc={mockToc} />);
      const nav = container.querySelector("nav");

      expect(nav).toHaveClass("hidden");
      expect(nav).toHaveClass("lg:block");
    });

    it("should apply max-height with scroll for long TOCs", () => {
      const { container } = render(<DocTOC toc={mockToc} />);
      const nav = container.querySelector("nav");

      expect(nav).toHaveClass("max-h-[calc(100vh-6rem)]");
      expect(nav).toHaveClass("overflow-y-auto");
    });
  });

  describe("Edge Cases", () => {
    it("should handle TOC with only H2 headings", () => {
      const h2OnlyToc: DocTocEntry[] = [
        { level: 2, text: "First Section", anchor: "first" },
        { level: 2, text: "Second Section", anchor: "second" },
      ];

      const { container } = render(<DocTOC toc={h2OnlyToc} />);

      const buttons = container.querySelectorAll("button");
      expect(buttons).toHaveLength(2);

      // No H3 items should have indentation
      buttons.forEach((btn) => {
        expect(btn).not.toHaveClass("ml-3");
      });
    });

    it("should handle TOC with only H3 headings", () => {
      const h3OnlyToc: DocTocEntry[] = [
        { level: 3, text: "Subsection One", anchor: "sub-one" },
        { level: 3, text: "Subsection Two", anchor: "sub-two" },
      ];

      const { container } = render(<DocTOC toc={h3OnlyToc} />);

      const buttons = container.querySelectorAll("button");
      expect(buttons).toHaveLength(2);
    });

    it("should handle special characters in anchor text", () => {
      const specialToc: DocTocEntry[] = [
        { level: 2, text: "API Reference (v2.0)", anchor: "api-reference-v2" },
        { level: 2, text: "Getting Started & Setup", anchor: "getting-started-setup" },
      ];

      render(<DocTOC toc={specialToc} />);

      expect(screen.getByText("API Reference (v2.0)")).toBeInTheDocument();
      expect(screen.getByText("Getting Started & Setup")).toBeInTheDocument();
    });
  });
});
