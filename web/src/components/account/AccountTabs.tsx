import { useNavigate, useLocation, useParams } from "react-router-dom";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Badge } from "@/components/ui/badge";

interface TabConfig {
  value: string;
  label: string;
  count?: number;
}

const tabs: TabConfig[] = [
  { value: "overview", label: "Overview" },
  { value: "contacts", label: "Contacts", count: 0 },
  { value: "assets", label: "Assets", count: 0 },
  { value: "opportunities", label: "Opportunities" },
  { value: "sentiment", label: "Sentiment" },
  { value: "support", label: "Support", count: 0 },
  { value: "github_issues", label: "Github Issues", count: 0 },
  { value: "details", label: "Data / Details" },
  { value: "environments", label: "Environments" },
  { value: "architecture", label: "Architecture" },
];

export function AccountTabs() {
  const navigate = useNavigate();
  const location = useLocation();
  const { id } = useParams<{ id: string }>();

  // Extract current tab from pathname
  const pathParts = location.pathname.split("/");
  const currentTab = pathParts[3] || "overview";

  const handleTabChange = (value: string) => {
    navigate(`/accounts/${id}/${value}`);
  };

  return (
    <Tabs value={currentTab} onValueChange={handleTabChange}>
      <div className="overflow-x-auto -mx-4 px-4 md:mx-0 md:px-0 scrollbar-hide">
        <TabsList className="h-auto p-1 bg-muted/50 inline-flex w-max md:w-auto">
          {tabs.map((tab) => (
            <TabsTrigger
              key={tab.value}
              value={tab.value}
              className="gap-1.5 data-[state=active]:bg-background whitespace-nowrap"
            >
              {tab.label}
              {tab.count !== undefined && tab.count > 0 && (
                <Badge
                  variant="secondary"
                  className="h-5 px-1.5 text-xs font-normal"
                >
                  {tab.count}
                </Badge>
              )}
            </TabsTrigger>
          ))}
        </TabsList>
      </div>
    </Tabs>
  );
}
