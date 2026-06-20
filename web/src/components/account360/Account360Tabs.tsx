import type { ReactNode } from "react";
import { useNavigate, useParams } from "react-router-dom";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";

export type Account360TabValue =
  | "overview"
  | "company"
  | "techstack"
  | "ppov"
  | "account-plan"
  | "plan"
  | "contacts"
  | "sources"
  | "hivemind"
  | "opportunity-sentiment";

type TabConfig = {
  value: Account360TabValue;
  label: string;
  requiresCompany?: boolean;
};

const ACCOUNT360_TABS: TabConfig[] = [
  { value: "overview", label: "Overview" },
  { value: "company", label: "Company Overview", requiresCompany: true },
  { value: "techstack", label: "Tech Stack", requiresCompany: true },
  { value: "ppov", label: "Solo PPoV", requiresCompany: true },
  { value: "account-plan", label: "Account Plan", requiresCompany: true },
  { value: "plan", label: "Plan on a Page" },
  { value: "contacts", label: "Contacts & Map", requiresCompany: true },
  { value: "sources", label: "Sources" },
  { value: "hivemind", label: "Signals" },
  { value: "opportunity-sentiment", label: "Opportunity & Sentiment", requiresCompany: true },
];

function getAccount360ActiveTab(value: string | undefined): Account360TabValue {
  return ACCOUNT360_TABS.some((tab) => tab.value === value)
    ? (value as Account360TabValue)
    : "overview";
}

export function Account360Tabs({
  hasCompany,
  children,
  className,
}: {
  hasCompany: boolean;
  children?: ReactNode;
  className?: string;
}) {
  const navigate = useNavigate();
  const { id, tab } = useParams<{ id: string; tab?: string }>();
  const currentTab = getAccount360ActiveTab(tab);

  const handleTabChange = (value: string) => {
    if (!id) return;
    navigate(`/account360/accounts/${id}/${value}`);
  };

  return (
    <Tabs value={currentTab} onValueChange={handleTabChange} className={className}>
      <div
        data-testid="account360-tabs-scroll"
        className="overflow-x-auto -mx-4 px-4 md:mx-0 md:px-0 scrollbar-hide"
      >
        <TabsList className="h-auto p-1 bg-muted/50 inline-flex w-max md:w-auto">
          {ACCOUNT360_TABS.map((tabConfig) => (
            <TabsTrigger
              key={tabConfig.value}
              value={tabConfig.value}
              disabled={tabConfig.requiresCompany && !hasCompany}
              className="gap-1.5 data-[state=active]:bg-background whitespace-nowrap"
            >
              {tabConfig.label}
            </TabsTrigger>
          ))}
        </TabsList>
      </div>
      {children}
    </Tabs>
  );
}
