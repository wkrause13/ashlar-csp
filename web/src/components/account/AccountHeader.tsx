import { useState } from "react";
import { useNavigate } from "react-router-dom";
import { Button } from "@/components/ui/button";
import { Badge } from "@/components/ui/badge";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { SalesforceLink } from "@/components/salesforce-link";
import {
  ArrowLeft,
  Save,
  X,
  AlertCircle,
  MessageSquare,
  CheckSquare,
  Edit,
} from "lucide-react";
import { useAccountContext } from "./AccountLayout";
import { LogActivityModal } from "./LogActivityModal";
import { CreateTaskModal } from "./CreateTaskModal";
import { isExCustomer, isStrategicAccount } from "@/lib/account-type";

export function AccountHeader() {
  const navigate = useNavigate();
  const {
    company,
    isEditing,
    setIsEditing,
    saveChanges,
    isSaving,
    cancelEditing,
  } = useAccountContext();
  const [isLogActivityOpen, setIsLogActivityOpen] = useState(false);
  const [isCreateTaskOpen, setIsCreateTaskOpen] = useState(false);
  const showExCustomerBadge = isExCustomer(company.sfAccountType);
  const showStrategicBadge = isStrategicAccount(company.customFields);
  const isAiExcluded = company.aiExcluded === true;

  return (
    <div className="space-y-4">
      {/* Top row: Back button, name, chips, actions */}
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-4">
          <Button
            variant="ghost"
            size="icon"
            onClick={() => navigate(-1)}
          >
            <ArrowLeft className="h-4 w-4" />
          </Button>

          <div className="flex items-center gap-3">
            <div>
              <div className="flex items-center gap-2">
                <h2 className="text-2xl font-bold tracking-tight">
                  {company.name || "Unnamed Account"}
                </h2>
                <SalesforceLink id={company.sourceId} />
              </div>
            </div>
          </div>
        </div>

        {/* Action buttons */}
        <div className="flex items-center gap-2">
          {isEditing ? (
            <>
              <Button
                variant="outline"
                onClick={cancelEditing}
                disabled={isSaving}
              >
                <X className="h-4 w-4 mr-2" />
                Cancel
              </Button>
              <Button onClick={saveChanges} disabled={isSaving}>
                <Save className="h-4 w-4 mr-2" />
                {isSaving ? "Saving..." : "Save Changes"}
              </Button>
            </>
          ) : (
            <>
              <Button variant="outline" size="sm" onClick={() => setIsLogActivityOpen(true)}>
                <MessageSquare className="h-4 w-4 mr-2" />
                Log Activity
              </Button>
              <Button variant="outline" size="sm" onClick={() => setIsCreateTaskOpen(true)}>
                <CheckSquare className="h-4 w-4 mr-2" />
                Create Task
              </Button>
              <Button onClick={() => {
                setIsEditing(true);
                navigate(`/accounts/${company.id}/details`);
              }}>
                <Edit className="h-4 w-4 mr-2" />
                Edit Account
              </Button>
            </>
          )}
        </div>
      </div>

      {/* Status chips row */}
      <div className="flex items-center gap-2 pl-14">
        {/* Salesforce Account Type */}
        {showExCustomerBadge && (
          <Badge
            variant="outline"
            className="border-red-300 bg-red-50 text-red-700 hover:bg-red-50"
          >
            Ex-Customer
          </Badge>
        )}

        {/* Strategic Account */}
        {showStrategicBadge && (
          <Badge
            variant="outline"
            className="border-purple-300 bg-purple-50 text-purple-700 hover:bg-purple-50"
          >
            Strategic Account
          </Badge>
        )}

        {/* Lifecycle Phase */}
        {company.lifecyclePhase && (
          <Badge variant="secondary">{company.lifecyclePhase}</Badge>
        )}

        {/* Production Status */}
        {company.productionStatus && (
          <Badge variant="outline">{company.productionStatus}</Badge>
        )}

        {/* CS Top 30 */}
        {company.csTop30 && (
          <Badge className="bg-blue-100 text-blue-800 hover:bg-blue-100">
            CS Top 30
          </Badge>
        )}

        {/* AI Exclusion */}
        {isAiExcluded && (
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Badge
                  variant="outline"
                  className="border-orange-400 bg-orange-50 text-orange-700 hover:bg-orange-50 cursor-help"
                >
                  <AlertCircle className="h-3 w-3 mr-1" />
                  AI Restricted
                </Badge>
              </TooltipTrigger>
              <TooltipContent side="bottom" className="max-w-xs">
                <div className="space-y-1">
                  <p className="font-medium">AI Exclusion Active</p>
                  {company.aiExclusionRestrictions ? (
                    <p className="text-xs text-muted-foreground whitespace-pre-wrap">
                      {company.aiExclusionRestrictions}
                    </p>
                  ) : (
                    <p className="text-xs text-muted-foreground">
                      This account has AI processing restrictions.
                    </p>
                  )}
                </div>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        )}

        {/* Sync Status Chip */}
        {company.localLastModified && (
          <TooltipProvider>
            <Tooltip>
              <TooltipTrigger asChild>
                <Badge
                  variant="outline"
                  className="text-orange-600 border-orange-300 bg-orange-50 cursor-help"
                >
                  <AlertCircle className="h-3 w-3 mr-1" />
                  Unsync'd
                </Badge>
              </TooltipTrigger>
              <TooltipContent side="bottom" className="max-w-xs">
                <div className="space-y-1">
                  <p className="font-medium">Unsynchronized local changes</p>
                  <p className="text-xs text-muted-foreground">
                    Modified locally on{" "}
                    {new Date(company.localLastModified).toLocaleString()}
                  </p>
                  <p className="text-xs">
                    Run{" "}
                    <code className="bg-muted px-1 rounded">
                      ./bin/app sync push
                    </code>{" "}
                    to push to Salesforce.
                  </p>
                </div>
              </TooltipContent>
            </Tooltip>
          </TooltipProvider>
        )}
      </div>

      <LogActivityModal
        companyId={company.id}
        open={isLogActivityOpen}
        onOpenChange={setIsLogActivityOpen}
      />

      <CreateTaskModal
        companyId={company.id}
        open={isCreateTaskOpen}
        onOpenChange={setIsCreateTaskOpen}
        onTaskCreated={() => setIsCreateTaskOpen(false)}
      />
    </div>
  );
}
