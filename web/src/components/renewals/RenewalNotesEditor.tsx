// web/src/components/renewals/RenewalNotesEditor.tsx
import { useState, useEffect } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Loader2 } from 'lucide-react'
import { cn } from '@/lib/utils'
import { MarkdownRenderer } from '@/components/ui/markdown-renderer'
import { MarkdownTextarea } from '@/components/ui/markdown-textarea'
import {
  HoverCard,
  HoverCardContent,
  HoverCardTrigger,
} from '@/components/ui/hover-card'

interface RenewalNotesEditorProps {
  companyId: string
  initialNotes: string | null
}

export function RenewalNotesEditor({
  companyId,
  initialNotes,
}: RenewalNotesEditorProps) {
  const [isEditing, setIsEditing] = useState(false)
  const [editValue, setEditValue] = useState(initialNotes || '')
  const queryClient = useQueryClient()

  // Update local state when initialNotes changes
  useEffect(() => {
    if (!isEditing) {
      setEditValue(initialNotes || '')
    }
  }, [initialNotes, isEditing])

  // Update mutation
  const updateMutation = useMutation({
    mutationFn: (newValue: string) =>
      api.updateCompany(companyId, { csmRenewalNotes: newValue || null } as any),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['renewals'] })
      setIsEditing(false)
    },
    onError: (error) => {
      console.error('Failed to update renewal notes:', error)
      setEditValue(initialNotes || '')
      setIsEditing(false)
    },
  })

  const handleStartEdit = () => {
    setEditValue(initialNotes || '')
    setIsEditing(true)
  }

  const handleSave = () => {
    // Normalize both values: treat empty string and null as equivalent
    const normalizedEdit = editValue || null
    const normalizedInitial = initialNotes || null
    if (normalizedEdit === normalizedInitial) {
      setIsEditing(false)
      return
    }
    updateMutation.mutate(editValue)
  }

  const handleCancel = () => {
    setEditValue(initialNotes || '')
    setIsEditing(false)
  }

  const handleKeyDown = (e: React.KeyboardEvent) => {
    if (e.key === 'Escape') {
      e.preventDefault()
      handleCancel()
    } else if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) {
      e.preventDefault()
      handleSave()
    }
  }

  if (isEditing) {
    return (
      <div className="min-w-[250px]">
        <MarkdownTextarea
          value={editValue}
          onChange={setEditValue}
          onBlur={handleSave}
          onKeyDown={handleKeyDown}
          autoFocus
          className={cn('min-h-[80px] max-h-[220px]', 'bg-background')}
          placeholder="Add renewal notes..."
          editorLabel="Renewal notes markdown editor"
          previewClassName="max-h-[220px] overflow-y-auto"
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
    )
  }

  // Display mode with hover preview
  const hasContent = initialNotes && initialNotes.trim().length > 0

  const displayContent = (
    <div
      className={cn(
        'cursor-pointer hover:bg-muted/50 rounded px-2 py-1 -mx-2 -my-1',
        'min-h-[32px] flex items-center'
      )}
      onClick={handleStartEdit}
    >
      {hasContent ? (
        <span className="text-sm line-clamp-2">{initialNotes}</span>
      ) : (
        <span className="text-sm text-muted-foreground italic">Click to add notes...</span>
      )}
    </div>
  )

  // No content - just return display without HoverCard
  if (!hasContent) {
    return displayContent
  }

  // Always show HoverCard for any content
  return (
    <HoverCard openDelay={200} closeDelay={100}>
      <HoverCardTrigger asChild>{displayContent}</HoverCardTrigger>
      <HoverCardContent
        className="w-[400px] p-0"
        side="top"
        align="start"
        sideOffset={8}
      >
        <div className="relative max-h-[300px] overflow-y-auto p-4">
          <MarkdownRenderer variant="compact">{initialNotes}</MarkdownRenderer>
          {/* Fade gradient for overflow indication */}
          <div className="sticky bottom-0 h-6 bg-gradient-to-t from-popover to-transparent pointer-events-none -mb-4" />
        </div>
        <div className="px-4 py-2 border-t border-border/50 text-xs text-muted-foreground">
          Click to edit
        </div>
      </HoverCardContent>
    </HoverCard>
  )
}
