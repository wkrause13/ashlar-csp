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

interface SelectOption {
  value: string
  label: string
  className?: string
}

interface InlineSelectCellProps {
  companyId: string
  field: 'csmChurnExpected' | 'csmCommercialResponsibility'
  value: string | null
  options: SelectOption[]
  emptyLabel?: string
}

const fieldStyles: Record<string, Record<string, string>> = {
  csmChurnExpected: {
    full: 'bg-red-100 text-red-800 dark:bg-red-900/30 dark:text-red-400',
    partial: 'bg-yellow-100 text-yellow-800 dark:bg-yellow-900/30 dark:text-yellow-400',
  },
  csmCommercialResponsibility: {
    cs: 'bg-blue-100 text-blue-800 dark:bg-blue-900/30 dark:text-blue-400',
    sales: 'bg-purple-100 text-purple-800 dark:bg-purple-900/30 dark:text-purple-400',
  },
}

export function InlineSelectCell({
  companyId,
  field,
  value,
  options,
  emptyLabel = '-',
}: InlineSelectCellProps) {
  const [isOpen, setIsOpen] = useState(false)
  const queryClient = useQueryClient()

  const mutation = useMutation({
    mutationFn: (newValue: string | null) =>
      api.updateCompany(companyId, { [field]: newValue }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['renewals'] })
    },
  })

  const handleValueChange = (newValue: string) => {
    const actualValue = newValue === '__clear__' ? null : newValue
    mutation.mutate(actualValue)
    setIsOpen(false)
  }

  const currentOption = options.find((opt) => opt.value === value)
  const displayStyle = value ? fieldStyles[field]?.[value] : undefined

  return (
    <div className="min-w-[100px]" onClick={(e) => e.stopPropagation()}>
      <Select
        value={value || ''}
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
          ) : value && currentOption ? (
            <Badge variant="secondary" className={cn('font-normal', displayStyle)}>
              {currentOption.label}
            </Badge>
          ) : (
            <span className="text-muted-foreground">{emptyLabel}</span>
          )}
        </SelectTrigger>
        <SelectContent>
          {options.map((option) => (
            <SelectItem key={option.value} value={option.value}>
              {option.label}
            </SelectItem>
          ))}
          {value && (
            <SelectItem value="__clear__" className="text-muted-foreground">
              Clear
            </SelectItem>
          )}
        </SelectContent>
      </Select>
    </div>
  )
}
