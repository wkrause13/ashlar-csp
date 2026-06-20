import { useState, useCallback, createContext, useContext, useEffect } from "react";
import { useParams, useNavigate, Outlet, useLocation } from "react-router-dom";
import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import type { Company, UpdateCompanyRequest, SurfaceContext } from "@/api/types";
import { AccountHeader } from "./AccountHeader";
import { SummaryRail } from "./SummaryRail";
import { AccountTabs } from "./AccountTabs";
import { AIChat } from "@/components/ai-chat/AIChat";
import { getSummaryRailClass } from "./account-layout-classes";

export interface InvestigateTicketParams {
  subject: string;
  description?: string;
  product?: string;
  ticketId?: string;
}

interface AccountContextValue {
  company: Company;
  isEditing: boolean;
  setIsEditing: (editing: boolean) => void;
  editValues: UpdateCompanyRequest;
  setEditValues: React.Dispatch<React.SetStateAction<UpdateCompanyRequest>>;
  saveChanges: () => void;
  isSaving: boolean;
  cancelEditing: () => void;
  investigateTicket: (params: InvestigateTicketParams) => void;
  askAIAboutSurface: (surface: SurfaceContext) => void;
}

const AccountContext = createContext<AccountContextValue | null>(null);

// eslint-disable-next-line react-refresh/only-export-components
export function useAccountContext() {
  const context = useContext(AccountContext);
  if (!context) {
    throw new Error("useAccountContext must be used within AccountLayout");
  }
  return context;
}

export function AccountLayout() {
  const { id } = useParams<{ id: string }>();
  const navigate = useNavigate();
  const location = useLocation();
  const summaryRailClass = getSummaryRailClass();
  const queryClient = useQueryClient();
  const [isEditing, setIsEditing] = useState(false);
  const [editValues, setEditValues] = useState<UpdateCompanyRequest>({});
  const [pendingInvestigation, setPendingInvestigation] = useState<InvestigateTicketParams | null>(null);
  const [pendingSurface, setPendingSurface] = useState<SurfaceContext | null>(null);

  const investigateTicket = useCallback((params: InvestigateTicketParams) => {
    setPendingInvestigation(params);
  }, []);

  const askAIAboutSurface = useCallback((surface: SurfaceContext) => {
    setPendingSurface(surface);
  }, []);

  const { data: company, isLoading } = useQuery({
    queryKey: ["company", id],
    queryFn: () => api.getCompany(id!),
    enabled: !!id,
  });

  const updateMutation = useMutation({
    mutationFn: (data: UpdateCompanyRequest) => api.updateCompany(id!, data),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["company", id] });
      queryClient.invalidateQueries({ queryKey: ["companies"] });
      setIsEditing(false);
      setEditValues({});
    },
  });

  const startEditing = () => {
    if (!company) return;
    setEditValues({
      cseOwner: company.cseOwner ?? undefined,
      csComments: company.csComments ?? undefined,
      syncCadence: company.syncCadence ?? undefined,
      productionStatus: company.productionStatus ?? undefined,
      productionStatusNotes: company.productionStatusNotes ?? undefined,
      lifecyclePhase: company.lifecyclePhase ?? undefined,
      csTop30: company.csTop30 ?? undefined,
      successPlanUrl: company.successPlanUrl ?? undefined,
      csmHealthScore: company.csmHealthScore ?? undefined,
      csmRenewalNotes: company.csmRenewalNotes ?? undefined,
      // Technical fields (bidirectional sync)
      cloudProviders: company.cloudProviders ?? undefined,
      featuresUtilized: company.featuresUtilized ?? undefined,
      businessUseCases: company.businessUseCases ?? undefined,
      observabilitySolutions: company.observabilitySolutions ?? undefined,
    });
    setIsEditing(true);
  };

  const cancelEditing = () => {
    setIsEditing(false);
    setEditValues({});
  };

  const saveChanges = () => {
    updateMutation.mutate(editValues);
  };

  // Redirect to overview if at base path
  const currentPath = location.pathname;
  const basePath = `/accounts/${id}`;

  useEffect(() => {
    if (currentPath === basePath || currentPath === `${basePath}/`) {
      navigate(`${basePath}/overview`, { replace: true });
    }
  }, [currentPath, basePath, navigate]);

  if (isLoading) {
    return (
      <div className="flex items-center justify-center h-64 text-muted-foreground">
        Loading...
      </div>
    );
  }

  if (!company) {
    return (
      <div className="flex items-center justify-center h-64 text-muted-foreground">
        Company not found
      </div>
    );
  }

  const contextValue: AccountContextValue = {
    company,
    isEditing,
    setIsEditing: (editing) => {
      if (editing) {
        startEditing();
      } else {
        cancelEditing();
      }
    },
    editValues,
    setEditValues,
    saveChanges,
    isSaving: updateMutation.isPending,
    cancelEditing,
    investigateTicket,
    askAIAboutSurface,
  };

  return (
    <AccountContext.Provider value={contextValue}>
      <div className="flex flex-col h-full">
        {/* Header */}
        <AccountHeader />

        {/* Main content area: Rail + Tabs + Content */}
        <div className="flex flex-col lg:flex-row flex-1 gap-6 mt-6">
          {/* Center Content Area */}
          <div className="flex-1 min-w-0">
            <AccountTabs />
            <div className="mt-4">
              <Outlet />
            </div>
          </div>

          {/* Right Summary Rail - always visible; stacks below content on narrow screens, sits beside it from lg up. User can collapse via the rail's own toggle. */}
          <div className={summaryRailClass}>
            <SummaryRail />
          </div>
        </div>
      </div>

      {/* AI Chat Assistant */}
      <AIChat
        company={company}
        pendingInvestigation={pendingInvestigation}
        pendingSurface={pendingSurface}
        onInvestigationConsumed={() => setPendingInvestigation(null)}
        onSurfaceConsumed={() => setPendingSurface(null)}
      />
    </AccountContext.Provider>
  );
}
