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
import { cn } from '@/lib/utils'
import {
  Pencil,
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
  type LucideIcon,
} from 'lucide-react'
import type { FilterCategory } from '@/api/types'

// Available icons for categories (same as SaveFilterDialog)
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

interface EditCategoryDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  category: FilterCategory | null
  onSave: (id: string, name: string, icon: string) => void
}

export function EditCategoryDialog({
  open,
  onOpenChange,
  category,
  onSave,
}: EditCategoryDialogProps) {
  const [name, setName] = useState('')
  const [icon, setIcon] = useState('folder')

  // Populate form when category changes
  useEffect(() => {
    if (category) {
      setName(category.name)
      setIcon(category.icon || 'folder')
    }
  }, [category])

  const handleSave = () => {
    if (!name.trim() || !category) return
    onSave(category.id, name.trim(), icon)
    onOpenChange(false)
  }

  const isValid = name.trim().length > 0

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="sm:max-w-md glass-card">
        <DialogHeader>
          <DialogTitle className="font-display flex items-center gap-2">
            <Pencil className="h-4 w-4 text-violet-400" />
            Edit Category
          </DialogTitle>
          <DialogDescription>
            Customize your category name and icon.
          </DialogDescription>
        </DialogHeader>

        <div className="space-y-4 py-4">
          {/* Category Name */}
          <div className="space-y-2">
            <Label htmlFor="category-name">Category Name</Label>
            <Input
              id="category-name"
              placeholder="e.g., High Priority"
              value={name}
              onChange={(e) => setName(e.target.value)}
              className="bg-secondary/50"
              autoFocus
            />
          </div>

          {/* Icon Picker */}
          <div className="space-y-2">
            <Label>Icon</Label>
            <div className="flex flex-wrap gap-1.5">
              {CATEGORY_ICONS.map(({ name: iconName, icon: Icon }) => (
                <button
                  key={iconName}
                  type="button"
                  onClick={() => setIcon(iconName)}
                  className={cn(
                    'flex h-9 w-9 items-center justify-center rounded-lg border transition-all duration-150',
                    'hover:scale-105 active:scale-95',
                    icon === iconName
                      ? 'border-violet-500 bg-violet-500/20 text-violet-400 shadow-[0_0_12px_rgba(139,92,246,0.3)]'
                      : 'border-border/50 bg-secondary/30 text-muted-foreground hover:border-border hover:text-foreground hover:bg-secondary/50'
                  )}
                >
                  <Icon className="h-4 w-4" />
                </button>
              ))}
            </div>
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
