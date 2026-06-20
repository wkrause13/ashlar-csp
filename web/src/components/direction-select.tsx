import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import type { SyncDirection } from '@/api/types'

interface DirectionSelectProps {
  value: SyncDirection
  onValueChange: (value: SyncDirection) => void
  disabled?: boolean
  className?: string
}

const directions: { value: SyncDirection; label: string }[] = [
  { value: 'receive', label: 'SF → Local (Receive)' },
  { value: 'send', label: 'Local → SF (Send)' },
  { value: 'bidirectional', label: 'Both Directions' },
  { value: 'none', label: 'Not Syncing' },
]

export function DirectionSelect({ value, onValueChange, disabled, className }: DirectionSelectProps) {
  return (
    <Select value={value} onValueChange={onValueChange} disabled={disabled}>
      <SelectTrigger className={className || "w-[180px]"}>
        <SelectValue placeholder="Select direction" />
      </SelectTrigger>
      <SelectContent>
        {directions.map((dir) => (
          <SelectItem key={dir.value} value={dir.value}>
            {dir.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}
