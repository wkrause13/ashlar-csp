import { useQuery, useMutation, useQueryClient } from "@tanstack/react-query";
import { api } from "@/api/client";

export function useSyncStatus() {
  return useQuery({
    queryKey: ["sync", "status"],
    queryFn: () => api.getSyncStatus(),
    refetchInterval: 5000, // Poll every 5 seconds for near real-time updates
  });
}

export function useSyncCursors() {
  return useQuery({
    queryKey: ["sync", "cursors"],
    queryFn: () => api.listCursors(),
  });
}

export function useResetCursor() {
  const queryClient = useQueryClient();

  return useMutation({
    mutationFn: (objectName: string) => api.resetCursor(objectName),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ["sync"] });
    },
  });
}
