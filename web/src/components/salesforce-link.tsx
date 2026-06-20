import { Button } from "@/components/ui/button";
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip";

interface SalesforceLinkProps {
  id: string;
  type?: "Account" | "Contact" | "Opportunity" | "Lead";
  className?: string;
  size?: "sm" | "default" | "lg" | "icon";
}

export function SalesforceLink({
  id,
  type = "Account",
  className,
  size = "icon",
}: SalesforceLinkProps) {
  if (!id) return null;

  const url = `https://solo-io.lightning.force.com/lightning/r/${type}/${id}/view`;

  return (
    <TooltipProvider>
      <Tooltip>
        <TooltipTrigger asChild>
          <Button variant="ghost" size={size} className={className} asChild>
            <a href={url} target="_blank" rel="noopener noreferrer">
              <SalesforceIcon className="h-5 w-5 text-[#00A1E0]" />
              <span className="sr-only">Open in Salesforce</span>
            </a>
          </Button>
        </TooltipTrigger>
        <TooltipContent>
          <p>Open in Salesforce</p>
        </TooltipContent>
      </Tooltip>
    </TooltipProvider>
  );
}

function SalesforceIcon({ className }: { className?: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="currentColor"
      className={className}
      xmlns="http://www.w3.org/2000/svg"
    >
      <path d="M16.1 2.5c-.7 0-1.4.2-2 .5-1.1-.9-2.6-1.5-4.2-1.5C6.1 1.5 3 4.6 3 8.3c0 .5.1 1.1.2 1.6C1.4 10.7.2 12.3.2 14.1c0 2.2 1.6 4.1 3.7 4.5.3 1.9 2 3.4 4 3.4 1.7 0 3.2-1 3.9-2.5.5.2 1.1.3 1.7.3 2.5 0 4.5-2 4.5-4.5 0-.4-.1-.9-.2-1.3 1.8-.7 3.1-2.4 3.1-4.5 0-2.7-2.2-4.9-4.8-4.9-.1 0 0 0 0 0-.2-1.3-1.3-2.1-2.6-2.1H16.1z" />
    </svg>
  );
}
