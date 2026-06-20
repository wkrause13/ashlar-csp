import { beforeEach, describe, expect, it, vi } from "vitest";
import { render, screen } from "@testing-library/react";
import { MemoryRouter } from "react-router-dom";
import type { Company } from "@/api/types";
import { AccountHeader } from "./AccountHeader";
import { useAccountContext } from "./AccountLayout";

vi.mock("./AccountLayout", () => ({
  useAccountContext: vi.fn(),
}));

vi.mock("@/components/salesforce-link", () => ({
  SalesforceLink: () => <span data-testid="salesforce-link" />,
}));

vi.mock("./LogActivityModal", () => ({
  LogActivityModal: () => null,
}));

vi.mock("./CreateTaskModal", () => ({
  CreateTaskModal: () => null,
}));

function buildCompany(overrides: Partial<Company> = {}): Company {
  return {
    id: "company-1",
    sourceId: "001xx000003DHP0AAO",
    name: "Acme Corp",
    website: null,
    description: null,
    icpFireLabel: null,
    icpIntentLabel: null,
    icpEngagementLabel: null,
    propensityType: null,
    churn: null,
    businessUseCases: null,
    clusterPoolSizeCores: null,
    cloudProviders: null,
    observabilitySolutions: null,
    architectureNotesProfileLink: null,
    csComments: null,
    csTop30: null,
    syncCadence: null,
    cseOwner: null,
    region: null,
    billingState: null,
    implementationOwnerRole: null,
    corpSlackChannels: null,
    publicSlackChannels: null,
    productsInProduction: null,
    csaOwner: null,
    csmOwner: null,
    csmOwnerExternalId: null,
    ownerEmail: null,
    featuresUtilized: null,
    successPlanUrl: null,
    logoUsage: null,
    referenceAssetsStatus: null,
    assetNotes: null,
    productionStatusNotes: null,
    productionStatus: null,
    lifecyclePhase: null,
    territoryName: null,
    accountRating: null,
    legalNotes: null,
    companyDomains: null,
    territoryRegion: null,
    geoAreaPuddle: null,
    ownerName: null,
    sfLastModified: null,
    localLastModified: null,
    createdAt: "2026-01-01T00:00:00Z",
    updatedAt: "2026-01-01T00:00:00Z",
    closedWonArr: null,
    csmHealthScore: null,
    csmRenewalNotes: null,
    enhancedSupportPresent: null,
    ...overrides,
  };
}

function renderHeader() {
  return render(
    <MemoryRouter>
      <AccountHeader />
    </MemoryRouter>
  );
}

describe("AccountHeader", () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  it("shows Ex-Customer badge when account type is Ex-Customer", () => {
    vi.mocked(useAccountContext).mockReturnValue({
      company: buildCompany({ sfAccountType: "Ex-Customer" }),
      isEditing: false,
      setIsEditing: vi.fn(),
      saveChanges: vi.fn(),
      isSaving: false,
      cancelEditing: vi.fn(),
      editValues: {},
      setEditValues: vi.fn(),
      investigateTicket: vi.fn(),
      askAIAboutSurface: vi.fn(),
    });

    renderHeader();

    expect(screen.getByText("Ex-Customer")).toBeInTheDocument();
  });

  it("does not show Ex-Customer badge for active customers", () => {
    vi.mocked(useAccountContext).mockReturnValue({
      company: buildCompany({ sfAccountType: "Customer" }),
      isEditing: false,
      setIsEditing: vi.fn(),
      saveChanges: vi.fn(),
      isSaving: false,
      cancelEditing: vi.fn(),
      editValues: {},
      setEditValues: vi.fn(),
      investigateTicket: vi.fn(),
      askAIAboutSurface: vi.fn(),
    });

    renderHeader();

    expect(screen.queryByText("Ex-Customer")).not.toBeInTheDocument();
  });

  it("shows Strategic Account badge when GTM strategic custom field is true", () => {
    vi.mocked(useAccountContext).mockReturnValue({
      company: buildCompany({
        customFields: { g_t_m__strategic__account: true },
      }),
      isEditing: false,
      setIsEditing: vi.fn(),
      saveChanges: vi.fn(),
      isSaving: false,
      cancelEditing: vi.fn(),
      editValues: {},
      setEditValues: vi.fn(),
      investigateTicket: vi.fn(),
      askAIAboutSurface: vi.fn(),
    });

    renderHeader();

    expect(screen.getByText("Strategic Account")).toBeInTheDocument();
  });

  it("does not show Strategic Account badge when GTM strategic custom field is absent or false", () => {
    vi.mocked(useAccountContext).mockReturnValue({
      company: buildCompany({
        customFields: { g_t_m__strategic__account: false },
      }),
      isEditing: false,
      setIsEditing: vi.fn(),
      saveChanges: vi.fn(),
      isSaving: false,
      cancelEditing: vi.fn(),
      editValues: {},
      setEditValues: vi.fn(),
      investigateTicket: vi.fn(),
      askAIAboutSurface: vi.fn(),
    });

    renderHeader();

    expect(screen.queryByText("Strategic Account")).not.toBeInTheDocument();
  });
});
