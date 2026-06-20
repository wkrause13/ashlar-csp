import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Input } from "@/components/ui/input";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { Columns3, GripVertical } from "lucide-react";
import type { ColumnConfig, FieldMetadata } from "./types";

interface ColumnManagerProps {
  columns: ColumnConfig[];
  metadata: FieldMetadata[];
  onChange: (columns: ColumnConfig[]) => void;
}

export function ColumnManager({
  columns,
  metadata,
  onChange,
}: ColumnManagerProps) {
  const [open, setOpen] = useState(false);
  const [localColumns, setLocalColumns] = useState<ColumnConfig[]>(columns);
  const [draggedIndex, setDraggedIndex] = useState<number | null>(null);

  // Build a map of field name to metadata for quick lookup
  const metadataMap = new Map(metadata.map((m) => [m.name, m]));

  // Handle opening the dialog
  const handleOpen = (isOpen: boolean) => {
    if (isOpen) {
      // Merge current columns with any new fields from metadata
      const existingFields = new Set(columns.map((c) => c.field));
      const newFields = metadata
        .filter((m) => !existingFields.has(m.name))
        .map((m) => ({
          field: m.name,
          width: 150,
          visible: false,
        }));
      setLocalColumns([...columns, ...newFields]);
    }
    setOpen(isOpen);
  };

  // Toggle column visibility
  const toggleVisibility = (field: string) => {
    setLocalColumns((prev) =>
      prev.map((col) =>
        col.field === field ? { ...col, visible: !col.visible } : col
      )
    );
  };

  // Update column width
  const updateWidth = (field: string, width: number) => {
    setLocalColumns((prev) =>
      prev.map((col) =>
        col.field === field ? { ...col, width: Math.max(50, width) } : col
      )
    );
  };

  // Handle drag start
  const handleDragStart = (index: number) => {
    setDraggedIndex(index);
  };

  // Handle drag over
  const handleDragOver = (e: React.DragEvent, index: number) => {
    e.preventDefault();
    if (draggedIndex === null || draggedIndex === index) return;

    const newColumns = [...localColumns];
    const draggedColumn = newColumns[draggedIndex];
    newColumns.splice(draggedIndex, 1);
    newColumns.splice(index, 0, draggedColumn);
    setLocalColumns(newColumns);
    setDraggedIndex(index);
  };

  // Handle drag end
  const handleDragEnd = () => {
    setDraggedIndex(null);
  };

  // Apply changes
  const handleApply = () => {
    onChange(localColumns);
    setOpen(false);
  };

  // Select all columns
  const selectAll = () => {
    setLocalColumns((prev) => prev.map((col) => ({ ...col, visible: true })));
  };

  // Deselect all columns
  const deselectAll = () => {
    setLocalColumns((prev) => prev.map((col) => ({ ...col, visible: false })));
  };

  // Separate visible and hidden columns
  const visibleColumns = localColumns.filter((c) => c.visible);
  const hiddenColumns = localColumns
    .filter((c) => !c.visible)
    .sort((a, b) => {
      const labelA = (metadataMap.get(a.field)?.label ?? a.field).toLowerCase();
      const labelB = (metadataMap.get(b.field)?.label ?? b.field).toLowerCase();
      return labelA.localeCompare(labelB);
    });

  const visibleCount = visibleColumns.length;

  // Get the index in localColumns for a given column
  const getColumnIndex = (field: string) =>
    localColumns.findIndex((c) => c.field === field);

  return (
    <Dialog open={open} onOpenChange={handleOpen}>
      <DialogTrigger asChild>
        <Button variant="outline" size="sm">
          <Columns3 className="h-4 w-4 mr-1" />
          Columns ({visibleCount})
        </Button>
      </DialogTrigger>
      <DialogContent className="max-w-md max-h-[80vh] overflow-hidden flex flex-col">
        <DialogHeader>
          <DialogTitle>Manage Columns</DialogTitle>
          <DialogDescription>
            Select which columns to show and drag to reorder. Active columns can
            be reordered.
          </DialogDescription>
        </DialogHeader>

        <div className="flex gap-2 mb-2">
          <Button variant="outline" size="sm" onClick={selectAll}>
            Select All
          </Button>
          <Button variant="outline" size="sm" onClick={deselectAll}>
            Deselect All
          </Button>
        </div>

        <div className="flex-1 overflow-y-auto space-y-1 pr-2">
          {/* Active columns - user-defined order, draggable */}
          {visibleColumns.length > 0 && (
            <>
              <div className="text-xs font-medium text-muted-foreground uppercase tracking-wide py-1">
                Active Columns
              </div>
              {visibleColumns.map((col) => {
                const index = getColumnIndex(col.field);
                const fieldMeta = metadataMap.get(col.field);
                return (
                  <div
                    key={col.field}
                    draggable
                    onDragStart={() => handleDragStart(index)}
                    onDragOver={(e) => handleDragOver(e, index)}
                    onDragEnd={handleDragEnd}
                    className={`flex items-center gap-2 p-2 rounded border bg-background cursor-move ${
                      draggedIndex === index ? "opacity-50" : ""
                    }`}
                  >
                    <GripVertical className="h-4 w-4 text-muted-foreground shrink-0" />
                    <Checkbox
                      checked={col.visible}
                      onCheckedChange={() => toggleVisibility(col.field)}
                    />
                    <span className="flex-1 text-sm truncate">
                      {fieldMeta?.label ?? col.field}
                    </span>
                    <Input
                      type="number"
                      value={col.width}
                      onChange={(e) =>
                        updateWidth(col.field, parseInt(e.target.value) || 100)
                      }
                      className="w-20 h-8 text-sm"
                      min={50}
                      max={500}
                    />
                    <span className="text-xs text-muted-foreground">px</span>
                  </div>
                );
              })}
            </>
          )}

          {/* Inactive columns - sorted alphabetically */}
          {hiddenColumns.length > 0 && (
            <>
              <div className="text-xs font-medium text-muted-foreground uppercase tracking-wide py-1 mt-3">
                Available Columns
              </div>
              {hiddenColumns.map((col) => {
                const fieldMeta = metadataMap.get(col.field);
                return (
                  <div
                    key={col.field}
                    className="flex items-center gap-2 p-2 rounded border bg-background/50"
                  >
                    <div className="w-4 shrink-0" /> {/* Spacer for alignment */}
                    <Checkbox
                      checked={col.visible}
                      onCheckedChange={() => toggleVisibility(col.field)}
                    />
                    <span className="flex-1 text-sm truncate text-muted-foreground">
                      {fieldMeta?.label ?? col.field}
                    </span>
                    <Input
                      type="number"
                      value={col.width}
                      onChange={(e) =>
                        updateWidth(col.field, parseInt(e.target.value) || 100)
                      }
                      className="w-20 h-8 text-sm"
                      min={50}
                      max={500}
                    />
                    <span className="text-xs text-muted-foreground">px</span>
                  </div>
                );
              })}
            </>
          )}
        </div>

        <DialogFooter className="mt-4">
          <Button variant="outline" onClick={() => setOpen(false)}>
            Cancel
          </Button>
          <Button onClick={handleApply}>Apply</Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  );
}
