import { useState, useMemo } from 'react'
import {
  DndContext,
  DragOverlay,
  closestCenter,
  KeyboardSensor,
  PointerSensor,
  useSensor,
  useSensors,
  type DragStartEvent,
  type DragEndEvent,
  type DragOverEvent,
} from '@dnd-kit/core'
import {
  SortableContext,
  sortableKeyboardCoordinates,
  verticalListSortingStrategy,
  useSortable,
} from '@dnd-kit/sortable'
import { CSS } from '@dnd-kit/utilities'
import { cn } from '@/lib/utils'
import { Button } from '@/components/ui/button'
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import {
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Pin,
  Bookmark,
  Search,
  MoreHorizontal,
  Pencil,
  Trash2,
  GripVertical,
  Lock,
} from 'lucide-react'
import type { SavedFilter, FilterCategory } from '@/api/types'
import { getCategoryIcon } from './SaveFilterDialog'

interface SavedFiltersSidebarProps {
  categories: FilterCategory[]
  savedFilters: SavedFilter[]
  activeFilterId?: string | null
  onSelectFilter: (filter: SavedFilter) => void
  onEditCategory?: (category: FilterCategory) => void
  onDeleteCategory?: (category: FilterCategory) => void
  onReorderFilters?: (filters: SavedFilter[]) => void
  onReorderCategories?: (categories: FilterCategory[]) => void
  isCollapsed?: boolean
  onToggleCollapse?: () => void
}

// Sortable filter item component
function SortableFilterItem({
  filter,
  isActive,
  showPinIcon,
  onSelect,
}: {
  filter: SavedFilter
  isActive: boolean
  showPinIcon: boolean
  onSelect: () => void
}) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: filter.id })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  }

  return (
    <div
      ref={setNodeRef}
      style={style}
      className={cn(
        'group flex items-center transition-all duration-150',
        isDragging && 'opacity-50 z-50'
      )}
    >
      {/* Drag handle */}
      <button
        {...attributes}
        {...listeners}
        className={cn(
          'flex items-center justify-center w-6 h-8 ml-1 cursor-grab active:cursor-grabbing',
          'text-muted-foreground/40 hover:text-muted-foreground',
          'opacity-0 group-hover:opacity-100 transition-opacity'
        )}
      >
        <GripVertical className="h-3.5 w-3.5" />
      </button>

      <button
        onClick={onSelect}
        className={cn(
          'flex-1 flex items-center gap-2 pl-10 pr-3 py-2 text-sm transition-all duration-150',
          isActive
            ? 'bg-violet-500/15 text-violet-400 border-r-2 border-violet-500'
            : filter.isPrivate
              ? 'text-muted-foreground/80 hover:text-foreground hover:bg-secondary/50'
              : 'text-muted-foreground hover:text-foreground hover:bg-secondary/50'
        )}
      >
        {filter.isPrivate && (
          <Lock className="h-3 w-3 shrink-0 text-muted-foreground/60" />
        )}
        <span className="flex-1 text-left truncate">{filter.name}</span>
        {showPinIcon && (
          <Pin className="h-3 w-3 text-violet-400/70 rotate-45" />
        )}
      </button>
    </div>
  )
}

// Drag overlay item (shown while dragging)
function DragOverlayItem({ filter }: { filter: SavedFilter }) {
  return (
    <div className="flex items-center gap-2 px-4 py-2 text-sm bg-card border border-violet-500/50 rounded-lg shadow-lg shadow-violet-500/20">
      <GripVertical className="h-3.5 w-3.5 text-muted-foreground" />
      {filter.isPrivate && (
        <Lock className="h-3 w-3 shrink-0 text-muted-foreground/60" />
      )}
      <span className="text-foreground">{filter.name}</span>
    </div>
  )
}

// Drag overlay for category (shown while dragging)
function CategoryDragOverlayItem({ category, icon }: { category: FilterCategory; icon: string | undefined }) {
   
  const CategoryIcon = getCategoryIcon(icon)
  return (
    <div className="flex items-center gap-2 px-4 py-2 text-sm bg-card border border-violet-500/50 rounded-lg shadow-lg shadow-violet-500/20">
      <GripVertical className="h-3.5 w-3.5 text-muted-foreground" />
      <div className="flex h-6 w-6 items-center justify-center rounded-md text-muted-foreground bg-secondary/50">
        <CategoryIcon className="h-3.5 w-3.5" />
      </div>
      <span className="text-foreground font-medium">{category.name}</span>
    </div>
  )
}

// Type to distinguish between filter and category drag items
type DragItemType = 'filter' | 'category'

function getDragItemType(id: string, savedFilters: SavedFilter[], categories: FilterCategory[]): DragItemType {
  if (savedFilters.some(f => f.id === id)) return 'filter'
  if (categories.some(c => c.id === id)) return 'category'
  return 'filter' // default
}

// Sortable category item component
interface SortableCategoryItemProps {
  category: FilterCategory
  isExpanded: boolean
  filters: SavedFilter[]
  activeFilterId?: string | null
  onToggle: () => void
  onSelectFilter: (filter: SavedFilter) => void
  onEditCategory?: (category: FilterCategory) => void
  onDeleteCategory?: (category: FilterCategory) => void
  isDropTarget: boolean
}

function SortableCategoryItem({
  category,
  isExpanded,
  filters,
  activeFilterId,
  onToggle,
  onSelectFilter,
  onEditCategory,
  onDeleteCategory,
  isDropTarget,
}: SortableCategoryItemProps) {
  const {
    attributes,
    listeners,
    setNodeRef,
    transform,
    transition,
    isDragging,
  } = useSortable({ id: category.id })

  const style = {
    transform: CSS.Transform.toString(transform),
    transition,
  }

   
  const CategoryIcon = getCategoryIcon(category.icon)

  return (
    <div
      ref={setNodeRef}
      style={style}
      className={cn(
        'mb-1 group/category transition-all duration-200',
        isDropTarget && 'bg-violet-500/10 rounded-lg',
        isDragging && 'opacity-50 z-50'
      )}
    >
      {/* Category Header */}
      <div className="flex items-center hover:bg-secondary/50 transition-colors">
        {/* Drag handle */}
        <button
          {...attributes}
          {...listeners}
          className={cn(
            'flex items-center justify-center w-6 h-8 ml-1 cursor-grab active:cursor-grabbing',
            'text-muted-foreground/40 hover:text-muted-foreground',
            'opacity-0 group-hover/category:opacity-100 transition-opacity'
          )}
        >
          <GripVertical className="h-3.5 w-3.5" />
        </button>

        <button
          onClick={onToggle}
          className="flex-1 flex items-center gap-2 px-2 py-2 text-sm"
        >
          <div className="flex h-6 w-6 items-center justify-center rounded-md text-muted-foreground bg-secondary/50">
            <CategoryIcon className="h-3.5 w-3.5" />
          </div>
          <span className="flex-1 text-left font-medium text-foreground/90">
            {category.name}
          </span>
          <span className="text-xs text-muted-foreground tabular-nums">
            {filters.length}
          </span>
          <ChevronDown
            className={cn(
              'h-4 w-4 text-muted-foreground transition-transform duration-200',
              isExpanded ? 'rotate-180' : ''
            )}
          />
        </button>

        {/* Category Actions */}
        {(onEditCategory || onDeleteCategory) && (
          <DropdownMenu>
            <DropdownMenuTrigger asChild>
              <button
                className={cn(
                  'mr-2 p-1 rounded-md transition-all duration-150',
                  'opacity-0 group-hover/category:opacity-100',
                  'text-muted-foreground hover:text-foreground hover:bg-secondary/80',
                  'focus:opacity-100 focus:outline-none focus:ring-1 focus:ring-violet-500/50'
                )}
                onClick={(e) => e.stopPropagation()}
              >
                <MoreHorizontal className="h-4 w-4" />
              </button>
            </DropdownMenuTrigger>
            <DropdownMenuContent align="end" className="w-40">
              {onEditCategory && (
                <DropdownMenuItem onClick={() => onEditCategory(category)}>
                  <Pencil className="h-4 w-4 mr-2" />
                  Edit
                </DropdownMenuItem>
              )}
              {onEditCategory && onDeleteCategory && <DropdownMenuSeparator />}
              {onDeleteCategory && (
                <DropdownMenuItem
                  onClick={() => onDeleteCategory(category)}
                  className="text-red-400 focus:text-red-400 focus:bg-red-500/10"
                >
                  <Trash2 className="h-4 w-4 mr-2" />
                  Delete
                </DropdownMenuItem>
              )}
            </DropdownMenuContent>
          </DropdownMenu>
        )}
      </div>

      {/* Filters List */}
      <div
        className={cn(
          'overflow-hidden transition-all duration-200',
          isExpanded ? 'max-h-[500px] opacity-100' : 'max-h-0 opacity-0'
        )}
      >
        <SortableContext
          items={filters.map(f => f.id)}
          strategy={verticalListSortingStrategy}
        >
          {filters.map((filter) => (
            <SortableFilterItem
              key={filter.id}
              filter={filter}
              isActive={activeFilterId === filter.id}
              showPinIcon={filter.isPinned}
              onSelect={() => onSelectFilter(filter)}
            />
          ))}
        </SortableContext>
      </div>
    </div>
  )
}

export function SavedFiltersSidebar({
  categories,
  savedFilters,
  activeFilterId,
  onSelectFilter,
  onEditCategory,
  onDeleteCategory,
  onReorderFilters,
  onReorderCategories,
  isCollapsed = false,
  onToggleCollapse,
}: SavedFiltersSidebarProps) {
  const [expandedCategories, setExpandedCategories] = useState<Set<string>>(() => {
    // Start with all categories expanded
    return new Set(categories.map(c => c.id))
  })
  const [searchQuery, setSearchQuery] = useState('')
  const [activeId, setActiveId] = useState<string | null>(null)
  const [activeDragType, setActiveDragType] = useState<DragItemType | null>(null)
  const [overCategoryId, setOverCategoryId] = useState<string | null>(null)

  const sensors = useSensors(
    useSensor(PointerSensor, {
      activationConstraint: {
        distance: 8,
      },
    }),
    useSensor(KeyboardSensor, {
      coordinateGetter: sortableKeyboardCoordinates,
    })
  )

  // Filter by search query
  const filteredFilters = useMemo(() => {
    if (!searchQuery) return savedFilters
    return savedFilters.filter((f) => {
      return (
        f.name.toLowerCase().includes(searchQuery.toLowerCase()) ||
        f.description?.toLowerCase().includes(searchQuery.toLowerCase())
      )
    })
  }, [savedFilters, searchQuery])

  // Group filters by category, with pinned filters at top
  const filtersByCategory = useMemo(() => {
    const grouped: Record<string, SavedFilter[]> = {}

    // First, collect pinned filters
    const pinnedFilters = filteredFilters.filter((f) => f.isPinned)
    if (pinnedFilters.length > 0) {
      grouped['__pinned__'] = pinnedFilters
    }

    // Then group by category
    for (const filter of filteredFilters) {
      const catId = filter.categoryId || '__uncategorized__'
      if (!grouped[catId]) {
        grouped[catId] = []
      }
      grouped[catId].push(filter)
    }

    return grouped
  }, [filteredFilters])

  // Build display categories list (pinned first, then user categories, then uncategorized)
  const displayCategories = useMemo(() => {
    const result: { id: string; name: string; icon?: string; isSystem?: boolean }[] = []

    // Add pinned section if there are pinned filters
    if (filtersByCategory['__pinned__']?.length > 0) {
      result.push({ id: '__pinned__', name: 'Pinned', isSystem: true })
    }

    // Add user-defined categories that have filters
    for (const category of categories) {
      if (filtersByCategory[category.id]?.length > 0) {
        result.push({ id: category.id, name: category.name, icon: category.icon })
      }
    }

    // Add uncategorized if there are filters without a category
    if (filtersByCategory['__uncategorized__']?.length > 0) {
      result.push({ id: '__uncategorized__', name: 'Uncategorized', isSystem: true })
    }

    return result
  }, [categories, filtersByCategory])

  const toggleCategory = (categoryId: string) => {
    setExpandedCategories((prev) => {
      const next = new Set(prev)
      if (next.has(categoryId)) {
        next.delete(categoryId)
      } else {
        next.add(categoryId)
      }
      return next
    })
  }

  // Get the active filter being dragged
  const activeFilter = useMemo(() => {
    if (!activeId || activeDragType !== 'filter') return null
    return savedFilters.find(f => f.id === activeId) ?? null
  }, [activeId, activeDragType, savedFilters])

  // Get the active category being dragged
  const activeCategory = useMemo(() => {
    if (!activeId || activeDragType !== 'category') return null
    return categories.find(c => c.id === activeId) ?? null
  }, [activeId, activeDragType, categories])

  // Handle drag start
  const handleDragStart = (event: DragStartEvent) => {
    const id = event.active.id as string
    setActiveId(id)
    setActiveDragType(getDragItemType(id, savedFilters, categories))
  }

  // Handle drag over (for category highlighting)
  const handleDragOver = (event: DragOverEvent) => {
    const { over } = event
    if (!over) {
      setOverCategoryId(null)
      return
    }

    // Check if hovering over a filter - find its category
    const overFilter = savedFilters.find(f => f.id === over.id)
    if (overFilter) {
      setOverCategoryId(overFilter.categoryId || '__uncategorized__')
    } else {
      // Might be hovering over a category droppable
      setOverCategoryId(over.id as string)
    }
  }

  // Handle drag end
  const handleDragEnd = (event: DragEndEvent) => {
    const { active, over } = event
    const dragType = activeDragType
    setActiveId(null)
    setActiveDragType(null)
    setOverCategoryId(null)

    if (!over) return

    // Handle category reordering
    if (dragType === 'category' && onReorderCategories) {
      const activeCategory = categories.find(c => c.id === active.id)
      const overCategory = categories.find(c => c.id === over.id)
      
      if (!activeCategory || !overCategory) return
      if (active.id === over.id) return

      const oldIndex = categories.findIndex(c => c.id === active.id)
      const newIndex = categories.findIndex(c => c.id === over.id)
      
      if (oldIndex === newIndex) return

      // Create reordered array
      const reorderedCategories = [...categories]
      const [removed] = reorderedCategories.splice(oldIndex, 1)
      reorderedCategories.splice(newIndex, 0, removed)
      
      // Update order values
      const updatedCategories = reorderedCategories.map((cat, index) => ({
        ...cat,
        order: index,
      }))

      onReorderCategories(updatedCategories)
      return
    }

    // Handle filter reordering
    if (dragType === 'filter' && onReorderFilters) {
      const activeFilter = savedFilters.find(f => f.id === active.id)
      if (!activeFilter) return

      // Determine target category and position
      let targetCategoryId: string
      let targetIndex: number

      // Check if dropped on a filter
      const overFilter = savedFilters.find(f => f.id === over.id)
      if (overFilter) {
        targetCategoryId = overFilter.categoryId || '__uncategorized__'
        const categoryFilters = filtersByCategory[targetCategoryId] || []
        targetIndex = categoryFilters.findIndex(f => f.id === over.id)
      } else {
        // Dropped on a category itself - add to end
        targetCategoryId = over.id as string
        targetIndex = (filtersByCategory[targetCategoryId] || []).length
      }

      // Handle system categories
      if (targetCategoryId === '__pinned__') {
        // Can't drop into pinned - use the filter's actual category
        return
      }
      if (targetCategoryId === '__uncategorized__') {
        targetCategoryId = ''
      }

      // Check if anything changed
      const currentCategoryId = activeFilter.categoryId || ''
      if (currentCategoryId === targetCategoryId && over.id === active.id) {
        return // No change
      }

      // Create updated filters array
      const updatedFilters = savedFilters.map(f => {
        if (f.id === active.id) {
          return { ...f, categoryId: targetCategoryId }
        }
        return f
      })

      // Reorder within category if needed
      if (currentCategoryId === targetCategoryId && targetIndex >= 0) {
        // Get filters in this category and reorder
        const categoryFilters = updatedFilters.filter(
          f => (f.categoryId || '') === targetCategoryId
        )
        const otherFilters = updatedFilters.filter(
          f => (f.categoryId || '') !== targetCategoryId
        )

        // Remove the moved filter and insert at new position
        const movedFilter = categoryFilters.find(f => f.id === active.id)!
        const filteredCategoryFilters = categoryFilters.filter(f => f.id !== active.id)
        filteredCategoryFilters.splice(targetIndex, 0, movedFilter)

        onReorderFilters([...otherFilters, ...filteredCategoryFilters])
      } else {
        onReorderFilters(updatedFilters)
      }
    }
  }

  // Collapsed state - show only icons
  if (isCollapsed) {
    return (
      <div className="flex flex-col h-full w-12 border-r border-border/50 bg-card/30 backdrop-blur-sm">
        {/* Collapse toggle */}
        <div className="p-2 border-b border-border/30">
          <Tooltip>
            <TooltipTrigger asChild>
              <Button
                variant="ghost"
                size="icon"
                className="w-8 h-8 text-muted-foreground hover:text-foreground"
                onClick={onToggleCollapse}
              >
                <ChevronRight className="h-4 w-4" />
              </Button>
            </TooltipTrigger>
            <TooltipContent side="right" className="glass-card border-border/50">
              <p>Expand Saved Views</p>
            </TooltipContent>
          </Tooltip>
        </div>

        {/* Category icons */}
        <div className="flex-1 py-2 space-y-1">
          {displayCategories.map((category) => {
            const count = filtersByCategory[category.id]?.length || 0
            const isPinned = category.id === '__pinned__'
            const CategoryIcon = isPinned ? Pin : getCategoryIcon(category.icon)

            return (
              <Tooltip key={category.id}>
                <TooltipTrigger asChild>
                  <button
                    className={cn(
                      'relative flex items-center justify-center w-8 h-8 mx-auto rounded-lg transition-all duration-200',
                      isPinned
                        ? 'text-violet-400 bg-violet-500/15'
                        : 'text-muted-foreground bg-secondary/50'
                    )}
                  >
                    <CategoryIcon className="h-4 w-4" />
                    {count > 0 && (
                      <span className="absolute -top-1 -right-1 flex h-4 w-4 items-center justify-center rounded-full bg-violet-500 text-[10px] font-medium text-white">
                        {count}
                      </span>
                    )}
                  </button>
                </TooltipTrigger>
                <TooltipContent side="right" className="glass-card border-border/50">
                  <p>{category.name} ({count})</p>
                </TooltipContent>
              </Tooltip>
            )
          })}
        </div>

      </div>
    )
  }

  // Expanded state
  return (
    <DndContext
      sensors={sensors}
      collisionDetection={closestCenter}
      onDragStart={handleDragStart}
      onDragOver={handleDragOver}
      onDragEnd={handleDragEnd}
    >
      <div className="flex flex-col h-full w-64 border-r border-border/50 bg-card/30 backdrop-blur-sm">
        {/* Header */}
        <div className="flex items-center justify-between px-4 py-3 border-b border-border/30">
          <div className="flex items-center gap-2">
            <div className="flex h-7 w-7 items-center justify-center rounded-lg bg-violet-500/15 ring-1 ring-violet-500/30">
              <Bookmark className="h-3.5 w-3.5 text-violet-400" />
            </div>
            <span className="text-sm font-medium">Saved Views</span>
          </div>
          {onToggleCollapse && (
            <Button
              variant="ghost"
              size="icon"
              className="h-7 w-7 text-muted-foreground hover:text-foreground"
              onClick={onToggleCollapse}
            >
              <ChevronLeft className="h-4 w-4" />
            </Button>
          )}
        </div>

        {/* Search */}
        <div className="px-3 py-2 border-b border-border/30">
          <div className="relative">
            <Search className="absolute left-2.5 top-1/2 -translate-y-1/2 h-3.5 w-3.5 text-muted-foreground" />
            <input
              type="text"
              placeholder="Search views..."
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              className="w-full h-8 pl-8 pr-3 text-sm bg-secondary/50 border border-border/50 rounded-lg placeholder:text-muted-foreground/60 focus:outline-none focus:ring-1 focus:ring-violet-500/50 focus:border-violet-500/50 transition-all"
            />
          </div>
        </div>

        {/* Categories and Filters */}
        <div className="flex-1 overflow-y-auto py-2 scrollbar-thin">
          {/* Pinned section (system category - not sortable) */}
          {filtersByCategory['__pinned__']?.length > 0 && (
            <SystemCategorySection
              id="__pinned__"
              name="Pinned"
              icon={Pin}
              isPinned={true}
              filters={filtersByCategory['__pinned__']}
              isExpanded={expandedCategories.has('__pinned__')}
              activeFilterId={activeFilterId}
              onToggle={() => toggleCategory('__pinned__')}
              onSelectFilter={onSelectFilter}
            />
          )}

          {/* User-defined categories (sortable) */}
          <SortableContext
            items={categories.map(c => c.id)}
            strategy={verticalListSortingStrategy}
          >
            {categories.map((category) => {
              const filters = filtersByCategory[category.id] || []
              if (filters.length === 0) return null

              return (
                <SortableCategoryItem
                  key={category.id}
                  category={category}
                  isExpanded={expandedCategories.has(category.id)}
                  filters={filters}
                  activeFilterId={activeFilterId}
                  onToggle={() => toggleCategory(category.id)}
                  onSelectFilter={onSelectFilter}
                  onEditCategory={onEditCategory}
                  onDeleteCategory={onDeleteCategory}
                  isDropTarget={overCategoryId === category.id}
                />
              )
            })}
          </SortableContext>

          {/* Uncategorized section (system category - not sortable) */}
          {filtersByCategory['__uncategorized__']?.length > 0 && (
            <SystemCategorySection
              id="__uncategorized__"
              name="Uncategorized"
              icon={getCategoryIcon('folder')}
              isPinned={false}
              filters={filtersByCategory['__uncategorized__']}
              isExpanded={expandedCategories.has('__uncategorized__')}
              activeFilterId={activeFilterId}
              onToggle={() => toggleCategory('__uncategorized__')}
              onSelectFilter={onSelectFilter}
            />
          )}

          {/* Empty state */}
          {displayCategories.length === 0 && (
            <div className="flex flex-col items-center justify-center py-8 px-4 text-center">
              <div className="flex h-12 w-12 items-center justify-center rounded-xl bg-secondary/50 mb-3">
                <Bookmark className="h-6 w-6 text-muted-foreground/50" />
              </div>
              <p className="text-sm text-muted-foreground">No saved views</p>
              <p className="text-xs text-muted-foreground/60 mt-1">
                {searchQuery ? 'Try a different search' : 'Save your first view'}
              </p>
            </div>
          )}
        </div>

      </div>

      {/* Drag overlay */}
      <DragOverlay>
        {activeFilter ? <DragOverlayItem filter={activeFilter} /> : null}
        {activeCategory ? <CategoryDragOverlayItem category={activeCategory} icon={activeCategory.icon} /> : null}
      </DragOverlay>
    </DndContext>
  )
}

// System category section (pinned, uncategorized) - not sortable
interface SystemCategorySectionProps {
  id: string
  name: string
  icon: React.ComponentType<{ className?: string }>
  isPinned: boolean
  filters: SavedFilter[]
  isExpanded: boolean
  activeFilterId?: string | null
  onToggle: () => void
  onSelectFilter: (filter: SavedFilter) => void
}

function SystemCategorySection({
  id,
  name,
  icon: CategoryIcon,
  isPinned,
  filters,
  isExpanded,
  activeFilterId,
  onToggle,
  onSelectFilter,
}: SystemCategorySectionProps) {
  return (
    <div className="mb-1 group/category transition-all duration-200">
      {/* Category Header */}
      <div className="flex items-center hover:bg-secondary/50 transition-colors">
        <button
          onClick={onToggle}
          className="flex-1 flex items-center gap-2 px-3 py-2 text-sm"
        >
          <div
            className={cn(
              'flex h-6 w-6 items-center justify-center rounded-md',
              isPinned
                ? 'text-violet-400 bg-violet-500/15'
                : 'text-muted-foreground bg-secondary/50'
            )}
          >
            <CategoryIcon className="h-3.5 w-3.5" />
          </div>
          <span className="flex-1 text-left font-medium text-foreground/90">
            {name}
          </span>
          <span className="text-xs text-muted-foreground tabular-nums">
            {filters.length}
          </span>
          <ChevronDown
            className={cn(
              'h-4 w-4 text-muted-foreground transition-transform duration-200',
              isExpanded ? 'rotate-180' : ''
            )}
          />
        </button>
      </div>

      {/* Filters List */}
      <div
        className={cn(
          'overflow-hidden transition-all duration-200',
          isExpanded ? 'max-h-[500px] opacity-100' : 'max-h-0 opacity-0'
        )}
      >
        <SortableContext
          items={filters.map(f => f.id)}
          strategy={verticalListSortingStrategy}
        >
          {filters.map((filter) => (
            <SortableFilterItem
              key={filter.id}
              filter={filter}
              isActive={activeFilterId === filter.id}
              showPinIcon={filter.isPinned && id !== '__pinned__'}
              onSelect={() => onSelectFilter(filter)}
            />
          ))}
        </SortableContext>
      </div>
    </div>
  )
}
