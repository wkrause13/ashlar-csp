import { useState, useEffect } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogDescription,
  DialogFooter,
} from '@/components/ui/dialog'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { Switch } from '@/components/ui/switch'
import { cn } from '@/lib/utils'
import {
  Plus,
  FolderPlus,
  Filter,
  Columns,
  Layers,
  Folder,
  Star,
  Heart,
  Zap,
  Target,
  Flag,
  Bell,
  Clock,
  Users,
  Building2,
  TrendingUp,
  AlertTriangle,
  CheckCircle,
  XCircle,
  Lock,
  type LucideIcon,
} from 'lucide-react'
import type { FilterCategory, FilterGroup, ColumnConfig } from '@/api/types'

// Available icons for categories
const CATEGORY_ICONS: { name: string; icon: LucideIcon }[] = [
  { name: 'folder', icon: Folder },
  { name: 'star', icon: Star },
  { name: 'heart', icon: Heart },
  { name: 'zap', icon: Zap },
  { name: 'target', icon: Target },
  { name: 'flag', icon: Flag },
  { name: 'bell', icon: Bell },
  { name: 'clock', icon: Clock },
  { name: 'users', icon: Users },
  { name: 'building', icon: Building2 },
  { name: 'trending', icon: TrendingUp },
  { name: 'warning', icon: AlertTriangle },
  { name: 'check', icon: CheckCircle },
  { name: 'x', icon: XCircle },
]

export function getCategoryIcon(iconName?: string): LucideIcon {
  const found = CATEGORY_ICONS.find(i => i.name === iconName)
  return found?.icon ?? Folder
}

interface SaveFilterDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  categories: FilterCategory[]
  onSave: (data: {
    name: string
    categoryId: string
    newCategoryName?: string
    newCategoryIcon?: string
    description?: string
    isPrivate?: boolean
  }) => void
  filters: FilterGroup
  columns: ColumnConfig[]
  groupBy?: string | null
  groupByLabel?: string
}

const CREATE_NEW_CATEGORY_VALUE = '__create_new__'

export function SaveFilterDialog({
  open,
  onOpenChange,
  categories,
  onSave,
  filters,
  columns,
  groupBy,
  groupByLabel,
}: SaveFilterDialogProps) {
  const visibleColumnCount = columns.filter(c => c.visible).length
  const filterCount = filters.conditions.length
  const [name, setName] = useState('')
  const [categoryId, setCategoryId] = useState('')
  const [newCategoryName, setNewCategoryName] = useState('')
  const [newCategoryIcon, setNewCategoryIcon] = useState('folder')
  const [description, setDescription] = useState('')
  const [isCreatingCategory, setIsCreatingCategory] = useState(false)
  const [isPrivate, setIsPrivate] = useState(false)

  // Reset form when dialog opens/closes
  useEffect(() => {
    if (open) {
      setName('')
      setCategoryId(categories[0]?.id || '')
      setNewCategoryName('')
      setNewCategoryIcon('folder')
      setDescription('')
      setIsCreatingCategory(false)
      setIsPrivate(false)
    }
  }, [open, categories])

  const handleCategoryChange = (value: string) => {
    if (value === CREATE_NEW_CATEGORY_VALUE) {
      setIsCreatingCategory(true)
      setCategoryId('')
    } else {
      setIsCreatingCategory(false)
      setCategoryId(value)
    }
  }

  const handleSave = () => {
    if (!name.trim()) return
    if (!isCreatingCategory && !categoryId) return
    if (isCreatingCategory && !newCategoryName.trim()) return

    onSave({
      name: name.trim(),
      categoryId: isCreatingCategory ? '' : categoryId,
      newCategoryName: isCreatingCategory ? newCategoryName.trim() : undefined,
      newCategoryIcon: isCreatingCategory ? newCategoryIcon : undefined,
      description: description.trim() || undefined,
      isPrivate,
    })

    onOpenChange(false)
  }

  const isValid =
    name.trim() &&
    ((!isCreatingCategory && categoryId) ||
      (isCreatingCategory && newCategoryName.trim()))

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md glass-card">
        <DialogHeader>
          <DialogTitle className="font-display">Save View</DialogTitle>
          <DialogDescription>
            Save your current view configuration for quick access later.
          </DialogDescription>
        </DialogHeader>

        {/* What's being saved */}
        <div className="flex flex-wrap gap-3 py-2">
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-secondary/50 text-sm">
            <Filter className="h-3.5 w-3.5 text-violet-400" />
            <span className="text-muted-foreground">{filterCount} filter{filterCount !== 1 ? 's' : ''}</span>
          </div>
          <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-secondary/50 text-sm">
            <Columns className="h-3.5 w-3.5 text-violet-400" />
            <span className="text-muted-foreground">{visibleColumnCount} column{visibleColumnCount !== 1 ? 's' : ''}</span>
          </div>
          {groupBy && (
            <div className="flex items-center gap-2 px-3 py-1.5 rounded-lg bg-violet-500/15 text-sm">
              <Layers className="h-3.5 w-3.5 text-violet-400" />
              <span className="text-violet-400">Grouped by {groupByLabel || groupBy}</span>
            </div>
          )}
        </div>

        <div className="space-y-4 py-4">
          {/* View Name */}
          <div className="space-y-2">
            <Label htmlFor="filter-name">View Name</Label>
            <Input
              id="filter-name"
              placeholder="e.g., At Risk Accounts"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="bg-secondary/50"
            />
          </div>

          {/* Category Selection */}
          <div className="space-y-2">
            <Label htmlFor="category">Category</Label>
            {!isCreatingCategory ? (
              <Select
                value={categoryId}
                onValueChange={handleCategoryChange}
              >
                <SelectTrigger className="bg-secondary/50">
                  <SelectValue placeholder="Select a category" />
                </SelectTrigger>
                <SelectContent className="glass-card">
                  {categories.map((category) => (
                    <SelectItem key={category.id} value={category.id}>
                      {category.name}
                    </SelectItem>
                  ))}
                  <SelectItem
                    value={CREATE_NEW_CATEGORY_VALUE}
                    className="text-violet-400"
                  >
                    <span className="flex items-center gap-2">
                      <FolderPlus className="h-4 w-4" />
                      Create New Category
                    </span>
                  </SelectItem>
                </SelectContent>
              </Select>
            ) : (
              <div className="space-y-3">
                <div className="flex gap-2">
                  <Input
                    placeholder="New category name"
                    value={newCategoryName}
                    onChange={(e) => setNewCategoryName(e.target.value)}
                    className="bg-secondary/50"
                    autoFocus
                  />
                  <Button
                    variant="outline"
                    size="icon"
                    onClick={() => {
                      setIsCreatingCategory(false)
                      setCategoryId(categories[0]?.id || '')
                      setNewCategoryName('')
                      setNewCategoryIcon('folder')
                    }}
                    className="shrink-0"
                  >
                    ×
                  </Button>
                </div>
                {/* Icon Picker */}
                <div className="space-y-1.5">
                  <p className="text-xs text-muted-foreground">Choose an icon</p>
                  <div className="flex flex-wrap gap-1.5">
                    {CATEGORY_ICONS.map(({ name: iconName, icon: Icon }) => (
                      <button
                        key={iconName}
                        type="button"
                        onClick={() => setNewCategoryIcon(iconName)}
                        className={cn(
                          'flex h-8 w-8 items-center justify-center rounded-md border transition-all',
                          newCategoryIcon === iconName
                            ? 'border-violet-500 bg-violet-500/20 text-violet-400'
                            : 'border-border/50 bg-secondary/30 text-muted-foreground hover:border-border hover:text-foreground'
                        )}
                      >
                        <Icon className="h-4 w-4" />
                      </button>
                    ))}
                  </div>
                </div>
              </div>
            )}
          </div>

          {/* Description (Optional) */}
          <div className="space-y-2">
            <Label htmlFor="description">
              Description <span className="text-muted-foreground">(optional)</span>
            </Label>
            <Input
              id="description"
              placeholder="Brief description of this filter"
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
            <Plus className="h-4 w-4 mr-2" />
            Save View
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
