import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { api } from '@/api/client'
import type { AuditAction, AuditResourceType } from '@/api/types'
import { AUDIT_ACTION_LABELS, AUDIT_RESOURCE_LABELS } from '@/api/types'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select"
import { Input } from '@/components/ui/input'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table"
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from "@/components/ui/tooltip"
import { ChevronLeft, ChevronRight, Search, X, Info, Calendar } from 'lucide-react'

const PAGE_SIZE = 25

const ACTION_COLORS: Record<AuditAction, string> = {
  login: 'bg-green-100 text-green-800',
  logout: 'bg-gray-100 text-gray-800',
  create: 'bg-blue-100 text-blue-800',
  update: 'bg-yellow-100 text-yellow-800',
  delete: 'bg-red-100 text-red-800',
  connect: 'bg-purple-100 text-purple-800',
  disconnect: 'bg-orange-100 text-orange-800',
  reset: 'bg-pink-100 text-pink-800',
  duplicate: 'bg-cyan-100 text-cyan-800',
  set_default: 'bg-indigo-100 text-indigo-800',
}

type TimeRange = 'all' | '1h' | '24h' | '7d' | '30d'

const TIME_RANGE_LABELS: Record<TimeRange, string> = {
  'all': 'All time',
  '1h': 'Last hour',
  '24h': 'Last 24 hours',
  '7d': 'Last 7 days',
  '30d': 'Last 30 days',
}

function getDateRangeFromTimeRange(timeRange: TimeRange): { start_date?: string; end_date?: string } {
  if (timeRange === 'all') {
    return {}
  }

  const now = new Date()
  const end_date = now.toISOString()
  let start: Date

  switch (timeRange) {
    case '1h':
      start = new Date(now.getTime() - 60 * 60 * 1000)
      break
    case '24h':
      start = new Date(now.getTime() - 24 * 60 * 60 * 1000)
      break
    case '7d':
      start = new Date(now.getTime() - 7 * 24 * 60 * 60 * 1000)
      break
    case '30d':
      start = new Date(now.getTime() - 30 * 24 * 60 * 60 * 1000)
      break
    default:
      return {}
  }

  return {
    start_date: start.toISOString(),
    end_date,
  }
}

export function AuditLogsPage() {
  const [page, setPage] = useState(0)
  const [userFilter, setUserFilter] = useState('')
  const [actionFilter, setActionFilter] = useState<AuditAction | ''>('')
  const [resourceFilter, setResourceFilter] = useState<AuditResourceType | ''>('')
  const [timeRange, setTimeRange] = useState<TimeRange>('all')

  const dateRange = getDateRangeFromTimeRange(timeRange)

  const { data, isLoading, error } = useQuery({
    queryKey: ['auditLogs', page, userFilter, actionFilter, resourceFilter, timeRange],
    queryFn: () => api.listAuditLogs({
      limit: PAGE_SIZE,
      offset: page * PAGE_SIZE,
      user: userFilter || undefined,
      action: actionFilter || undefined,
      resource_type: resourceFilter || undefined,
      ...dateRange,
    }),
  })

  const totalPages = data ? Math.ceil(data.total / PAGE_SIZE) : 0

  const clearFilters = () => {
    setUserFilter('')
    setActionFilter('')
    setResourceFilter('')
    setTimeRange('all')
    setPage(0)
  }

  const hasFilters = userFilter || actionFilter || resourceFilter || timeRange !== 'all'

  const formatDate = (dateString: string) => {
    const date = new Date(dateString)
    return date.toLocaleString()
  }

  const formatDetails = (details?: Record<string, unknown>) => {
    if (!details || Object.keys(details).length === 0) return null
    return JSON.stringify(details, null, 2)
  }

  return (
    <div className="space-y-6">
      <div>
        <h2 className="text-3xl font-bold tracking-tight">Audit Logs</h2>
        <p className="text-muted-foreground">
          Track all user actions and changes in the system
        </p>
      </div>

      <Card>
        <CardHeader>
          <CardTitle>Activity Log</CardTitle>
          <CardDescription>
            View and filter audit log entries
          </CardDescription>
        </CardHeader>
        <CardContent>
          {/* Filters */}
          <div className="flex flex-wrap gap-4 mb-6">
            <div className="flex-1 min-w-[200px]">
              <div className="relative">
                <Search className="absolute left-3 top-1/2 transform -translate-y-1/2 h-4 w-4 text-muted-foreground" />
                <Input
                  placeholder="Filter by user email..."
                  value={userFilter}
                  onChange={(e) => {
                    setUserFilter(e.target.value)
                    setPage(0)
                  }}
                  className="pl-9"
                />
              </div>
            </div>

            <Select
              value={timeRange}
              onValueChange={(value) => {
                setTimeRange(value as TimeRange)
                setPage(0)
              }}
            >
              <SelectTrigger className="w-[160px]">
                <Calendar className="h-4 w-4 mr-2" />
                <SelectValue placeholder="Time range" />
              </SelectTrigger>
              <SelectContent>
                {Object.entries(TIME_RANGE_LABELS).map(([value, label]) => (
                  <SelectItem key={value} value={value}>{label}</SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={actionFilter || 'all'}
              onValueChange={(value) => {
                setActionFilter(value === 'all' ? '' : value as AuditAction)
                setPage(0)
              }}
            >
              <SelectTrigger className="w-[160px]">
                <SelectValue placeholder="All actions" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All actions</SelectItem>
                {Object.entries(AUDIT_ACTION_LABELS).map(([value, label]) => (
                  <SelectItem key={value} value={value}>{label}</SelectItem>
                ))}
              </SelectContent>
            </Select>

            <Select
              value={resourceFilter || 'all'}
              onValueChange={(value) => {
                setResourceFilter(value === 'all' ? '' : value as AuditResourceType)
                setPage(0)
              }}
            >
              <SelectTrigger className="w-[160px]">
                <SelectValue placeholder="All resources" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value="all">All resources</SelectItem>
                {Object.entries(AUDIT_RESOURCE_LABELS).map(([value, label]) => (
                  <SelectItem key={value} value={value}>{label}</SelectItem>
                ))}
              </SelectContent>
            </Select>

            {hasFilters && (
              <Button variant="ghost" size="sm" onClick={clearFilters}>
                <X className="h-4 w-4 mr-1" />
                Clear filters
              </Button>
            )}
          </div>

          {/* Table */}
          {isLoading ? (
            <div className="flex items-center justify-center py-8">
              <div className="animate-spin rounded-full h-8 w-8 border-b-2 border-primary"></div>
            </div>
          ) : error ? (
            <div className="text-center py-8 text-destructive">
              Failed to load audit logs
            </div>
          ) : data?.logs && data.logs.length > 0 ? (
            <>
              <div className="border rounded-lg">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead className="w-[180px]">Timestamp</TableHead>
                      <TableHead className="w-[200px]">User</TableHead>
                      <TableHead className="w-[100px]">Action</TableHead>
                      <TableHead className="w-[120px]">Resource</TableHead>
                      <TableHead>Details</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {data.logs.map((log) => (
                      <TableRow key={log.id}>
                        <TableCell className="text-sm text-muted-foreground">
                          {formatDate(log.createdAt)}
                        </TableCell>
                        <TableCell>
                          <div>
                            <p className="font-medium text-sm">{log.userName || 'Unknown'}</p>
                            <p className="text-xs text-muted-foreground">{log.userEmail}</p>
                          </div>
                        </TableCell>
                        <TableCell>
                          <Badge className={ACTION_COLORS[log.action]} variant="secondary">
                            {AUDIT_ACTION_LABELS[log.action]}
                          </Badge>
                        </TableCell>
                        <TableCell>
                          <div>
                            <Badge variant="outline">
                              {AUDIT_RESOURCE_LABELS[log.resourceType]}
                            </Badge>
                            {log.resourceName && (
                              <p className="text-xs text-muted-foreground mt-1 truncate max-w-[150px]">
                                {log.resourceName}
                              </p>
                            )}
                          </div>
                        </TableCell>
                        <TableCell>
                          <TooltipProvider>
                            <div className="flex items-center gap-2">
                              {log.resourceId && (
                                <span className="text-xs font-mono text-muted-foreground truncate max-w-[200px]">
                                  {log.resourceId}
                                </span>
                              )}
                              {log.details && Object.keys(log.details).length > 0 && (
                                <Tooltip>
                                  <TooltipTrigger asChild>
                                    <Button variant="ghost" size="sm" className="h-6 w-6 p-0">
                                      <Info className="h-4 w-4" />
                                    </Button>
                                  </TooltipTrigger>
                                  <TooltipContent side="left" className="max-w-[400px]">
                                    <pre className="text-xs whitespace-pre-wrap">
                                      {formatDetails(log.details)}
                                    </pre>
                                  </TooltipContent>
                                </Tooltip>
                              )}
                            </div>
                          </TooltipProvider>
                        </TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>

              {/* Pagination */}
              <div className="flex items-center justify-between mt-4">
                <p className="text-sm text-muted-foreground">
                  Showing {page * PAGE_SIZE + 1} to {Math.min((page + 1) * PAGE_SIZE, data.total)} of {data.total} entries
                </p>
                <div className="flex items-center gap-2">
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPage(p => Math.max(0, p - 1))}
                    disabled={page === 0}
                  >
                    <ChevronLeft className="h-4 w-4" />
                    Previous
                  </Button>
                  <span className="text-sm text-muted-foreground">
                    Page {page + 1} of {totalPages}
                  </span>
                  <Button
                    variant="outline"
                    size="sm"
                    onClick={() => setPage(p => p + 1)}
                    disabled={page >= totalPages - 1}
                  >
                    Next
                    <ChevronRight className="h-4 w-4" />
                  </Button>
                </div>
              </div>
            </>
          ) : (
            <div className="text-center py-8 text-muted-foreground">
              No audit log entries found
            </div>
          )}
        </CardContent>
      </Card>
    </div>
  )
}
