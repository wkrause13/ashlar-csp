import { describe, it, expect } from "vitest";
import { getSummaryRailClass } from "./account-layout-classes";

describe("getSummaryRailClass", () => {
  it("always shows the summary rail regardless of screen width", () => {
    expect(getSummaryRailClass()).toBe("block");
  });
});
