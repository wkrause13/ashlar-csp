import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Navigate } from 'react-router-dom'
import { api } from '@/api/client'
import { useAuth } from '@/context/AuthContext'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Database, Users, Briefcase, Package, CheckSquare, RefreshCw } from 'lucide-react'
import { useSyncStatus } from '@/hooks/useSync'
import { SyncSourceCard } from '@/components/sync/SyncSourceCard'
import { SyncActivityTable } from '@/components/sync/SyncActivityTable'
import { cn } from '@/lib/utils'

const tableIcons: Record<string, React.ElementType> = {
  companies: Database,
  end_users: Users,
  opportunities: Briefcase,
  assets: Package,
  tasks: CheckSquare,
}

const tableLabels: Record<string, string> = {
  companies: 'Companies',
  end_users: 'End Users',
  opportunities: 'Opportunities',
  assets: 'Assets',
  tasks: 'Tasks',
}

export function SyncStatusPage() {
  const { isAdmin, isLoading: authLoading } = useAuth()
  const queryClient = useQueryClient()
  const { data: syncStatus, isLoading: isStatusLoading, isFetching: isStatusFetching } = useSyncStatus()

  // Redirect non-admins
  if (!authLoading && !isAdmin) {
    return <Navigate to="/" replace />
  }

  const { data: objects } = useQuery({
    queryKey: ['objects'],
    queryFn: api.listObjects,
  })

  // Fetch recent sync activity logs
  const { data: auditLogs, isLoading: isLogsLoading } = useQuery({
    queryKey: ['auditLogs', 'sync'],
    queryFn: () => api.listAuditLogs({ 
        resource_type: 'sync', 
        limit: 10 
    }),
    refetchInterval: 30000,
  })

  const handleRefresh = () => {
    queryClient.invalidateQueries({ queryKey: ['sync'] })
    queryClient.invalidateQueries({ queryKey: ['auditLogs', 'sync'] })
    queryClient.invalidateQueries({ queryKey: ['objects'] })
  }

  return (
    <div className="space-y-6">
      <div className="flex justify-between items-center">
        <div>
          <h2 className="text-3xl font-bold tracking-tight">Sync Status</h2>
          <p className="text-muted-foreground">
            Overview of your Customer360 sync status and field mappings
          </p>
        </div>
        <Button 
          variant="outline" 
          size="sm" 
          onClick={handleRefresh}
          disabled={isStatusFetching}
        >
          <RefreshCw className={cn("h-4 w-4 mr-2", isStatusFetching && "animate-spin")} />
          Refresh
        </Button>
      </div>

      {/* Record counts */}
      <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-5">
        {syncStatus?.recordCounts &&
          Object.entries(syncStatus.recordCounts).map(([table, count]) => {
            const Icon = tableIcons[table] || Database
            return (
              <Card key={table}>
                <CardHeader className="flex flex-row items-center justify-between space-y-0 pb-2">
                  <CardTitle className="text-sm font-medium">
                    {tableLabels[table] || table}
                  </CardTitle>
                  <Icon className="h-4 w-4 text-muted-foreground" />
                </CardHeader>
                <CardContent>
                  <div className="text-2xl font-bold">{count.toLocaleString()}</div>
                </CardContent>
              </Card>
            )
          })}
      </div>

      {/* Sync cursors / Source Health */}
      <div>
        <h3 className="text-lg font-semibold mb-3">Data Sources</h3>
        {isStatusLoading ? (
            <div className="text-muted-foreground">Loading status...</div>
        ) : syncStatus?.cursors && syncStatus.cursors.length > 0 ? (
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
              {syncStatus.cursors.map((cursor) => (
                <SyncSourceCard key={cursor.objectName} cursor={cursor} />
              ))}
            </div>
        ) : (
            <p className="text-muted-foreground">No sync data available yet.</p>
        )}
      </div>

      {/* Recent Activity */}
      <div>
        <h3 className="text-lg font-semibold mb-3">Recent Sync Activity</h3>
        <SyncActivityTable logs={auditLogs?.logs || []} isLoading={isLogsLoading} />
      </div>

      {/* Objects summary (Field Mappings) */}
      <Card>
        <CardHeader>
          <CardTitle>Field Mappings</CardTitle>
          <CardDescription>Configured objects and their field mappings</CardDescription>
        </CardHeader>
        <CardContent>
          {objects && objects.length > 0 ? (
            <div className="grid gap-4 md:grid-cols-2 lg:grid-cols-3">
              {objects.map((obj) => (
                <Card key={obj.name}>
                  <CardHeader className="pb-2">
                    <CardTitle className="text-lg">{obj.name}</CardTitle>
                  </CardHeader>
                  <CardContent>
                    <p className="text-2xl font-bold">{obj.fieldCount} fields</p>
                    <div className="flex flex-wrap gap-1 mt-2">
                      {Object.entries(obj.directionCounts).map(([dir, count]) => (
                        <Badge key={dir} variant="outline" className="text-xs">
                          {dir}: {count}
                        </Badge>
                      ))}
                    </div>
                  </CardContent>
                </Card>
              ))}
            </div>
          ) : (
            <p className="text-muted-foreground">No objects configured.</p>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
