import { useState, useEffect } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Pencil, Lock } from 'lucide-react'
import type { FilterCategory, SavedFilter } from '@/api/types'

// Radix Select disallows an empty-string value, so use a sentinel for "no category".
const UNCATEGORIZED_VALUE = '__uncategorized__'

interface RenameViewDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  view: SavedFilter | null
  categories: FilterCategory[]
  onSave: (
    id: string,
    name: string,
    description?: string,
    isPrivate?: boolean,
    categoryId?: string,
  ) => void
}

export function RenameViewDialog({
  open,
  onOpenChange,
  view,
  categories,
  onSave,
}: RenameViewDialogProps) {
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [isPrivate, setIsPrivate] = useState(false)
  const [categoryId, setCategoryId] = useState(UNCATEGORIZED_VALUE)

  // Populate form when view changes
  useEffect(() => {
    if (view) {
      setName(view.name)
      setDescription(view.description || '')
      setIsPrivate(view.isPrivate || false)
      setCategoryId(view.categoryId || UNCATEGORIZED_VALUE)
    }
  }, [view])

  const handleSave = () => {
    if (!name.trim() || !view) return
    const resolvedCategoryId =
      categoryId === UNCATEGORIZED_VALUE ? undefined : categoryId
    onSave(
      view.id,
      name.trim(),
      description.trim() || undefined,
      isPrivate,
      resolvedCategoryId,
    )
    onOpenChange(false)
  }

  const isValid = name.trim().length > 0

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md glass-card">
        <DialogHeader>
          <DialogTitle className="font-display flex items-center gap-2">
            <Pencil className="h-4 w-4 text-violet-400" />
            Edit View
          </DialogTitle>
          <DialogDescription>
            Update the name, category, and description of your saved view.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          {/* View Name */}
          <div className="space-y-2">
            <Label htmlFor="view-name">View Name</Label>
            <Input
              id="view-name"
              placeholder="e.g., At Risk Accounts"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="bg-secondary/50"
              autoFocus
            />
          </div>

          {/* Category */}
          <div className="space-y-2">
            <Label htmlFor="view-category">Category</Label>
            <Select value={categoryId} onValueChange={setCategoryId}>
              <SelectTrigger id="view-category" className="bg-secondary/50">
                <SelectValue placeholder="Select a category" />
              </SelectTrigger>
              <SelectContent className="glass-card">
                <SelectItem value={UNCATEGORIZED_VALUE}>Uncategorized</SelectItem>
                {categories.map((category) => (
                  <SelectItem key={category.id} value={category.id}>
                    {category.name}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </div>

          {/* Description */}
          <div className="space-y-2">
            <Label htmlFor="view-description">
              Description <span className="text-muted-foreground">(optional)</span>
            </Label>
            <Input
              id="view-description"
              placeholder="Brief description of this view"
              value={description}
              onChange={(e) => setDescription(e.target.value)}
              className="bg-secondary/50"
            />
          </div>

          {/* Privacy Toggle */}
          <div className="flex items-center justify-between py-2 px-3 rounded-lg bg-secondary/30 border border-border/50">
            <div className="flex items-center gap-3">
              <Lock className="h-4 w-4 text-muted-foreground" />
              <div className="space-y-0.5">
                <Label htmlFor="private-view" className="text-sm font-medium cursor-pointer">
                  Private view
                </Label>
                <p className="text-xs text-muted-foreground">
                  Only you can see this view
                </p>
              </div>
            </div>
            <Switch
              id="private-view"
              checked={isPrivate}
              onCheckedChange={setIsPrivate}
            />
          </div>
        </div>

        <DialogFooter>
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
          >
            Cancel
          </Button>
          <Button
            onClick={handleSave}
            disabled={!isValid}
            className="bg-violet-600 hover:bg-violet-700 text-white"
          >
            Save Changes
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
