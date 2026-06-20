import { describe, it, expect } from "vitest";
import { getMainContentContainerClass } from "./layout-content-width";

describe("getMainContentContainerClass", () => {
  it("uses original laptop cap for account detail routes", () => {
    const className = getMainContentContainerClass("/accounts/abc123/overview");
    expect(className).toContain("lg:max-w-7xl");
    expect(className).toContain("2xl:max-w-[1640px]");
  });

  it("uses original laptop cap for non-account routes", () => {
    const className = getMainContentContainerClass("/data/companies");
    expect(className).toContain("lg:max-w-7xl");
    expect(className).toContain("2xl:max-w-[1640px]");
  });

  it("keeps the same cap behavior for /accounts list paths", () => {
    const className = getMainContentContainerClass("/accounts");
    expect(className).toContain("lg:max-w-7xl");
    expect(className).toContain("2xl:max-w-[1640px]");
  });
});
