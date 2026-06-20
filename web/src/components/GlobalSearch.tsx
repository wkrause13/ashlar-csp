import { useState, useEffect, useCallback } from "react";
import { useNavigate } from "react-router-dom";
import { useQuery } from "@tanstack/react-query";
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { Badge } from "@/components/ui/badge";
import { Building2, User, DollarSign, Loader2, Phone, Mail, Calendar, Ticket } from "lucide-react";
import { formatDistanceToNow } from "date-fns";
import { api } from "@/api/client";
import { isExCustomer } from "@/lib/account-type";
import type { SearchResult, InteractionResult } from "@/api/types";

const SOURCE_TYPE_ICONS: Record<string, typeof Phone> = {
  gong_call: Phone,
  gmail_email: Mail,
  calendar_event: Calendar,
  zendesk_ticket: Ticket,
  zendesk_comment: Ticket,
};

const SOURCE_TYPE_LABELS: Record<string, string> = {
  gong_call: "Call",
  gmail_email: "Email",
  calendar_event: "Meeting",
  zendesk_ticket: "Ticket",
  zendesk_comment: "Ticket",
};

// Maps source types to modal types for deep linking
const SOURCE_TYPE_TO_MODAL: Record<string, string> = {
  gong_call: "call",
  gmail_email: "email",
  calendar_event: "meeting",
  zendesk_ticket: "ticket",
  zendesk_comment: "ticket",
  github_issue: "github-issue",
  activity_log: "logged",
};

function formatRelativeDate(dateString: string): string {
  try {
    return formatDistanceToNow(new Date(dateString), { addSuffix: true });
  } catch {
    return "";
  }
}

interface GlobalSearchProps {
  open: boolean;
  onOpenChange: (open: boolean) => void;
}

export function GlobalSearch({ open, onOpenChange }: GlobalSearchProps) {
  const navigate = useNavigate();
  const [searchQuery, setSearchQuery] = useState("");
  const [debouncedQuery, setDebouncedQuery] = useState("");

  // Debounce the search query
  useEffect(() => {
    const timer = setTimeout(() => {
      setDebouncedQuery(searchQuery);
    }, 300);
    return () => clearTimeout(timer);
  }, [searchQuery]);

  // Handle open change with state reset
  const handleOpenChange = useCallback((newOpen: boolean) => {
    if (!newOpen) {
      setSearchQuery("");
      setDebouncedQuery("");
    }
    onOpenChange(newOpen);
  }, [onOpenChange]);

  const { data: searchResults, isLoading } = useQuery({
    queryKey: ["global-search", debouncedQuery],
    queryFn: () => api.globalSearch(debouncedQuery),
    enabled: debouncedQuery.length >= 2,
    staleTime: 1000 * 60, // 1 minute
  });

  const handleSelect = useCallback(
    (result: SearchResult) => {
      handleOpenChange(false);
      switch (result.type) {
        case "company":
          navigate(`/accounts/${result.id}/overview`);
          break;
        case "contact":
          navigate(`/contacts/${result.id}`);
          break;
        case "opportunity":
          navigate(`/data/opportunities/${result.id}`);
          break;
      }
    },
    [navigate, handleOpenChange]
  );

  const handleInteractionSelect = useCallback(
    (result: InteractionResult) => {
      handleOpenChange(false);
      const modalType = SOURCE_TYPE_TO_MODAL[result.sourceType] || "ticket";
      navigate(`/accounts/${result.companyId}/overview?modal=${modalType}&itemId=${result.interactionId}`);
    },
    [navigate, handleOpenChange]
  );

  const hasResults =
    searchResults &&
    (searchResults.results.companies.length > 0 ||
      searchResults.results.contacts.length > 0 ||
      searchResults.results.opportunities.length > 0 ||
      (searchResults.results.interactions?.length ?? 0) > 0);

  return (
    <CommandDialog open={open} onOpenChange={handleOpenChange} shouldFilter={false}>
      <CommandInput
        placeholder="Search accounts, contacts, opportunities..."
        value={searchQuery}
        onValueChange={setSearchQuery}
      />
      <CommandList>
        {isLoading && debouncedQuery.length >= 2 && (
          <div className="flex items-center justify-center py-6">
            <Loader2 className="h-6 w-6 animate-spin text-muted-foreground" />
          </div>
        )}

        {!isLoading && debouncedQuery.length >= 2 && !hasResults && (
          <CommandEmpty>No results found.</CommandEmpty>
        )}

        {debouncedQuery.length < 2 && (
          <div className="py-6 text-center text-sm text-muted-foreground">
            Type at least 2 characters to search...
          </div>
        )}

        {searchResults?.results.companies &&
          searchResults.results.companies.length > 0 && (
            <CommandGroup heading="Accounts">
              {searchResults.results.companies.map((result) => (
                <CommandItem
                  key={result.id}
                  value={`company-${result.id}-${result.name}`}
                  onSelect={() => handleSelect(result)}
                  className="cursor-pointer"
                >
                  <Building2 className="mr-2 h-4 w-4 text-primary" />
                  <span>{result.name}</span>
                  {isExCustomer(result.sfAccountType) && (
                    <Badge
                      variant="outline"
                      className="ml-2 border-red-300 bg-red-50 text-red-700 hover:bg-red-50"
                    >
                      Ex-Customer
                    </Badge>
                  )}
                </CommandItem>
              ))}
            </CommandGroup>
          )}

        {searchResults?.results.contacts &&
          searchResults.results.contacts.length > 0 && (
            <CommandGroup heading="Contacts">
              {searchResults.results.contacts.map((result) => (
                <CommandItem
                  key={result.id}
                  value={`contact-${result.id}-${result.name}`}
                  onSelect={() => handleSelect(result)}
                  className="cursor-pointer"
                >
                  <User className="mr-2 h-4 w-4 text-blue-500" />
                  <div className="flex flex-col">
                    <span>{result.name}</span>
                    {(result.subtitle || result.companyName) && (
                      <span className="text-xs text-muted-foreground">
                        {result.subtitle}
                        {result.subtitle && result.companyName && " · "}
                        {result.companyName}
                      </span>
                    )}
                  </div>
                </CommandItem>
              ))}
            </CommandGroup>
          )}

        {searchResults?.results.opportunities &&
          searchResults.results.opportunities.length > 0 && (
            <CommandGroup heading="Opportunities">
              {searchResults.results.opportunities.map((result) => (
                <CommandItem
                  key={result.id}
                  value={`opportunity-${result.id}-${result.name}`}
                  onSelect={() => handleSelect(result)}
                  className="cursor-pointer"
                >
                  <DollarSign className="mr-2 h-4 w-4 text-green-500" />
                  <div className="flex flex-col">
                    <span>{result.name}</span>
                    {result.subtitle && (
                      <span className="text-xs text-muted-foreground">
                        {result.subtitle}
                      </span>
                    )}
                  </div>
                </CommandItem>
              ))}
            </CommandGroup>
          )}

        {searchResults?.results.interactions &&
          searchResults.results.interactions.length > 0 && (
            <CommandGroup heading="Related Activity">
              {searchResults.results.interactions.map((result) => {
                const Icon = SOURCE_TYPE_ICONS[result.sourceType] || Ticket;
                const typeLabel = SOURCE_TYPE_LABELS[result.sourceType] || result.sourceType;
                return (
                  <CommandItem
                    key={result.id}
                    value={`interaction-${result.id}-${result.title}`}
                    onSelect={() => handleInteractionSelect(result)}
                    className="cursor-pointer"
                  >
                    <Icon className="mr-2 h-4 w-4 text-muted-foreground" />
                    <div className="flex flex-col min-w-0 flex-1">
                      <span className="truncate">{result.title}</span>
                      <span className="text-xs text-muted-foreground truncate">
                        {result.companyName} · {typeLabel} · {formatRelativeDate(result.occurredAt)}
                      </span>
                    </div>
                  </CommandItem>
                );
              })}
            </CommandGroup>
          )}
      </CommandList>
    </CommandDialog>
  );
}
