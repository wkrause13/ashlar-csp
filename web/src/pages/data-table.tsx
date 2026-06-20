import { useState, useEffect, useMemo, useCallback, useRef } from "react";
import { useParams, useSearchParams } from "react-router-dom";
import {
  useQuery,
  useMutation,
  useQueryClient,
  keepPreviousData,
} from "@tanstack/react-query";
import { api } from "@/api/client";
import { buildViewUpdatePayload } from "@/lib/views";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Button } from "@/components/ui/button";
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from "@/components/ui/dropdown-menu";
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from "@/components/ui/alert-dialog";
import { Filter, RefreshCw, Download, X, Bookmark, ChevronDown, Save, Plus, Trash2, Pencil, Layers } from "lucide-react";
import { DataTable } from "@/components/data-table/DataTable";
import { GroupedDataTable } from "@/components/data-table/GroupedDataTable";
import { FilterBuilder } from "@/components/data-table/FilterBuilder";
import { ColumnManager } from "@/components/data-table/ColumnManager";
import { Pagination } from "@/components/data-table/Pagination";
import { SavedFiltersSidebar } from "@/components/data-table/SavedFiltersSidebar";
import { SaveFilterDialog } from "@/components/data-table/SaveFilterDialog";
import { EditCategoryDialog } from "@/components/data-table/EditCategoryDialog";
import { RenameViewDialog } from "@/components/data-table/RenameViewDialog";
import { BulkEmailButton } from "@/components/data-table/BulkEmailButton";
import type {
  EntityType,
  View,
  ColumnConfig,
  FilterGroup,
  SortConfig,
  FilterCategory,
  SavedFilter,
  FilterCondition,
} from "@/api/types";
import {
  ENTITY_LABELS,
  EMPTY_FILTER_GROUP,
} from "@/components/data-table/types";

export function DataTablePage() {
  const { entityType } = useParams<{ entityType: EntityType }>();
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();

  // Get URL params for deep linking
  const viewIdFromUrl = searchParams.get("view");
  const pageFromUrl = searchParams.get("page");
  const pageSizeFromUrl = searchParams.get("pageSize");

  // Capture initial URL params (these don't change after mount)
  const initialUrlParams = useRef({
    page: pageFromUrl,
    pageSize: pageSizeFromUrl,
    view: viewIdFromUrl,
  });

  // State
  const [currentViewId, setCurrentViewId] = useState<string | null>(null);
  const [columns, setColumns] = useState<ColumnConfig[]>([]);
  const [filters, setFilters] = useState<FilterGroup>(EMPTY_FILTER_GROUP);
  const [debouncedFilters, setDebouncedFilters] =
    useState<FilterGroup>(EMPTY_FILTER_GROUP);
  const [sort, setSort] = useState<SortConfig[]>([]);
  const [pageSize, setPageSize] = useState(() => {
    const parsed = pageSizeFromUrl ? parseInt(pageSizeFromUrl, 10) : NaN;
    return !isNaN(parsed) && parsed > 0 ? parsed : 25;
  });
  const [page, setPage] = useState(() => {
    const parsed = pageFromUrl ? parseInt(pageFromUrl, 10) : NaN;
    return !isNaN(parsed) && parsed >= 0 ? parsed : 0;
  });
  const [showFilters, setShowFilters] = useState(false);
  const [selectedIds, setSelectedIds] = useState<Set<string>>(new Set());
  const [selectAllActive, setSelectAllActive] = useState(false); // True when "select all across pages" is active
  const [isExporting, setIsExporting] = useState(false);
  const [sidebarCollapsed, setSidebarCollapsed] = useState(() => {
    const stored = localStorage.getItem("saved-filters-collapsed");
    return stored === "true";
  });
  const [activeSavedFilterId, setActiveSavedFilterId] = useState<string | null>(viewIdFromUrl);
  const [hasAppliedUrlView, setHasAppliedUrlView] = useState(false);
  const [isInitialized, setIsInitialized] = useState(false);
  const [saveFilterDialogOpen, setSaveFilterDialogOpen] = useState(false);
  const [deleteConfirmOpen, setDeleteConfirmOpen] = useState(false);
  const [renameViewDialogOpen, setRenameViewDialogOpen] = useState(false);
  const [editCategoryDialogOpen, setEditCategoryDialogOpen] = useState(false);
  const [categoryToEdit, setCategoryToEdit] = useState<FilterCategory | null>(null);
  const [deleteCategoryConfirmOpen, setDeleteCategoryConfirmOpen] = useState(false);
  const [categoryToDelete, setCategoryToDelete] = useState<FilterCategory | null>(null);
  const [groupBy, setGroupBy] = useState<string | null>(null);

  // Validate entity type
  const validEntityType = entityType as EntityType;
  const isValidEntity = [
    "companies",
    "end_users",
    "opportunities",
    "assets",
    "tasks",
  ].includes(validEntityType);

  // Fetch saved views (filters) from API
  const { data: savedViews = [] } = useQuery({
    queryKey: ["views", validEntityType],
    queryFn: () => api.listViews(validEntityType),
    enabled: isValidEntity,
  });

  // Fetch view categories from API (scoped by entity type)
  const { data: viewCategories = [] } = useQuery({
    queryKey: ["viewCategories", validEntityType],
    queryFn: () => api.listViewCategories(validEntityType),
    enabled: isValidEntity,
  });

  // Views are used directly as saved filters (View type is aliased to SavedFilter)
  const savedFilters: View[] = savedViews;

  // Use ViewCategory as FilterCategory (they're aliases)
  const filterCategories: FilterCategory[] = viewCategories;

  // Persist sidebar collapsed state
  useEffect(() => {
    localStorage.setItem("saved-filters-collapsed", String(sidebarCollapsed));
  }, [sidebarCollapsed]);

  // Debounce filter changes to avoid refetching on every keystroke
  const debounceTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const isInitialFilterRender = useRef(true);
  useEffect(() => {
    if (debounceTimerRef.current) {
      clearTimeout(debounceTimerRef.current);
    }
    debounceTimerRef.current = setTimeout(() => {
      setDebouncedFilters(filters);
      // Only reset page when filters change after initial render (not on mount)
      if (!isInitialFilterRender.current) {
        setPage(0);
      }
      isInitialFilterRender.current = false;
    }, 300);
    return () => {
      if (debounceTimerRef.current) {
        clearTimeout(debounceTimerRef.current);
      }
    };
  }, [filters]);

  // Saved filters are already filtered by entity type from the API
  const entitySavedFilters = savedFilters;

  // Get the currently active saved filter (if any)
  const activeSavedFilter = useMemo(() => {
    if (!activeSavedFilterId) return null;
    return savedFilters.find((f) => f.id === activeSavedFilterId) ?? null;
  }, [savedFilters, activeSavedFilterId]);

  // Apply view from URL when saved views are loaded (deep linking)
  // Also handles ad-hoc URL params (renewal_days, health_status) which can be combined with views
  useEffect(() => {
    if (hasAppliedUrlView) return;

    // If there's a view ID in the URL, wait for saved views to load
    if (viewIdFromUrl && savedFilters.length === 0) return;

    // Build ad-hoc filter conditions from URL params
    const healthStatusFromUrl = searchParams.get("health_status");
    const renewalDaysFromUrl = searchParams.get("renewal_days");
    const adHocConditions: (FilterCondition | FilterGroup)[] = [];

    // Handle health status filter
    if (healthStatusFromUrl) {
      adHocConditions.push({ id: 'health-status', field: 'health_status', operator: 'eq', value: healthStatusFromUrl });
    }

    // Handle renewal days filter
    // The dashboard groups renewals into exclusive buckets: 0-30, 31-60, 61-90, 91-120 days
    if (renewalDaysFromUrl) {
      const days = parseInt(renewalDaysFromUrl, 10);
      if (!isNaN(days) && days > 0) {
        const today = new Date();
        today.setHours(0, 0, 0, 0);

        // Determine the start of the bucket (exclusive lower bound)
        let bucketStart = 0;
        if (days === 60) bucketStart = 30;
        else if (days === 90) bucketStart = 60;
        else if (days === 120) bucketStart = 90;

        const startDate = new Date(today);
        startDate.setDate(startDate.getDate() + bucketStart);
        const endDate = new Date(today);
        endDate.setDate(endDate.getDate() + days);

        // Format dates as YYYY-MM-DD for the filter
        const startDateStr = startDate.toISOString().split('T')[0];
        const endDateStr = endDate.toISOString().split('T')[0];

        // For 30-day bucket: next_renewal_date >= today AND next_renewal_date <= today + 30
        // For other buckets: next_renewal_date > lower_bound AND next_renewal_date <= upper_bound
        if (bucketStart === 0) {
          adHocConditions.push({ id: 'renewal-start', field: 'next_renewal_date', operator: 'gte', value: startDateStr });
        } else {
          adHocConditions.push({ id: 'renewal-start', field: 'next_renewal_date', operator: 'gt', value: startDateStr });
        }
        adHocConditions.push({ id: 'renewal-end', field: 'next_renewal_date', operator: 'lte', value: endDateStr });
      }
    }

    // Start with base filters (from view or empty)
    let baseFilters: FilterGroup = EMPTY_FILTER_GROUP;

    // If there's a view, apply its configuration
    if (viewIdFromUrl) {
      const viewFromUrl = savedFilters.find((f) => f.id === viewIdFromUrl);
      if (viewFromUrl) {
        baseFilters = viewFromUrl.config?.filters ?? EMPTY_FILTER_GROUP;
        const viewColumns = viewFromUrl.config?.columns ?? [];
        const viewSort = viewFromUrl.config?.sort ?? [];
        const viewPageSize = viewFromUrl.config?.pageSize ?? 25;
        if (viewColumns.length > 0) {
          setColumns(viewColumns);
        }
        setSort(viewSort);
        if (!initialUrlParams.current.pageSize) {
          setPageSize(viewPageSize);
        }
        setGroupBy(viewFromUrl.groupBy || null);
        setActiveSavedFilterId(viewIdFromUrl);
      }
    }

    // Merge ad-hoc conditions with view filters
    let finalFilters: FilterGroup;
    if (adHocConditions.length > 0) {
      // If we have both view filters and ad-hoc conditions, combine them
      if (baseFilters.conditions && baseFilters.conditions.length > 0) {
        // Add ad-hoc conditions to the existing view filters
        finalFilters = {
          ...baseFilters,
          conditions: [...baseFilters.conditions, ...adHocConditions],
        };
      } else {
        // Only ad-hoc conditions
        finalFilters = { id: 'url-filters', logic: 'AND' as const, conditions: adHocConditions };
      }
      // Auto-expand filter panel to show the applied filters
      setShowFilters(true);
    } else {
      // Only view filters (or empty)
      finalFilters = baseFilters;
    }

    setFilters(finalFilters);
    setDebouncedFilters(finalFilters);
    setHasAppliedUrlView(true);
  }, [savedFilters, viewIdFromUrl, hasAppliedUrlView, searchParams]);

  // Mark as initialized after URL view has been applied and a short delay
  useEffect(() => {
    if (hasAppliedUrlView && !isInitialized) {
      // Small delay to ensure all state updates have settled
      const timer = setTimeout(() => {
        setIsInitialized(true);
      }, 50);
      return () => clearTimeout(timer);
    }
  }, [hasAppliedUrlView, isInitialized]);

  // Update URL when active view, page, or pageSize changes
  useEffect(() => {
    // Skip during initialization to preserve URL params
    if (!isInitialized) return;
    
    const newParams = new URLSearchParams(searchParams);
    let changed = false;

    // Update view param
    const currentViewParam = newParams.get("view");
    if (activeSavedFilterId !== currentViewParam) {
      if (activeSavedFilterId) {
        newParams.set("view", activeSavedFilterId);
      } else {
        newParams.delete("view");
      }
      changed = true;
    }

    // Update page param (only include if not 0)
    const currentPageParam = newParams.get("page");
    const expectedPageParam = page > 0 ? String(page) : null;
    if (expectedPageParam !== currentPageParam) {
      if (expectedPageParam) {
        newParams.set("page", expectedPageParam);
      } else {
        newParams.delete("page");
      }
      changed = true;
    }

    // Update pageSize param (only include if not default 25)
    const currentPageSizeParam = newParams.get("pageSize");
    const expectedPageSizeParam = pageSize !== 25 ? String(pageSize) : null;
    if (expectedPageSizeParam !== currentPageSizeParam) {
      if (expectedPageSizeParam) {
        newParams.set("pageSize", expectedPageSizeParam);
      } else {
        newParams.delete("pageSize");
      }
      changed = true;
    }

    if (changed) {
      setSearchParams(newParams, { replace: true });
    }
  }, [activeSavedFilterId, page, pageSize, isInitialized, searchParams, setSearchParams]);

  // Fetch metadata
  const { data: metadata = [], isLoading: metadataLoading } = useQuery({
    queryKey: ["entityMetadata", validEntityType],
    queryFn: () => api.getEntityMetadata(validEntityType),
    enabled: isValidEntity,
  });

  // Fetch views (for loading state and default view)
  const { isLoading: viewsLoading } = useQuery({
    queryKey: ["views", validEntityType],
    queryFn: () => api.listViews(validEntityType),
    enabled: isValidEntity,
  });

  // Fetch default view
  const { data: defaultView } = useQuery({
    queryKey: ["defaultView", validEntityType],
    queryFn: () => api.getDefaultView(validEntityType),
    enabled: isValidEntity && !currentViewId,
  });

  // Build the list of columns to fetch - always include 'id' for row navigation
  // Also include groupBy field if it's not already visible
  const queryColumns = useMemo(() => {
    const visibleFields = columns.filter((c) => c.visible).map((c) => c.field);
    const result = [...visibleFields];
    if (!result.includes("id")) {
      result.unshift("id");
    }
    // Include groupBy field if not already in the list
    if (groupBy && !result.includes(groupBy)) {
      result.push(groupBy);
    }
    return result;
  }, [columns, groupBy]);

  // When grouped, fetch all records (up to a reasonable limit)
  const effectiveLimit = groupBy ? 1000 : pageSize;
  const effectiveOffset = groupBy ? 0 : page * pageSize;

  // Query entities with current filters (uses debounced filters to avoid refetch on every keystroke)
  const {
    data: queryResult,
    isLoading: dataLoading,
    isFetching,
    refetch,
  } = useQuery({
    queryKey: [
      "entities",
      validEntityType,
      queryColumns,
      debouncedFilters,
      sort,
      groupBy ? 0 : page,
      groupBy ? 1000 : pageSize,
      groupBy,
    ],
    queryFn: () =>
      api.queryEntities(validEntityType, {
        columns: queryColumns,
        filters: debouncedFilters,
        sort,
        limit: effectiveLimit,
        offset: effectiveOffset,
      }),
    enabled: isValidEntity && columns.length > 0,
    placeholderData: keepPreviousData, // Keep showing previous data while fetching new data
    refetchOnMount: "always", // Always refetch on mount to get fresh data
  });



  // Initialize from default view (only if no URL view or ad-hoc filters are specified)
  useEffect(() => {
    // Don't apply default view if there's a view ID in the URL - let the URL view take priority
    if (viewIdFromUrl) return;
    
    // Don't apply default view if there are ad-hoc URL filters - let them take priority
    const hasAdHocFilters = searchParams.get("health_status") || searchParams.get("renewal_days");
    if (hasAdHocFilters) return;
    
    if (defaultView && !currentViewId) {
      applyView(defaultView);
    }
  }, [defaultView, viewIdFromUrl, searchParams]);

  // Initialize columns from metadata if no view is selected or if ad-hoc filters prevent default view
  useEffect(() => {
    // Check if ad-hoc URL filters are present (which prevent default view from being applied)
    const hasAdHocFilters = searchParams.get("health_status") || searchParams.get("renewal_days");
    
    // Initialize columns if:
    // 1. We have metadata
    // 2. Columns are empty
    // 3. Either no default view exists, OR ad-hoc filters are preventing the default view from being applied
    if (metadata.length > 0 && columns.length === 0 && (!defaultView || hasAdHocFilters)) {
      let defaultColumns;
      
      // Entity-specific default columns
      if (validEntityType === "tasks") {
        // Default columns for tasks: Name (action), Description, Company Name, Owner Name, Due Date
        const taskDefaultFields = ["action", "description", "company_name", "owner_source_id", "due_date"];
        defaultColumns = taskDefaultFields
          .filter((field) => metadata.some((m) => m.name === field))
          .map((field) => ({
            field,
            width: 150,
            visible: true,
          }));
      } else if (validEntityType === "companies" && hasAdHocFilters) {
        // Default columns for companies with renewal/health filters: CSM Health Score, Name, ARR, Products, CSM Owner
        const renewalDefaultFields = ["csm_health_score", "name", "arr", "products", "csm_owner"];
        defaultColumns = renewalDefaultFields
          .filter((field) => metadata.some((m) => m.name === field))
          .map((field) => ({
            field,
            width: 150,
            visible: true,
          }));
      } else {
        // Default for other entities: first 5 columns
        defaultColumns = metadata.slice(0, 5).map((m) => ({
          field: m.name,
          width: 150,
          visible: true,
        }));
      }
      
      setColumns(defaultColumns);
    }
  }, [metadata, columns.length, defaultView, validEntityType, searchParams]);

  // Refetch data after columns are initialized to ensure we get all fields
  useEffect(() => {
    if (columns.length > 0 && isValidEntity) {
      refetch();
    }
  }, [columns.length, isValidEntity, refetch]);

  // Apply a view's configuration
  const applyView = useCallback((view: View) => {
    setCurrentViewId(view.id);
    setColumns(view.config.columns);
    setFilters(view.config.filters);
    setDebouncedFilters(view.config.filters); // Set immediately to avoid debounce delay
    setSort(view.config.sort);
    // Respect initial URL params for pagination if present
    if (!initialUrlParams.current.pageSize) {
      setPageSize(view.config.pageSize);
    }
    if (!initialUrlParams.current.page) {
      setPage(0);
    }
  }, []);


  // Handle sort
  const handleSort = useCallback((field: string) => {
    setSort((prev) => {
      const existing = prev.find((s) => s.field === field);
      if (!existing) {
        return [{ field, direction: "asc" }];
      }
      if (existing.direction === "asc") {
        return [{ field, direction: "desc" }];
      }
      return [];
    });
    setPage(0);
  }, []);

  // Handle filter changes (page reset is handled in the debounce effect)
  const handleFiltersChange = useCallback((newFilters: FilterGroup) => {
    setFilters(newFilters);
  }, []);


  // Clear selection
  const clearSelection = useCallback(() => {
    setSelectedIds(new Set());
    setSelectAllActive(false);
  }, []);

  // Handle saved filter selection (applies filters, columns, sort, pageSize, and groupBy)
  const handleSelectSavedFilter = useCallback((savedFilter: SavedFilter) => {
    setActiveSavedFilterId(savedFilter.id);
    const viewFilters = savedFilter.config?.filters ?? EMPTY_FILTER_GROUP;
    const viewColumns = savedFilter.config?.columns ?? [];
    const viewSort = savedFilter.config?.sort ?? [];
    const viewPageSize = savedFilter.config?.pageSize ?? 25;
    setFilters(viewFilters);
    setDebouncedFilters(viewFilters);
    // Apply saved columns if available
    if (viewColumns.length > 0) {
      setColumns(viewColumns);
    }
    // Apply saved sort
    setSort(viewSort);
    // Apply saved pageSize
    setPageSize(viewPageSize);
    // Apply groupBy if saved
    setGroupBy(savedFilter.groupBy || null);
    // Filters are collapsed by default - don't auto-expand when switching views
    setPage(0);
  }, []);

  // Mutation to create a new view category
  const createCategoryMutation = useMutation({
    mutationFn: (data: { name: string; icon?: string }) =>
      api.createViewCategory({
        name: data.name,
        icon: data.icon,
        order: filterCategories.length,
        entityType: validEntityType,
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["viewCategories", validEntityType] });
    },
  });

  // Mutation to create a new view
  const createViewMutation = useMutation({
    mutationFn: (data: {
      name: string;
      description?: string;
      categoryId?: string;
      isPrivate?: boolean;
    }) =>
      api.createView({
        entityType: validEntityType,
        name: data.name,
        description: data.description,
        categoryId: data.categoryId || undefined,
        config: {
          columns: [...columns],
          filters: { ...filters },
          sort,
          pageSize,
        },
        groupBy: groupBy || undefined,
        isPinned: false,
        isPrivate: data.isPrivate ?? false,
      }),
    onSuccess: (newView) => {
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
      setActiveSavedFilterId(newView.id);
    },
  });

  // Handle saving a new filter
  const handleSaveFilter = useCallback(
    async (data: {
      name: string;
      categoryId: string;
      newCategoryName?: string;
      newCategoryIcon?: string;
      description?: string;
      isPrivate?: boolean;
    }) => {
      let categoryId = data.categoryId;

      // If creating a new category, create it first via API
      if (data.newCategoryName) {
        try {
          const newCategory = await createCategoryMutation.mutateAsync({
            name: data.newCategoryName,
            icon: data.newCategoryIcon || "folder",
          });
          categoryId = newCategory.id;
        } catch (error) {
          console.error("Failed to create category:", error);
          return;
        }
      }

      // Create the view via API
      createViewMutation.mutate({
        name: data.name,
        description: data.description,
        categoryId: categoryId || undefined,
        isPrivate: data.isPrivate,
      });
    },
    [createCategoryMutation, createViewMutation]
  );

  // Mutation to update a view (saves the current table config into it)
  const updateViewMutation = useMutation({
    mutationFn: (data: { id: string; name: string; description?: string; categoryId?: string }) => {
      const existingView = savedFilters.find((f) => f.id === data.id);
      if (!existingView) throw new Error("View not found");
      return api.updateView(data.id, buildViewUpdatePayload(existingView, {
        name: data.name,
        description: data.description,
        categoryId: data.categoryId,
        config: {
          columns: [...columns],
          filters: { ...filters },
          sort,
          pageSize,
        },
        groupBy: groupBy || undefined,
      }));
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
    },
  });

  // Handle updating an existing saved filter
  const handleUpdateSavedFilter = useCallback(() => {
    if (!activeSavedFilterId || !activeSavedFilter) return;

    updateViewMutation.mutate({
      id: activeSavedFilterId,
      name: activeSavedFilter.name,
      description: activeSavedFilter.description,
      categoryId: activeSavedFilter.categoryId,
    });
  }, [activeSavedFilterId, activeSavedFilter, updateViewMutation]);

  // Mutation to delete a view
  const deleteViewMutation = useMutation({
    mutationFn: (id: string) => api.deleteView(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
      setActiveSavedFilterId(null);
      setDeleteConfirmOpen(false);
    },
  });

  // Handle deleting a saved filter
  const handleDeleteSavedFilter = useCallback(() => {
    if (!activeSavedFilterId) return;
    deleteViewMutation.mutate(activeSavedFilterId);
  }, [activeSavedFilterId, deleteViewMutation]);

  // Mutation to rename a view (and update category/privacy)
  const renameViewMutation = useMutation({
    mutationFn: (data: {
      id: string;
      name: string;
      description?: string;
      isPrivate?: boolean;
      categoryId?: string;
    }) => {
      const existingView = savedFilters.find((f) => f.id === data.id);
      if (!existingView) throw new Error("View not found");
      return api.updateView(data.id, buildViewUpdatePayload(existingView, {
        name: data.name,
        description: data.description,
        categoryId: data.categoryId,
        isPrivate: data.isPrivate,
      }));
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
    },
  });

  // Handle renaming a saved filter (and updating category/privacy)
  const handleRenameView = useCallback(
    (
      id: string,
      name: string,
      description?: string,
      isPrivate?: boolean,
      categoryId?: string,
    ) => {
      renameViewMutation.mutate({ id, name, description, isPrivate, categoryId });
    },
    [renameViewMutation]
  );

  // Handle opening edit category dialog
  const handleEditCategory = useCallback((category: FilterCategory) => {
    setCategoryToEdit(category);
    setEditCategoryDialogOpen(true);
  }, []);

  // Mutation to update a category
  const updateCategoryMutation = useMutation({
    mutationFn: (data: { id: string; name: string; icon: string }) =>
      api.updateViewCategory(data.id, { name: data.name, icon: data.icon }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["viewCategories", validEntityType] });
    },
  });

  // Handle saving category edits
  const handleSaveCategoryEdit = useCallback(
    (id: string, name: string, icon: string) => {
      updateCategoryMutation.mutate({ id, name, icon });
    },
    [updateCategoryMutation]
  );

  // Handle opening delete category confirmation
  const handleDeleteCategoryClick = useCallback((category: FilterCategory) => {
    setCategoryToDelete(category);
    setDeleteCategoryConfirmOpen(true);
  }, []);

  // Mutation to delete a category
  const deleteCategoryMutation = useMutation({
    mutationFn: (id: string) => api.deleteViewCategory(id),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["viewCategories", validEntityType] });
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
      setCategoryToDelete(null);
      setDeleteCategoryConfirmOpen(false);
    },
  });

  // Handle confirming category deletion
  const handleDeleteCategory = useCallback(() => {
    if (!categoryToDelete) return;
    deleteCategoryMutation.mutate(categoryToDelete.id);
  }, [categoryToDelete, deleteCategoryMutation]);

  // Mutation to move a view to a different category (sidebar drag-and-drop)
  const moveViewCategoryMutation = useMutation({
    mutationFn: (data: { id: string; categoryId?: string }) => {
      const existingView = savedFilters.find((f) => f.id === data.id);
      if (!existingView) throw new Error("View not found");
      return api.updateView(data.id, buildViewUpdatePayload(existingView, {
        categoryId: data.categoryId,
      }));
    },
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["views", validEntityType] });
    },
  });

  // Handle reordering filters (drag and drop). Within-category ordering isn't
  // persisted (there's no server-side order field), but dragging a view into a
  // different category is saved here.
  const handleReorderFilters = useCallback(
    (reorderedFilters: SavedFilter[]) => {
      for (const reordered of reorderedFilters) {
        const current = savedFilters.find((f) => f.id === reordered.id);
        if (!current) continue;
        const newCategoryId = reordered.categoryId || undefined;
        const currentCategoryId = current.categoryId || undefined;
        if (newCategoryId !== currentCategoryId) {
          moveViewCategoryMutation.mutate({
            id: reordered.id,
            categoryId: newCategoryId,
          });
        }
      }
    },
    [savedFilters, moveViewCategoryMutation]
  );

  // Mutation to reorder categories
  const reorderCategoriesMutation = useMutation({
    mutationFn: (categories: FilterCategory[]) =>
      api.reorderViewCategories(
        categories.map((c, index) => ({ id: c.id, order: index }))
      ),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["viewCategories", validEntityType] });
    },
  });

  // Handle reordering categories (drag and drop)
  const handleReorderCategories = useCallback(
    (reorderedCategories: FilterCategory[]) => {
      reorderCategoriesMutation.mutate(reorderedCategories);
    },
    [reorderCategoriesMutation]
  );

  // Select all rows across all pages
  const selectAll = useCallback(() => {
    setSelectAllActive(true);
    // We don't need to store all IDs - we'll fetch them during export
  }, []);

  // Handle selection change from DataTable - if user manually changes selection, deactivate "select all"
  const handleSelectionChange = useCallback(
    (newSelectedIds: Set<string>) => {
      setSelectedIds(newSelectedIds);
      // If user deselects anything while selectAll is active, turn it off
      if (selectAllActive && newSelectedIds.size < (queryResult?.total ?? 0)) {
        setSelectAllActive(false);
      }
    },
    [selectAllActive, queryResult?.total]
  );

  // Export all filtered data to CSV
  const exportToCSV = useCallback(async () => {
    if (!queryResult || queryResult.total === 0) return;

    setIsExporting(true);

    try {
      // Get visible column fields
      const visibleFields = columns
        .filter((c) => c.visible)
        .map((c) => c.field);
      const exportColumns = visibleFields.includes("id")
        ? visibleFields
        : ["id", ...visibleFields];

      // Get metadata labels for headers
      const headers = visibleFields.map((field) => {
        const meta = metadata.find((m) => m.name === field);
        return meta?.label ?? field;
      });

      // Fetch all rows matching current filters (no pagination)
      const totalToFetch = queryResult.total;
      console.log(
        "Exporting all rows, total:",
        totalToFetch,
        "filters:",
        debouncedFilters
      );
      const result = await api.queryEntities(validEntityType, {
        columns: exportColumns,
        filters:
          debouncedFilters.conditions.length > 0
            ? debouncedFilters
            : undefined,
        sort,
        limit: totalToFetch,
        offset: 0,
      });
      console.log("Export result:", result.data.length, "rows");

      // Build CSV content
      const escapeCSV = (value: unknown): string => {
        if (value === null || value === undefined) return "";
        const str = String(value);
        if (str.includes(",") || str.includes('"') || str.includes("\n")) {
          return `"${str.replace(/"/g, '""')}"`;
        }
        return str;
      };

      const csvRows = [
        headers.join(","),
        ...result.data.map((row) =>
          visibleFields.map((field) => escapeCSV(row[field])).join(",")
        ),
      ];

      const csvContent = csvRows.join("\n");
      const blob = new Blob([csvContent], { type: "text/csv;charset=utf-8;" });
      const url = URL.createObjectURL(blob);
      const link = document.createElement("a");
      link.href = url;
      link.download = `${validEntityType}_export_${
        new Date().toISOString().split("T")[0]
      }.csv`;
      document.body.appendChild(link);
      link.click();
      document.body.removeChild(link);
      URL.revokeObjectURL(url);
    } catch (error) {
      console.error("Export failed:", error);
    } finally {
      setIsExporting(false);
    }
  }, [
    columns,
    metadata,
    validEntityType,
    debouncedFilters,
    sort,
    queryResult,
  ]);

  if (!isValidEntity) {
    return (
      <div className="p-6">
        <h1 className="text-2xl font-bold text-destructive">
          Invalid entity type
        </h1>
        <p className="text-muted-foreground">
          Please select a valid entity type from the navigation.
        </p>
      </div>
    );
  }

  const isLoading = metadataLoading || viewsLoading || dataLoading;

  if (isLoading && !queryResult) {
    return (
      <div className="flex items-center justify-center h-64 text-muted-foreground">
        Loading...
      </div>
    );
  }

  return (
    <div className="flex -ml-4 sm:-ml-6 lg:-ml-8 -mr-4 sm:-mr-6 lg:-mr-8 -my-6 lg:-my-8 min-h-[calc(100vh-4rem)]">
      {/* Saved Filters Sidebar */}
      <div className="shrink-0">
        <SavedFiltersSidebar
          categories={filterCategories}
          savedFilters={entitySavedFilters}
          activeFilterId={activeSavedFilterId}
          onSelectFilter={handleSelectSavedFilter}
          onEditCategory={handleEditCategory}
          onDeleteCategory={handleDeleteCategoryClick}
          onReorderFilters={handleReorderFilters}
          onReorderCategories={handleReorderCategories}
          isCollapsed={sidebarCollapsed}
          onToggleCollapse={() => setSidebarCollapsed(!sidebarCollapsed)}
        />
      </div>

      {/* Save View Dialog */}
      <SaveFilterDialog
        open={saveFilterDialogOpen}
        onOpenChange={setSaveFilterDialogOpen}
        categories={filterCategories}
        filters={filters}
        columns={columns}
        groupBy={groupBy}
        groupByLabel={groupBy ? metadata.find((m) => m.name === groupBy)?.label : undefined}
        onSave={handleSaveFilter}
      />

      {/* Delete View Confirmation Dialog */}
      <AlertDialog open={deleteConfirmOpen} onOpenChange={setDeleteConfirmOpen}>
        <AlertDialogContent className="glass-card">
          <AlertDialogHeader>
            <AlertDialogTitle>Delete View</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete "{activeSavedFilter?.name}"? This action cannot be undone.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDeleteSavedFilter}
              className="bg-red-600 hover:bg-red-700 text-white"
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Edit Category Dialog */}
      <EditCategoryDialog
        open={editCategoryDialogOpen}
        onOpenChange={setEditCategoryDialogOpen}
        category={categoryToEdit}
        onSave={handleSaveCategoryEdit}
      />

      {/* Rename View Dialog */}
      <RenameViewDialog
        open={renameViewDialogOpen}
        onOpenChange={setRenameViewDialogOpen}
        view={activeSavedFilter}
        categories={filterCategories}
        onSave={handleRenameView}
      />

      {/* Delete Category Confirmation Dialog */}
      <AlertDialog open={deleteCategoryConfirmOpen} onOpenChange={setDeleteCategoryConfirmOpen}>
        <AlertDialogContent className="glass-card">
          <AlertDialogHeader>
            <AlertDialogTitle>Delete Category</AlertDialogTitle>
            <AlertDialogDescription>
              Are you sure you want to delete "{categoryToDelete?.name}"? Views in this category will be moved to Uncategorized.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleDeleteCategory}
              className="bg-red-600 hover:bg-red-700 text-white"
            >
              Delete
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>

      {/* Main Content */}
      <div className="flex-1 py-6 lg:py-8 px-4 sm:px-6 lg:px-8 overflow-auto min-w-0">
        <div className="space-y-4">
          {/* Header */}
          <div className="flex items-center justify-between">
            <div>
              <h1 className="text-3xl font-bold tracking-tight font-display">
                {ENTITY_LABELS[validEntityType]}
              </h1>
              <p className="text-muted-foreground">
                {queryResult?.total ?? 0} records
              </p>
            </div>
            <Button variant="outline" size="sm" onClick={() => refetch()}>
              <RefreshCw className="h-4 w-4 mr-1" />
              Refresh
            </Button>
          </div>

          {/* Toolbar */}
          <Card>
            <CardHeader className="pb-3">
              <div className="flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Button
                    variant={showFilters ? "secondary" : "outline"}
                    size="sm"
                    onClick={() => setShowFilters(!showFilters)}
                  >
                    <Filter className="h-4 w-4 mr-1" />
                    Filters
                    {filters.conditions.length > 0 && (
                      <span className="ml-1 bg-primary text-primary-foreground rounded-full px-1.5 py-0.5 text-xs">
                        {filters.conditions.length}
                      </span>
                    )}
                  </Button>
                  <ColumnManager
                    columns={columns}
                    metadata={metadata}
                    onChange={setColumns}
                  />
                  {/* Group By Selector */}
                  <DropdownMenu>
                    <DropdownMenuTrigger asChild>
                      <Button
                        variant={groupBy ? "secondary" : "outline"}
                        size="sm"
                        className="gap-1"
                      >
                        <Layers className="h-4 w-4" />
                        {groupBy
                          ? `Grouped: ${metadata.find((m) => m.name === groupBy)?.label || groupBy}`
                          : "Group by"}
                        <ChevronDown className="h-3 w-3 opacity-50" />
                      </Button>
                    </DropdownMenuTrigger>
                    <DropdownMenuContent align="start" className="w-48">
                      <DropdownMenuItem
                        onClick={() => setGroupBy(null)}
                        className={!groupBy ? "bg-secondary" : ""}
                      >
                        None
                      </DropdownMenuItem>
                      <DropdownMenuSeparator />
                      {columns
                        .filter((c) => c.visible)
                        .map((col) => {
                          const fieldMeta = metadata.find((m) => m.name === col.field);
                          return (
                            <DropdownMenuItem
                              key={col.field}
                              onClick={() => setGroupBy(col.field)}
                              className={groupBy === col.field ? "bg-secondary" : ""}
                            >
                              {fieldMeta?.label || col.field}
                            </DropdownMenuItem>
                          );
                        })}
                    </DropdownMenuContent>
                  </DropdownMenu>
                  <BulkEmailButton
                    entityType={validEntityType}
                    selectedIds={selectedIds}
                    queryResult={queryResult}
                    totalCount={queryResult?.total || 0}
                    viewId={currentViewId}
                    selectAllActive={selectAllActive}
                    filters={debouncedFilters}
                    sort={sort}
                  />
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={exportToCSV}
                    disabled={isExporting || !queryResult || queryResult.total === 0}
                  >
                    <Download className="h-4 w-4 mr-1" />
                    {isExporting ? "Exporting..." : "Export CSV"}
                  </Button>
                </div>
                {/* Save View Dropdown */}
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      variant="outline"
                      size="sm"
                      className="gap-2 text-muted-foreground hover:text-violet-400 hover:border-violet-500/50"
                    >
                      <Bookmark className="h-4 w-4" />
                      {activeSavedFilter ? activeSavedFilter.name : "Save View"}
                      <ChevronDown className="h-3 w-3 opacity-50" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-56">
                    {activeSavedFilter && (
                      <>
                        <DropdownMenuItem onClick={handleUpdateSavedFilter}>
                          <Save className="h-4 w-4 mr-2" />
                          Update "{activeSavedFilter.name}"
                        </DropdownMenuItem>
                        <DropdownMenuItem onClick={() => setRenameViewDialogOpen(true)}>
                          <Pencil className="h-4 w-4 mr-2" />
                          Edit
                        </DropdownMenuItem>
                        <DropdownMenuSeparator />
                      </>
                    )}
                    <DropdownMenuItem onClick={() => setSaveFilterDialogOpen(true)}>
                      <Plus className="h-4 w-4 mr-2" />
                      Save as New View
                    </DropdownMenuItem>
                    {activeSavedFilter && (
                      <>
                        <DropdownMenuSeparator />
                        <DropdownMenuItem
                          onClick={() => setDeleteConfirmOpen(true)}
                          className="text-red-400 focus:text-red-400 focus:bg-red-500/10"
                        >
                          <Trash2 className="h-4 w-4 mr-2" />
                          Delete "{activeSavedFilter.name}"
                        </DropdownMenuItem>
                      </>
                    )}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>
            </CardHeader>

            {/* Selection actions */}
            {(selectedIds.size > 0 || selectAllActive) && (
              <CardContent className="border-t pt-4 pb-4">
                <div className="flex items-center gap-4">
                  <span className="text-sm text-muted-foreground">
                    {selectAllActive
                      ? `All ${queryResult?.total ?? 0} rows selected`
                      : `${selectedIds.size} row${
                          selectedIds.size !== 1 ? "s" : ""
                        } selected`}
                  </span>
                  {!selectAllActive &&
                    queryResult?.total &&
                    queryResult.total > selectedIds.size && (
                      <Button
                        variant="link"
                        size="sm"
                        className="p-0 h-auto"
                        onClick={selectAll}
                      >
                        Select all {queryResult.total} rows
                      </Button>
                    )}
                  <Button variant="ghost" size="sm" onClick={clearSelection}>
                    <X className="h-4 w-4 mr-1" />
                    Clear selection
                  </Button>
                </div>
              </CardContent>
            )}

            {/* Filters */}
            {showFilters && (
              <CardContent className="border-t pt-4">
                <FilterBuilder
                  filters={filters}
                  metadata={metadata}
                  onChange={handleFiltersChange}
                />
              </CardContent>
            )}
          </Card>

          {/* Data Table */}
          <Card>
            <CardContent className="p-0">
              {groupBy ? (
                <GroupedDataTable
                  data={queryResult?.data ?? []}
                  columns={columns}
                  metadata={metadata}
                  sort={sort}
                  onSort={handleSort}
                  groupBy={groupBy}
                  isLoading={dataLoading}
                  isFetching={isFetching}
                  entityType={validEntityType}
                  selectedIds={selectedIds}
                  onSelectionChange={handleSelectionChange}
                  selectAllActive={selectAllActive}
                />
              ) : (
                <DataTable
                  data={queryResult?.data ?? []}
                  columns={columns}
                  metadata={metadata}
                  sort={sort}
                  onSort={handleSort}
                  isLoading={dataLoading}
                  isFetching={isFetching}
                  entityType={validEntityType}
                  selectedIds={selectedIds}
                  onSelectionChange={handleSelectionChange}
                  selectAllActive={selectAllActive}
                />
              )}
            </CardContent>
          </Card>

          {/* Pagination - hidden when grouped */}
          {!groupBy && (
            <Pagination
              page={page}
              pageSize={pageSize}
              total={queryResult?.total ?? 0}
              onPageChange={setPage}
              onPageSizeChange={(size) => {
                setPageSize(size);
                setPage(0);
              }}
            />
          )}
        </div>
      </div>
    </div>
  );
}
