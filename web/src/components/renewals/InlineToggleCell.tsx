import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Loader2 } from 'lucide-react'
import { cn } from '@/lib/utils'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
} from '@/components/ui/select'
import { Badge } from '@/components/ui/badge'

interface InlineToggleCellProps {
  companyId: string
  value: boolean | null
  emptyLabel?: string
}

export function InlineToggleCell({
  companyId,
  value,
  emptyLabel = '-',
}: InlineToggleCellProps) {
  const [isOpen, setIsOpen] = useState(false)
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: (newValue: boolean | null) =>
      api.updateCompany(companyId, { csmExpansionExpected: newValue }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['renewals'] })
    },
  })

  const handleValueChange = (newValue: string) => {
    let actualValue: boolean | null = null
    if (newValue === 'yes') actualValue = true
    else if (newValue === 'no') actualValue = false
    // 'clear' keeps it as null
    mutation.mutate(actualValue)
    setIsOpen(false)
  }

  const selectValue = value === true ? 'yes' : value === false ? 'no' : ''

  return (
    <div className="min-w-[80px]" onClick={(e) => e.stopPropagation()}>
      <Select
        value={selectValue}
        onValueChange={handleValueChange}
        open={isOpen}
        onOpenChange={setIsOpen}
      >
        <SelectTrigger
          className={cn(
            'h-8 border-0 bg-transparent hover:bg-muted/50 focus:ring-0',
            mutation.isPending && 'opacity-50'
          )}
        >
          {mutation.isPending ? (
            <Loader2 className="h-3 w-3 animate-spin" />
          ) : value === true ? (
            <Badge
              variant="secondary"
              className="font-normal bg-green-100 text-green-800 dark:bg-green-900/30 dark:text-green-400"
            >
              Yes
            </Badge>
          ) : value === false ? (
            <Badge variant="secondary" className="font-normal bg-muted text-muted-foreground">
              No
            </Badge>
          ) : (
            <span className="text-muted-foreground">{emptyLabel}</span>
          )}
        </SelectTrigger>
        <SelectContent>
          <SelectItem value="yes">Yes</SelectItem>
          <SelectItem value="no">No</SelectItem>
          {value !== null && (
            <SelectItem value="clear" className="text-muted-foreground">
              Clear
            </SelectItem>
          )}
        </SelectContent>
      </Select>
    </div>
  )
}
