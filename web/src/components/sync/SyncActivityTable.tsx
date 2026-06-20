import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import type { AuditLog } from "@/api/types";
import { cn } from "@/lib/utils";

export interface SyncActivityTableProps {
  logs: AuditLog[];
  isLoading?: boolean;
}

export function SyncActivityTable({ logs, isLoading }: SyncActivityTableProps) {
  if (isLoading) {
    return <div className="p-8 text-center text-muted-foreground animate-pulse">Loading activity log...</div>;
  }

  return (
    <div className="border rounded-md overflow-hidden bg-card">
      <Table>
        <TableHeader className="bg-muted/30">
          <TableRow className="hover:bg-transparent">
            <TableHead className="h-9 py-0 text-[10px] uppercase font-bold tracking-wider">Timestamp</TableHead>
            <TableHead className="h-9 py-0 text-[10px] uppercase font-bold tracking-wider">Action</TableHead>
            <TableHead className="h-9 py-0 text-[10px] uppercase font-bold tracking-wider">Resource / Object</TableHead>
            <TableHead className="h-9 py-0 text-[10px] uppercase font-bold tracking-wider">User</TableHead>
            <TableHead className="h-9 py-0 text-[10px] uppercase font-bold tracking-wider text-right">Details</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {logs.length === 0 ? (
            <TableRow>
              <TableCell colSpan={5} className="text-center text-muted-foreground py-12 text-sm">
                No recent sync activity found
              </TableCell>
            </TableRow>
          ) : (
            logs.map((log) => (
              <TableRow key={log.id} className="h-9 group">
                <TableCell className="py-1 text-[11px] text-muted-foreground font-mono">
                  {new Date(log.createdAt).toLocaleString([], {
                    month: 'short',
                    day: 'numeric',
                    hour: '2-digit',
                    minute: '2-digit'
                  })}
                </TableCell>
                <TableCell className="py-1">
                  <span className={cn(
                    "px-1.5 py-0.5 rounded text-[10px] font-bold uppercase border",
                    log.action === 'reset' ? "bg-amber-50 text-amber-700 border-amber-200" : "bg-blue-50 text-blue-700 border-blue-200"
                  )}>
                    {log.action}
                  </span>
                </TableCell>
                <TableCell className="py-1 font-medium text-[12px]">
                   {log.resourceName || log.resourceId}
                </TableCell>
                <TableCell className="py-1 text-[11px] text-muted-foreground truncate max-w-[120px]" title={log.userEmail}>
                  {log.userEmail}
                </TableCell>
                <TableCell className="py-1 text-right">
                   {log.details && Object.keys(log.details).length > 0 && (
                     <span className="text-[10px] bg-secondary px-1.5 py-0.5 rounded text-secondary-foreground cursor-help opacity-0 group-hover:opacity-100 transition-opacity">
                       View JSON
                     </span>
                   )}
                </TableCell>
              </TableRow>
            ))
          )}
        </TableBody>
      </Table>
    </div>
  );
}
