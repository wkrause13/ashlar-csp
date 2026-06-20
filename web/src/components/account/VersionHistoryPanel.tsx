import type { ReactNode } from "react";
import { useState } from "react";
import {
  useMutation,
  useQuery,
  useQueryClient,
  type QueryKey,
  type UseQueryResult,
} from "@tanstack/react-query";
import { ChevronLeft, History, Loader2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from "@/components/ui/alert-dialog";
import type { VersionSummary } from "@/api/types";

export interface VersionHistoryPanelProps<TDetail> {
  open: boolean;
  onOpenChange: (open: boolean) => void;
  /** Sheet title, e.g. "Architecture Doc History". */
  title: string;
  listQueryKey: QueryKey;
  listQueryFn: () => Promise<VersionSummary[]>;
  previewQueryKey: (versionNumber: number) => QueryKey;
  previewQueryFn: (versionNumber: number) => Promise<TDetail>;
  renderPreview: (detail: TDetail) => ReactNode;
  onRevert: (versionNumber: number) => Promise<void>;
  /** Optional callback fired after a successful revert (e.g. invalidate live queries). */
  onAfterRevert?: () => void;
}

export function VersionHistoryPanel<TDetail>({
  open,
  onOpenChange,
  title,
  listQueryKey,
  listQueryFn,
  previewQueryKey,
  previewQueryFn,
  renderPreview,
  onRevert,
  onAfterRevert,
}: VersionHistoryPanelProps<TDetail>) {
  const [selectedVersion, setSelectedVersion] = useState<number | null>(null);
  const [confirmOpen, setConfirmOpen] = useState(false);
  const queryClient = useQueryClient();

  const versionsQuery = useQuery({
    queryKey: listQueryKey,
    queryFn: listQueryFn,
    enabled: open,
  });

  const previewQuery = useQuery<TDetail>({
    queryKey:
      selectedVersion !== null ? previewQueryKey(selectedVersion) : ["__noop__"],
    queryFn: () => previewQueryFn(selectedVersion as number),
    enabled: open && selectedVersion !== null,
  });

  const revertMutation = useMutation({
    mutationFn: (v: number) => onRevert(v),
    onSuccess: () => {
      // Caller is responsible for invalidating live queries; we invalidate the versions list.
      queryClient.invalidateQueries({ queryKey: listQueryKey });
      setConfirmOpen(false);
      setSelectedVersion(null);
      onOpenChange(false);
      onAfterRevert?.();
    },
  });

  // Reset preview/confirm state when the sheet closes.
  const handleOpenChange = (next: boolean) => {
    if (!next) {
      setSelectedVersion(null);
      setConfirmOpen(false);
    }
    onOpenChange(next);
  };

  return (
    <Sheet open={open} onOpenChange={handleOpenChange}>
      <SheetContent side="right" className="w-full sm:max-w-2xl overflow-y-auto">
        <SheetHeader>
          <SheetTitle className="flex items-center gap-2">
            {selectedVersion !== null ? (
              <button
                type="button"
                onClick={() => setSelectedVersion(null)}
                className="inline-flex items-center text-sm text-muted-foreground hover:text-foreground"
              >
                <ChevronLeft className="h-4 w-4 mr-1" />
                Back
              </button>
            ) : (
              <History className="h-5 w-5" />
            )}
            <span>
              {title}
              {selectedVersion !== null ? ` — v${selectedVersion}` : ""}
            </span>
          </SheetTitle>
          {selectedVersion === null && (
            <SheetDescription>
              Older versions are shown newest first. Click a version to preview,
              then revert if needed.
            </SheetDescription>
          )}
        </SheetHeader>

        <div className="mt-4">
          {selectedVersion === null ? (
            <VersionList
              query={versionsQuery}
              onSelect={(v) => setSelectedVersion(v)}
            />
          ) : (
            <VersionPreview
              query={previewQuery}
              renderPreview={renderPreview}
              versionNumber={selectedVersion}
              confirmOpen={confirmOpen}
              onConfirmOpenChange={setConfirmOpen}
              onRevertConfirm={() => revertMutation.mutate(selectedVersion)}
              revertPending={revertMutation.isPending}
            />
          )}
        </div>
      </SheetContent>
    </Sheet>
  );
}

function VersionList({
  query,
  onSelect,
}: {
  query: UseQueryResult<VersionSummary[], Error>;
  onSelect: (v: number) => void;
}) {
  if (query.isLoading) {
    return <Loader2 className="h-5 w-5 animate-spin mx-auto" />;
  }
  if (query.isError) {
    return <p className="text-sm text-destructive">Failed to load versions</p>;
  }
  const versions = query.data ?? [];
  if (versions.length === 0) {
    return <p className="text-sm text-muted-foreground">No prior versions yet.</p>;
  }
  return (
    <ul className="divide-y border rounded-md">
      {versions.map((v) => (
        <li key={v.versionNumber}>
          <button
            type="button"
            onClick={() => onSelect(v.versionNumber)}
            className="w-full px-3 py-2 text-left hover:bg-muted/50 flex items-center justify-between"
          >
            <div>
              <p className="font-medium">v{v.versionNumber}</p>
              {v.description && (
                <p className="text-xs text-muted-foreground italic">
                  {v.description}
                </p>
              )}
            </div>
            <div className="text-right text-xs text-muted-foreground">
              <p>{v.createdBy?.name ?? "Unknown"}</p>
              <p>{new Date(v.createdAt).toLocaleString()}</p>
            </div>
          </button>
        </li>
      ))}
    </ul>
  );
}

function VersionPreview<TDetail>({
  query,
  renderPreview,
  versionNumber,
  confirmOpen,
  onConfirmOpenChange,
  onRevertConfirm,
  revertPending,
}: {
  query: UseQueryResult<TDetail, Error>;
  renderPreview: (detail: TDetail) => ReactNode;
  versionNumber: number;
  confirmOpen: boolean;
  onConfirmOpenChange: (open: boolean) => void;
  onRevertConfirm: () => void;
  revertPending: boolean;
}) {
  if (query.isLoading) {
    return <Loader2 className="h-5 w-5 animate-spin mx-auto" />;
  }
  if (query.isError || !query.data) {
    return <p className="text-sm text-destructive">Failed to load preview</p>;
  }
  return (
    <div className="space-y-4">
      <div className="border rounded-md p-3 bg-muted/30">
        {renderPreview(query.data)}
      </div>
      <AlertDialog open={confirmOpen} onOpenChange={onConfirmOpenChange}>
        <AlertDialogTrigger asChild>
          <Button disabled={revertPending}>
            {revertPending && (
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
            )}
            Revert to this version
          </Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Revert to v{versionNumber}?</AlertDialogTitle>
            <AlertDialogDescription>
              This will create a new version matching v{versionNumber}. The
              current state will remain in history.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={onRevertConfirm}
              disabled={revertPending}
            >
              Confirm revert
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  );
}
