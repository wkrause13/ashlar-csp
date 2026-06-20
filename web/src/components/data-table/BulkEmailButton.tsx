import { useState } from 'react'
import { Button } from '@/components/ui/button'
import { Mail, Loader2 } from 'lucide-react'
import {
  BulkEmailDialog,
  type BulkEmailRecipientData,
} from '@/components/bulk-email/BulkEmailDialog'
import { api } from '@/api/client'
import type { EntityType, FilterGroup, QueryResult, SortConfig } from '@/api/types'

// Fields needed to build a recipient + merge-field personalization.
const RECIPIENT_COLUMNS = [
  'id',
  'email',
  'first_name',
  'last_name',
  'title',
  'company_name',
]

interface BulkEmailButtonProps {
  entityType: string
  selectedIds: Set<string>
  queryResult: QueryResult<Record<string, unknown>> | undefined
  totalCount: number
  viewId?: string | null
  selectAllActive?: boolean
  filters: FilterGroup
  sort: SortConfig[]
}

function rowToRecipient(
  row: Record<string, unknown>,
): BulkEmailRecipientData | null {
  const email = row.email as string | undefined
  if (!email) return null
  return {
    id: row.id as string | undefined,
    email,
    firstName: row.first_name as string | undefined,
    lastName: row.last_name as string | undefined,
    title: row.title as string | undefined,
    companyName: row.company_name as string | undefined,
  }
}

export function BulkEmailButton({
  entityType,
  selectedIds,
  queryResult,
  totalCount,
  viewId,
  selectAllActive = false,
  filters,
  sort,
}: BulkEmailButtonProps) {
  const [dialogOpen, setDialogOpen] = useState(false)
  const [recipients, setRecipients] = useState<BulkEmailRecipientData[]>([])
  const [isLoading, setIsLoading] = useState(false)

  if (entityType !== 'end_users') return null

  const hasSelection = selectAllActive || selectedIds.size > 0
  const pageRecipientCount =
    queryResult?.data?.filter((row) => row.email as string | undefined).length ?? 0
  const count = selectAllActive
    ? totalCount
    : hasSelection
      ? selectedIds.size
      : pageRecipientCount

  const handleOpen = async () => {
    if (selectAllActive) {
      // "Select all across pages" spans rows that aren't loaded in queryResult
      // (which only holds the current page). Fetch every matching row the same
      // way the CSV export does so recipients cover the whole view.
      setIsLoading(true)
      try {
        const result = await api.queryEntities(entityType as EntityType, {
          columns: RECIPIENT_COLUMNS,
          filters: filters.conditions.length > 0 ? filters : undefined,
          sort,
          limit: totalCount,
          offset: 0,
        })
        setRecipients(
          result.data
            .map(rowToRecipient)
            .filter((r): r is BulkEmailRecipientData => r !== null),
        )
      } catch (error) {
        console.error('Failed to load recipients for select-all:', error)
        setIsLoading(false)
        return
      }
      setIsLoading(false)
    } else {
      const rows =
        selectedIds.size > 0
          ? queryResult?.data?.filter((row) => selectedIds.has(row.id as string)) ?? []
          : queryResult?.data ?? []
      setRecipients(
        rows
          .map(rowToRecipient)
          .filter((r): r is BulkEmailRecipientData => r !== null),
      )
    }
    setDialogOpen(true)
  }

  return (
    <>
      <Button
        variant="outline"
        size="sm"
        onClick={handleOpen}
        disabled={count === 0 || isLoading}
      >
        {isLoading ? (
          <Loader2 className="h-4 w-4 mr-2 animate-spin" />
        ) : (
          <Mail className="h-4 w-4 mr-2" />
        )}
        {hasSelection ? `Email Selected (${count})` : `Email Page (${count})`}
      </Button>

      <BulkEmailDialog
        open={dialogOpen}
        onOpenChange={setDialogOpen}
        recipients={recipients}
        viewId={viewId || undefined}
        // The send is async: keep the dialog open so the status view can poll
        // for live progress. The user closes it themselves (or runs it in the
        // background) once the campaign is created.
        onSendComplete={() => {}}
      />
    </>
  )
}
