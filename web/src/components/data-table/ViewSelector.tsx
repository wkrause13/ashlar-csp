import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { Badge } from '@/components/ui/badge'
import { Save, MoreHorizontal, Copy, Trash, Star } from 'lucide-react'
import type { View, ViewConfig } from './types'

interface ViewSelectorProps {
  views: View[]
  currentViewId: string | null
  currentConfig: ViewConfig
  hasUnsavedChanges: boolean
  onSelectView: (viewId: string) => void
  onSaveView: (viewId: string, config: ViewConfig) => void
  onCreateView: (name: string, config: ViewConfig) => void
  onDeleteView: (viewId: string) => void
  onDuplicateView: (viewId: string, name: string) => void
  onSetDefault: (viewId: string) => void
}

export function ViewSelector({
  views,
  currentViewId,
  currentConfig,
  hasUnsavedChanges,
  onSelectView,
  onSaveView,
  onCreateView,
  onDeleteView,
  onDuplicateView,
  onSetDefault,
}: ViewSelectorProps) {
  const [showSaveDialog, setShowSaveDialog] = useState(false)
  const [showDuplicateDialog, setShowDuplicateDialog] = useState(false)
  const [showDeleteDialog, setShowDeleteDialog] = useState(false)
  const [newViewName, setNewViewName] = useState('')

  const currentView = views.find((v) => v.id === currentViewId)

  const handleSaveAs = () => {
    if (newViewName.trim()) {
      onCreateView(newViewName.trim(), currentConfig)
      setNewViewName('')
      setShowSaveDialog(false)
    }
  }

  const handleDuplicate = () => {
    if (newViewName.trim() && currentViewId) {
      onDuplicateView(currentViewId, newViewName.trim())
      setNewViewName('')
      setShowDuplicateDialog(false)
    }
  }

  const handleDelete = () => {
    if (currentViewId) {
      onDeleteView(currentViewId)
      setShowDeleteDialog(false)
    }
  }

  return (
    <div className="flex items-center gap-2">
      {/* View selector dropdown */}
      <Select value={currentViewId ?? undefined} onValueChange={onSelectView}>
        <SelectTrigger className="w-[200px]">
          <SelectValue placeholder="Select a view" />
        </SelectTrigger>
        <SelectContent>
          {views.map((view) => (
            <SelectItem key={view.id} value={view.id}>
              <div className="flex items-center gap-2">
                {view.isDefault && <Star className="h-3 w-3 text-yellow-500" />}
                {view.name}
              </div>
            </SelectItem>
          ))}
        </SelectContent>
      </Select>

      {/* Unsaved changes indicator */}
      {hasUnsavedChanges && (
        <Badge variant="outline" className="text-orange-600 border-orange-600">
          Unsaved
        </Badge>
      )}

      {/* Save button */}
      {hasUnsavedChanges && currentViewId && (
        <Button
          variant="outline"
          size="sm"
          onClick={() => onSaveView(currentViewId, currentConfig)}
        >
          <Save className="h-4 w-4 mr-1" />
          Save
        </Button>
      )}

      {/* Save As button */}
      <Button variant="outline" size="sm" onClick={() => setShowSaveDialog(true)}>
        Save As
      </Button>

      {/* More actions dropdown */}
      {currentViewId && (
        <DropdownMenu>
          <DropdownMenuTrigger asChild>
            <Button variant="ghost" size="icon">
              <MoreHorizontal className="h-4 w-4" />
            </Button>
          </DropdownMenuTrigger>
          <DropdownMenuContent align="end">
            <DropdownMenuItem onClick={() => setShowDuplicateDialog(true)}>
              <Copy className="h-4 w-4 mr-2" />
              Duplicate
            </DropdownMenuItem>
            {!currentView?.isDefault && (
              <DropdownMenuItem onClick={() => onSetDefault(currentViewId)}>
                <Star className="h-4 w-4 mr-2" />
                Set as Default
              </DropdownMenuItem>
            )}
            <DropdownMenuSeparator />
            <DropdownMenuItem
              className="text-destructive"
              onClick={() => setShowDeleteDialog(true)}
              disabled={currentView?.isDefault}
            >
              <Trash className="h-4 w-4 mr-2" />
              Delete
            </DropdownMenuItem>
          </DropdownMenuContent>
        </DropdownMenu>
      )}

      {/* Save As Dialog */}
      <Dialog open={showSaveDialog} onOpenChange={setShowSaveDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Save View As</DialogTitle>
            <DialogDescription>
              Enter a name for the new view.
            </DialogDescription>
          </DialogHeader>
          <Input
            value={newViewName}
            onChange={(e) => setNewViewName(e.target.value)}
            placeholder="View name"
            onKeyDown={(e) => e.key === 'Enter' && handleSaveAs()}
          />
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowSaveDialog(false)}>
              Cancel
            </Button>
            <Button onClick={handleSaveAs} disabled={!newViewName.trim()}>
              Save
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Duplicate Dialog */}
      <Dialog open={showDuplicateDialog} onOpenChange={setShowDuplicateDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Duplicate View</DialogTitle>
            <DialogDescription>
              Enter a name for the duplicated view.
            </DialogDescription>
          </DialogHeader>
          <Input
            value={newViewName}
            onChange={(e) => setNewViewName(e.target.value)}
            placeholder="New view name"
            onKeyDown={(e) => e.key === 'Enter' && handleDuplicate()}
          />
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowDuplicateDialog(false)}>
              Cancel
            </Button>
            <Button onClick={handleDuplicate} disabled={!newViewName.trim()}>
              Duplicate
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>

      {/* Delete Confirmation Dialog */}
      <Dialog open={showDeleteDialog} onOpenChange={setShowDeleteDialog}>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Delete View</DialogTitle>
            <DialogDescription>
              Are you sure you want to delete "{currentView?.name}"? This action cannot be undone.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <Button variant="outline" onClick={() => setShowDeleteDialog(false)}>
              Cancel
            </Button>
            <Button variant="destructive" onClick={handleDelete}>
              Delete
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </div>
  )
}
