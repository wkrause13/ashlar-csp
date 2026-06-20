import { describe, it, expect, vi, beforeEach, afterEach } from "vitest";
import { api } from "./client";

describe("bulk email api", () => {
  const fetchMock = vi.fn();

  beforeEach(() => {
    fetchMock.mockReset();
    vi.stubGlobal("fetch", fetchMock);
  });

  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("fetches bulk email quota", async () => {
    const payload = {
      dailySendLimit: 100,
      dailySendCount: 25,
      countResetAt: new Date().toISOString(),
      updatedAt: new Date().toISOString(),
    };

    fetchMock.mockResolvedValue({
      ok: true,
      status: 200,
      json: async () => payload,
    });

    const result = await api.getBulkEmailQuota();

    expect(fetchMock).toHaveBeenCalledWith("/api/bulk-email/quota", expect.any(Object));
    expect(result).toEqual(payload);
  });
});
