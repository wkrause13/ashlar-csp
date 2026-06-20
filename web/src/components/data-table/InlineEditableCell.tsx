import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";
import { Loader2 } from "lucide-react";
import { MarkdownTextarea } from "@/components/ui/markdown-textarea";
import { cn } from "@/lib/utils";
import { MarkdownRenderer } from "@/components/ui/markdown-renderer";

interface InlineEditableCellProps {
  value: string | null;
  companyId: string;
  field: string;
  maxPreviewLength?: number;
}

export function InlineEditableCell({
  value,
  companyId,
  field,
  maxPreviewLength = 150,
}: InlineEditableCellProps) {
  const [isEditing, setIsEditing] = useState(false);
  const [editValue, setEditValue] = useState(value || "");
  const [isExpanded, setIsExpanded] = useState(false);
  const queryClient = useQueryClient();

  // Update mutation with optimistic updates
  const updateMutation = useMutation({
    mutationFn: (newValue: string) =>
      api.updateCompany(companyId, { [field]: newValue || null } as any),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["entities", "companies"] });
      setIsEditing(false);
    },
    onError: (error) => {
      console.error("Failed to update field:", error);
      // Revert to original value on error
      setEditValue(value || "");
      setIsEditing(false);
    },
  });

  const handleStartEdit = () => {
    setEditValue(value || "");
    setIsEditing(true);
    setIsExpanded(true);
  };

  const handleSave = () => {
    if (editValue === value) {
      setIsEditing(false);
      return;
    }
    updateMutation.mutate(editValue);
  };

  const handleCancel = () => {
    setEditValue(value || "");
    setIsEditing(false);
    setIsExpanded(false);
  };

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === "Escape") {
      e.preventDefault();
      handleCancel();
    } else if (e.key === "Enter" && (e.metaKey || e.ctrlKey)) {
      // Cmd+Enter / Ctrl+Enter to save
      e.preventDefault();
      handleSave();
    }
  };

  const handleClick = (e: React.MouseEvent) => {
    e.stopPropagation(); // Prevent row click navigation
    if (!isEditing) {
      handleStartEdit();
    }
  };

  // Truncate long preview text
  const shouldTruncate = !isExpanded && value && value.length > maxPreviewLength;
  const previewText = shouldTruncate ? value.slice(0, maxPreviewLength) + "..." : value;

  if (isEditing) {
    return (
      <div
        className="inline-edit-cell editing"
        onClick={(e) => e.stopPropagation()}
        style={{ minWidth: "300px" }}
      >
        <MarkdownTextarea
          value={editValue}
          onChange={setEditValue}
          onBlur={handleSave}
          onKeyDown={handleKeyDown}
          autoFocus
          className={cn("min-h-[100px] max-h-[400px] text-sm", "font-mono")}
          placeholder="Add notes..."
          editorLabel="Company notes markdown editor"
          previewClassName="max-h-[200px] overflow-y-auto"
        />
        {updateMutation.isPending && (
          <div className="flex items-center gap-2 mt-1 text-xs text-muted-foreground">
            <Loader2 className="h-3 w-3 animate-spin" />
            Saving...
          </div>
        )}
        <div className="flex gap-2 mt-1 text-xs text-muted-foreground">
          <span>Cmd+Enter: save</span>
          <span>Esc: cancel</span>
        </div>
      </div>
    );
  }

  return (
    <div
      className={cn(
        "inline-edit-cell preview",
        "cursor-pointer hover:bg-muted/50",
        "markdown-content",
        "block min-h-[40px] p-2 -m-2" // Fill cell and extend click area
      )}
      onClick={handleClick}
      style={{ maxWidth: "450px" }}
    >
      {!value ? (
        <span className="text-muted-foreground italic text-sm">Click to add notes...</span>
      ) : (
        <div className={cn(isExpanded && "expanded")}>
          <MarkdownRenderer variant="compact" allowHtml>{previewText ?? ""}</MarkdownRenderer>
          {shouldTruncate && (
            <button
              className="text-primary text-xs hover:underline mt-1"
              onClick={(e) => {
                e.stopPropagation();
                setIsExpanded(true);
              }}
            >
              Show more
            </button>
          )}
        </div>
      )}
    </div>
  );
}
