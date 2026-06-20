import type { SyncCursor } from "@/api/types";
import { cn } from "@/lib/utils";

export interface SyncSourceCardProps {
  cursor: SyncCursor;
}

export function SyncSourceCard({ cursor }: SyncSourceCardProps) {
  const isError = cursor.status === "failed";

  return (
    <div className={cn(
      "border rounded-md p-3 shadow-sm transition-all",
      isError ? "bg-red-50/30 border-red-100" : "bg-card border-border/50",
      "hover:shadow-md"
    )}>
      <div className="flex justify-between items-center mb-2">
        <h3 className="text-sm font-bold truncate mr-2">{cursor.objectName}</h3>
        <span
          className={cn(
            "px-1.5 py-0.5 text-[10px] uppercase tracking-wider rounded font-bold border",
            cursor.status === "success" && "bg-green-50 text-green-700 border-green-200",
            cursor.status === "failed" && "bg-red-100 text-red-700 border-red-300",
            cursor.status === "in_progress" && "bg-blue-50 text-blue-700 border-blue-200 animate-pulse"
          )}
        >
          {cursor.status.replace('_', ' ')}
        </span>
      </div>

      <div className="grid grid-cols-2 gap-3 text-[11px]">
        <div>
           <span className="block text-[9px] uppercase font-semibold text-muted-foreground tracking-tight">Records Synced</span>
           <span className="font-mono text-foreground font-semibold text-base">{cursor.recordsSynced.toLocaleString()}</span>
        </div>
        <div className="text-right">
           <span className="block text-[9px] uppercase font-semibold text-muted-foreground tracking-tight">Last Activity</span>
           <span className="font-medium text-foreground block">
             {cursor.lastSyncAt ? new Date(cursor.lastSyncAt).toLocaleTimeString([], {hour: '2-digit', minute:'2-digit', second: '2-digit'}) : "Never"}
           </span>
           <span className="text-[9px] opacity-60 block">
             {cursor.lastSyncAt ? new Date(cursor.lastSyncAt).toLocaleDateString() : ""}
           </span>
        </div>
      </div>

      {cursor.errorMessage && (
        <div className="mt-3 p-2 bg-red-100/50 text-red-800 text-[10px] rounded border border-red-200 font-mono break-all line-clamp-3" title={cursor.errorMessage}>
          {cursor.errorMessage}
        </div>
      )}
    </div>
  );
}
