import { useState, useCallback } from 'react'
import { Input } from '@/components/ui/input'
import { Badge } from '@/components/ui/badge'
import {
  Popover,
  PopoverContent,
  PopoverTrigger,
} from '@/components/ui/popover'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from '@/components/ui/select'
import {
  Search,
  X,
  SlidersHorizontal,
  ChevronDown,
  DollarSign,
  Calendar,
  Clock,
  Heart,
  TrendingDown,
  TrendingUp,
  Briefcase,
  User,
  FileText,
} from 'lucide-react'
import { cn } from '@/lib/utils'
import type { ColumnFilters } from '@/pages/renewals.data'

interface FilterChipProps {
  label: string
  active: boolean
  icon: React.ReactNode
  children: React.ReactNode
  onClear: () => void
}

function FilterChip({ label, active, icon, children, onClear }: FilterChipProps) {
  const [open, setOpen] = useState(false)

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger asChild>
        <button
          className={cn(
            'group relative flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-all duration-200',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-1 focus-visible:ring-offset-background',
            active
              ? 'border-primary/40 bg-primary/10 text-primary shadow-[0_0_12px_hsla(263,70%,50%,0.12)] hover:bg-primary/15 hover:border-primary/50'
              : 'border-border/60 bg-card/60 text-muted-foreground hover:bg-accent/60 hover:text-foreground hover:border-border'
          )}
        >
          <span className={cn(
            'transition-colors',
            active ? 'text-primary' : 'text-muted-foreground group-hover:text-foreground'
          )}>
            {icon}
          </span>
          <span>{label}</span>
          {active && (
            <span className="ml-0.5 h-1.5 w-1.5 rounded-full bg-primary animate-pulse-once" />
          )}
          <ChevronDown className={cn(
            'h-3 w-3 transition-transform duration-200',
            open && 'rotate-180'
          )} />
          {active && (
            <span
              role="button"
              onClick={(e) => {
                e.stopPropagation()
                onClear()
              }}
              className="ml-0.5 rounded-full p-0.5 hover:bg-primary/20 transition-colors"
            >
              <X className="h-3 w-3" />
            </span>
          )}
        </button>
      </PopoverTrigger>
      <PopoverContent
        align="start"
        className="w-auto min-w-[200px] p-3"
        sideOffset={8}
      >
        <div className="space-y-3">
          <p className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
            {label}
          </p>
          {children}
        </div>
      </PopoverContent>
    </Popover>
  )
}

interface RangeFilterProps {
  minValue: string
  maxValue: string
  onMinChange: (v: string) => void
  onMaxChange: (v: string) => void
  minPlaceholder?: string
  maxPlaceholder?: string
  type?: 'number' | 'date'
  prefix?: string
}

function RangeFilter({
  minValue,
  maxValue,
  onMinChange,
  onMaxChange,
  minPlaceholder = 'Min',
  maxPlaceholder = 'Max',
  type = 'number',
  prefix,
}: RangeFilterProps) {
  return (
    <div className="flex items-center gap-2">
      <div className="relative flex-1">
        {prefix && (
          <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">
            {prefix}
          </span>
        )}
        <Input
          type={type}
          placeholder={minPlaceholder}
          value={minValue}
          onChange={(e) => onMinChange(e.target.value)}
          className={cn('h-8 text-xs', prefix && 'pl-6')}
        />
      </div>
      <span className="text-xs text-muted-foreground shrink-0">to</span>
      <div className="relative flex-1">
        {prefix && (
          <span className="absolute left-2.5 top-1/2 -translate-y-1/2 text-xs text-muted-foreground">
            {prefix}
          </span>
        )}
        <Input
          type={type}
          placeholder={maxPlaceholder}
          value={maxValue}
          onChange={(e) => onMaxChange(e.target.value)}
          className={cn('h-8 text-xs', prefix && 'pl-6')}
        />
      </div>
    </div>
  )
}

interface SelectFilterProps {
  value: string
  onValueChange: (v: string) => void
  options: { value: string; label: string }[]
  placeholder?: string
}

function SelectFilter({ value, onValueChange, options, placeholder = 'All' }: SelectFilterProps) {
  return (
    <Select value={value} onValueChange={onValueChange}>
      <SelectTrigger className="h-8 text-xs">
        <SelectValue placeholder={placeholder} />
      </SelectTrigger>
      <SelectContent>
        {options.map((opt) => (
          <SelectItem key={opt.value} value={opt.value} className="text-xs">
            {opt.label}
          </SelectItem>
        ))}
      </SelectContent>
    </Select>
  )
}

export interface RenewalsFilterBarProps {
  // Search (server-side)
  searchInput: string
  onSearchInputChange: (v: string) => void
  onSearchSubmit: (e: React.FormEvent) => void
  onSearchClear: () => void

  // Server-side filters
  csmOwner: string
  onCsmOwnerChange: (v: string) => void
  healthScoreRange: string
  onHealthScoreRangeChange: (v: string) => void
  dateFrom: string
  dateTo: string
  onDateFromChange: (v: string) => void
  onDateToChange: (v: string) => void

  // Column filters
  columnFilters: ColumnFilters
  onColumnFilterChange: <K extends keyof ColumnFilters>(key: K, value: ColumnFilters[K]) => void

  // Filter options from API
  csmOwners: string[]

  // State
  hasActiveFilters: boolean
  hasColumnFilters: boolean
  totalCount: number
  filteredCount: number
  onClearAll: () => void
  onClearColumnFilters: () => void
}

export function RenewalsFilterBar({
  searchInput,
  onSearchInputChange,
  onSearchSubmit,
  onSearchClear,
  csmOwner,
  onCsmOwnerChange,
  healthScoreRange,
  onHealthScoreRangeChange,
  dateFrom,
  dateTo,
  onDateFromChange,
  onDateToChange,
  columnFilters,
  onColumnFilterChange,
  csmOwners,
  hasActiveFilters,
  hasColumnFilters,
  totalCount,
  filteredCount,
  onClearAll,
  onClearColumnFilters,
}: RenewalsFilterBarProps) {
  const [expanded, setExpanded] = useState(false)

  const activeFilterCount = [
    csmOwner,
    healthScoreRange !== 'all' && healthScoreRange,
    dateFrom,
    dateTo,
    columnFilters.account,
    columnFilters.arrMin,
    columnFilters.arrMax,
    columnFilters.renewalDateFrom,
    columnFilters.renewalDateTo,
    columnFilters.daysMin,
    columnFilters.daysMax,
    columnFilters.health !== 'all' && columnFilters.health,
    columnFilters.churn !== 'all' && columnFilters.churn,
    columnFilters.expansion !== 'all' && columnFilters.expansion,
    columnFilters.commercial !== 'all' && columnFilters.commercial,
    columnFilters.owner !== 'all' && columnFilters.owner,
    columnFilters.notes !== 'all' && columnFilters.notes,
  ].filter(Boolean).length

  const setFilter = useCallback(
    <K extends keyof ColumnFilters>(key: K) =>
      (value: ColumnFilters[K]) =>
        onColumnFilterChange(key, value),
    [onColumnFilterChange]
  )

  return (
    <div className="space-y-0">
      {/* Primary filter row */}
      <div className="flex items-center gap-2 flex-wrap">
        {/* Search */}
        <form onSubmit={onSearchSubmit} className="relative flex-1 min-w-[220px] max-w-xs">
          <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
          <Input
            type="text"
            placeholder="Search accounts..."
            value={searchInput}
            onChange={(e) => onSearchInputChange(e.target.value)}
            className="h-9 pl-8 pr-8 text-sm bg-card/60 border-border/60"
          />
          {searchInput && (
            <button
              type="button"
              onClick={onSearchClear}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 text-muted-foreground hover:text-foreground transition-colors"
            >
              <X className="h-3.5 w-3.5" />
            </button>
          )}
        </form>

        {/* Divider */}
        <div className="h-5 w-px bg-border/50 hidden sm:block" />

        {/* CSM Owner */}
        <FilterChip
          label="Owner"
          icon={<User className="h-3.5 w-3.5" />}
          active={!!csmOwner}
          onClear={() => onCsmOwnerChange('all')}
        >
          <SelectFilter
            value={csmOwner || 'all'}
            onValueChange={(v) => onCsmOwnerChange(v)}
            options={[
              { value: 'all', label: 'All CSM Owners' },
              ...csmOwners.map((o) => ({ value: o, label: o })),
            ]}
          />
        </FilterChip>

        {/* Health Score */}
        <FilterChip
          label="Health"
          icon={<Heart className="h-3.5 w-3.5" />}
          active={healthScoreRange !== 'all'}
          onClear={() => onHealthScoreRangeChange('all')}
        >
          <SelectFilter
            value={healthScoreRange}
            onValueChange={onHealthScoreRangeChange}
            options={[
              { value: 'all', label: 'All Scores' },
              { value: 'at-risk', label: 'At Risk (1-2)' },
              { value: 'needs-attention', label: 'Needs Attention (3)' },
              { value: 'healthy', label: 'Healthy (4-5)' },
            ]}
          />
        </FilterChip>

        {/* Date Range */}
        <FilterChip
          label="Renewal Date"
          icon={<Calendar className="h-3.5 w-3.5" />}
          active={!!dateFrom || !!dateTo}
          onClear={() => {
            onDateFromChange('')
            onDateToChange('')
          }}
        >
          <RangeFilter
            type="date"
            minValue={dateFrom}
            maxValue={dateTo}
            onMinChange={onDateFromChange}
            onMaxChange={onDateToChange}
            minPlaceholder="Start"
            maxPlaceholder="End"
          />
        </FilterChip>

        {/* Expand/Collapse for column-level filters */}
        <div className="h-5 w-px bg-border/50 hidden sm:block" />

        <button
          onClick={() => setExpanded(!expanded)}
          className={cn(
            'flex items-center gap-1.5 rounded-lg border px-3 py-1.5 text-xs font-medium transition-all duration-200',
            'focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring',
            expanded || hasColumnFilters
              ? 'border-primary/30 bg-primary/8 text-primary hover:bg-primary/12'
              : 'border-border/60 bg-card/60 text-muted-foreground hover:bg-accent/60 hover:text-foreground'
          )}
        >
          <SlidersHorizontal className="h-3.5 w-3.5" />
          <span>More Filters</span>
          {hasColumnFilters && (
            <Badge
              variant="secondary"
              className="h-4 min-w-[16px] rounded-full px-1 py-0 text-[10px] font-bold bg-primary text-primary-foreground"
            >
              {[
                columnFilters.account,
                columnFilters.arrMin,
                columnFilters.arrMax,
                columnFilters.renewalDateFrom,
                columnFilters.renewalDateTo,
                columnFilters.daysMin,
                columnFilters.daysMax,
                columnFilters.health !== 'all' && columnFilters.health,
                columnFilters.churn !== 'all' && columnFilters.churn,
                columnFilters.expansion !== 'all' && columnFilters.expansion,
                columnFilters.commercial !== 'all' && columnFilters.commercial,
                columnFilters.owner !== 'all' && columnFilters.owner,
                columnFilters.notes !== 'all' && columnFilters.notes,
              ].filter(Boolean).length}
            </Badge>
          )}
          <ChevronDown className={cn(
            'h-3 w-3 transition-transform duration-200',
            expanded && 'rotate-180'
          )} />
        </button>

        {/* Clear all */}
        {(hasActiveFilters || hasColumnFilters) && (
          <>
            <div className="h-5 w-px bg-border/50 hidden sm:block" />
            <button
              onClick={onClearAll}
              className="flex items-center gap-1 rounded-lg px-2.5 py-1.5 text-xs text-muted-foreground hover:text-foreground hover:bg-accent/60 transition-colors"
            >
              <X className="h-3 w-3" />
              Clear all
              {activeFilterCount > 0 && (
                <span className="text-[10px] text-muted-foreground">({activeFilterCount})</span>
              )}
            </button>
          </>
        )}

        {/* Results count - pushed to the right */}
        <div className="ml-auto text-xs text-muted-foreground tabular-nums">
          {filteredCount !== totalCount ? (
            <span>
              <span className="font-medium text-foreground">{filteredCount}</span>
              <span> of {totalCount}</span>
            </span>
          ) : (
            <span>{totalCount} {totalCount === 1 ? 'renewal' : 'renewals'}</span>
          )}
        </div>
      </div>

      {/* Expanded column filters panel */}
      <div
        className={cn(
          'grid transition-all duration-300 ease-out',
          expanded
            ? 'grid-rows-[1fr] opacity-100 mt-3'
            : 'grid-rows-[0fr] opacity-0 mt-0'
        )}
      >
        <div className="overflow-hidden">
          <div className="rounded-xl border border-border/50 bg-card/40 backdrop-blur-sm p-4">
            <div className="flex items-center justify-between mb-3">
              <p className="text-xs font-semibold text-muted-foreground uppercase tracking-wider">
                Column Filters
              </p>
              {hasColumnFilters && (
                <button
                  onClick={onClearColumnFilters}
                  className="text-[11px] text-muted-foreground hover:text-foreground transition-colors"
                >
                  Reset column filters
                </button>
              )}
            </div>
            <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-4 xl:grid-cols-7 gap-3">
              {/* Account */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <Search className="h-3 w-3" />
                  Account
                </label>
                <Input
                  placeholder="Filter by name..."
                  value={columnFilters.account}
                  onChange={(e) => onColumnFilterChange('account', e.target.value)}
                  className="h-8 text-xs"
                />
              </div>

              {/* ARR Range */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <DollarSign className="h-3 w-3" />
                  ARR Range
                </label>
                <RangeFilter
                  minValue={columnFilters.arrMin}
                  maxValue={columnFilters.arrMax}
                  onMinChange={setFilter('arrMin')}
                  onMaxChange={setFilter('arrMax')}
                  prefix="$"
                />
              </div>

              {/* Days Until Renewal */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <Clock className="h-3 w-3" />
                  Days Range
                </label>
                <RangeFilter
                  minValue={columnFilters.daysMin}
                  maxValue={columnFilters.daysMax}
                  onMinChange={setFilter('daysMin')}
                  onMaxChange={setFilter('daysMax')}
                />
              </div>

              {/* Health */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <Heart className="h-3 w-3" />
                  Health Score
                </label>
                <SelectFilter
                  value={columnFilters.health}
                  onValueChange={setFilter('health')}
                  options={[
                    { value: 'all', label: 'All' },
                    { value: 'none', label: 'None' },
                    { value: '1', label: '1 - Very Bad' },
                    { value: '2', label: '2 - Bad' },
                    { value: '3', label: '3 - Neutral' },
                    { value: '4', label: '4 - Good' },
                    { value: '5', label: '5 - Very Good' },
                  ]}
                />
              </div>

              {/* Churn */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <TrendingDown className="h-3 w-3" />
                  Churn Expected
                </label>
                <SelectFilter
                  value={columnFilters.churn}
                  onValueChange={setFilter('churn')}
                  options={[
                    { value: 'all', label: 'All' },
                    { value: 'none', label: 'None set' },
                    { value: 'full', label: 'Full' },
                    { value: 'partial', label: 'Partial' },
                  ]}
                />
              </div>

              {/* Expansion */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <TrendingUp className="h-3 w-3" />
                  Expansion
                </label>
                <SelectFilter
                  value={columnFilters.expansion}
                  onValueChange={setFilter('expansion')}
                  options={[
                    { value: 'all', label: 'All' },
                    { value: 'null', label: 'None set' },
                    { value: 'true', label: 'Yes' },
                    { value: 'false', label: 'No' },
                  ]}
                />
              </div>

              {/* Commercial */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <Briefcase className="h-3 w-3" />
                  Commercial
                </label>
                <SelectFilter
                  value={columnFilters.commercial}
                  onValueChange={setFilter('commercial')}
                  options={[
                    { value: 'all', label: 'All' },
                    { value: 'none', label: 'None set' },
                    { value: 'cs', label: 'CS' },
                    { value: 'sales', label: 'Sales' },
                  ]}
                />
              </div>

              {/* Owner (column-level) */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <User className="h-3 w-3" />
                  Column Owner
                </label>
                <SelectFilter
                  value={columnFilters.owner}
                  onValueChange={setFilter('owner')}
                  options={[
                    { value: 'all', label: 'All owners' },
                    { value: 'unassigned', label: 'Unassigned' },
                    ...csmOwners.map((o) => ({ value: o, label: o })),
                  ]}
                />
              </div>

              {/* Notes */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <FileText className="h-3 w-3" />
                  Notes
                </label>
                <SelectFilter
                  value={columnFilters.notes}
                  onValueChange={setFilter('notes')}
                  options={[
                    { value: 'all', label: 'All' },
                    { value: 'has-notes', label: 'Has notes' },
                    { value: 'no-notes', label: 'No notes' },
                  ]}
                />
              </div>

              {/* Renewal Date (column-level) */}
              <div className="space-y-1.5">
                <label className="flex items-center gap-1 text-[11px] font-medium text-muted-foreground">
                  <Calendar className="h-3 w-3" />
                  Date Range (column)
                </label>
                <RangeFilter
                  type="date"
                  minValue={columnFilters.renewalDateFrom}
                  maxValue={columnFilters.renewalDateTo}
                  onMinChange={setFilter('renewalDateFrom')}
                  onMaxChange={setFilter('renewalDateTo')}
                  minPlaceholder="From"
                  maxPlaceholder="To"
                />
              </div>
            </div>
          </div>
        </div>
      </div>
    </div>
  )
}
