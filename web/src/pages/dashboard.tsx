import { useQuery } from '@tanstack/react-query'
import { api } from '@/api/client'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Database, Users, Briefcase, Package, CheckSquare } from 'lucide-react'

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

export function DashboardPage() {
  const { data: syncStatus } = useQuery({
    queryKey: ['syncStatus'],
    queryFn: api.getSyncStatus,
    refetchInterval: 30000,
  })

  const { data: objects } = useQuery({
    queryKey: ['objects'],
    queryFn: api.listObjects,
  })

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight">Dashboard</h2>
        <p className="text-muted-foreground">
          Overview of your Customer360 sync status
        </p>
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

      {/* Sync cursors */}
      <Card>
        <CardHeader>
          <CardTitle>Sync Status</CardTitle>
          <CardDescription>Last sync information for each object</CardDescription>
        </CardHeader>
        <CardContent>
          {syncStatus?.cursors && syncStatus.cursors.length > 0 ? (
            <div className="space-y-4">
              {syncStatus.cursors.map((cursor) => (
                <div
                  key={cursor.objectName}
                  className="flex items-center justify-between border-b pb-4 last:border-0"
                >
                  <div>
                    <p className="font-medium">{cursor.objectName}</p>
                    <p className="text-sm text-muted-foreground">
                      Last synced: {cursor.lastSyncAt ? new Date(cursor.lastSyncAt).toLocaleString() : 'Never'}
                    </p>
                  </div>
                  <div className="text-right">
                    <Badge variant="secondary">{cursor.recordsSynced} records</Badge>
                  </div>
                </div>
              ))}
            </div>
          ) : (
            <p className="text-muted-foreground">No sync data available yet.</p>
          )}
        </CardContent>
      </Card>

      {/* Objects summary */}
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
