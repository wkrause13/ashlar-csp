import { useInfiniteQuery } from "@tanstack/react-query";
import { api } from "@/api";
import type { ExtendedActivity, ActivitiesResponse, SearchMode, SortBy } from "@/api/types";

interface UseInfiniteActivitiesParams {
  companyId: string;
  types: string;
  contactIds: string;
  userIds: string;
  dateFrom: string;
  dateTo: string;
  sortBy: SortBy;
  search: string;
  searchMode: SearchMode;
  enabled?: boolean;
}

interface UseInfiniteActivitiesResult {
  activitiesFlat: ExtendedActivity[];
  totalCount: number;
  loadedCount: number;
  hasMore: boolean;
  isFetchingNextPage: boolean;
  fetchNextPage: () => void;
  isError: boolean;
  error: Error | null;
  refetch: () => void;
}

export function useInfiniteActivities({
  companyId,
  types,
  contactIds,
  userIds,
  dateFrom,
  dateTo,
  sortBy,
  search,
  searchMode,
  enabled = true,
}: UseInfiniteActivitiesParams): UseInfiniteActivitiesResult {
  const query = useInfiniteQuery({
    queryKey: ["activities", companyId, types, contactIds, userIds, dateFrom, dateTo, sortBy, search, searchMode] as const,
    queryFn: ({ pageParam }: { pageParam?: string }) => {
      return api.getCompanyActivities(companyId, {
        types: types || undefined,
        contactIds: contactIds || undefined,
        userIds: userIds || undefined,
        dateFrom: dateFrom || undefined,
        dateTo: dateTo || undefined,
        sortBy,
        cursor: pageParam,
        limit: 20,
        search: search || undefined,
        searchMode: search ? searchMode : undefined, // Only pass mode if there's a search query
      });
    },
    initialPageParam: undefined as string | undefined,
    getNextPageParam: (lastPage: ActivitiesResponse) => lastPage.nextCursor || undefined,
    enabled,
  });

  const activitiesFlat = query.data?.pages.flatMap(page => page.activities).filter(Boolean) as ExtendedActivity[] ?? [];
  const lastPage = query.data?.pages[query.data.pages.length - 1];
  const totalCount = lastPage?.totalCount ?? 0;
  const loadedCount = activitiesFlat.length;
  const hasMore = lastPage?.hasMore ?? false;

  return {
    activitiesFlat,
    totalCount,
    loadedCount,
    hasMore,
    isFetchingNextPage: query.isFetchingNextPage,
    fetchNextPage: query.fetchNextPage,
    isError: query.isError,
    error: query.error as Error | null,
    refetch: query.refetch,
  };
}
