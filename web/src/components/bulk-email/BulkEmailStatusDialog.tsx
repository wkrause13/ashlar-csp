import {
  CheckCircle2,
  XCircle,
  RefreshCw,
  Mail,
  Sparkles,
  AlertTriangle,
  ArrowRight,
  Loader2,
} from 'lucide-react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
  DialogFooter,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Badge } from '@/components/ui/badge'
import { ScrollArea } from '@/components/ui/scroll-area'
import { cn } from '@/lib/utils'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/api/client'
import { BULK_EMAIL_STATUS } from '@/api/types'
import type { BulkEmailCampaignDetail } from '@/api/types'

interface BulkEmailStatusDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  campaign: BulkEmailCampaignDetail | null
  /** Called after a retry kicks off; receives the refreshed campaign. */
  onRetry?: (campaign: BulkEmailCampaignDetail) => void
  canRetry: boolean
}

function isTerminal(status: BulkEmailCampaignDetail['status'] | undefined): boolean {
  // The async send is finished when the campaign reaches a terminal status.
  // There is no 'failed' campaign status: terminal == 'completed' | 'partial'.
  return status === BULK_EMAIL_STATUS.COMPLETED || status === BULK_EMAIL_STATUS.PARTIAL
}

export function BulkEmailStatusDialog({
  open,
  onOpenChange,
  campaign,
  onRetry,
  canRetry,
}: BulkEmailStatusDialogProps) {
  const queryClient = useQueryClient()
  const campaignId = campaign?.id

  // Poll the campaign while it is still sending. Stop once it reaches a
  // terminal status (completed | partial). The initial `campaign` prop seeds
  // the cache so the first paint shows the 202 response immediately.
  const { data: polled } = useQuery({
    queryKey: ['bulkEmailCampaign', campaignId],
    queryFn: () => api.getBulkEmailCampaign(campaignId as string),
    enabled: !!campaignId && open,
    initialData: campaign ?? undefined,
    refetchInterval: (query) =>
      isTerminal(query.state.data?.status) ? false : 2000,
  })

  // Prefer the freshest polled data, fall back to the prop.
  const current = polled ?? campaign

  const retryMutation = useMutation({
    mutationFn: (id: string) => api.retryBulkEmailCampaign(id),
    onSuccess: (refreshed) => {
      // Seed the cache with the resumed campaign so polling picks up again.
      queryClient.setQueryData(['bulkEmailCampaign', refreshed.id], refreshed)
      onRetry?.(refreshed)
    },
  })

  if (!current) {
    return (
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent />
      </Dialog>
    )
  }

  const sending = current.status === BULK_EMAIL_STATUS.SENDING
  const total = current.totalRecipients ?? 0
  const done = (current.successCount ?? 0) + (current.failureCount ?? 0)
  const pct = total ? Math.round((done / total) * 100) : 0

  const failedRecipients = current.recipients.filter((r) => r.status === 'failed')
  const successRate =
    total > 0 ? Math.round((current.successCount / total) * 100) : 0
  const isFullSuccess = !sending && failedRecipients.length === 0
  const isPartialSuccess = current.successCount > 0 && failedRecipients.length > 0

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent className="max-w-lg overflow-hidden p-0 gap-0 bg-card/95 backdrop-blur-xl border-border/50">
        {/* Header with status indicator */}
        <DialogHeader className="p-6 pb-4 border-b border-border/50">
          <div className="flex items-start gap-4">
            {/* Status icon */}
            <div
              className={cn(
                'h-12 w-12 rounded-xl flex items-center justify-center shrink-0',
                sending
                  ? 'bg-primary/15 text-primary'
                  : isFullSuccess
                    ? 'bg-emerald-500/15 text-emerald-500'
                    : isPartialSuccess
                      ? 'bg-amber-500/15 text-amber-500'
                      : 'bg-red-500/15 text-red-500',
              )}
            >
              {sending ? (
                <Loader2 className="h-6 w-6 animate-spin" />
              ) : isFullSuccess ? (
                <Sparkles className="h-6 w-6" />
              ) : isPartialSuccess ? (
                <AlertTriangle className="h-6 w-6" />
              ) : (
                <XCircle className="h-6 w-6" />
              )}
            </div>

            <div className="flex-1 min-w-0">
              <DialogTitle className="text-xl font-display font-semibold tracking-tight">
                {sending
                  ? 'Sending Campaign…'
                  : isFullSuccess
                    ? 'Campaign Sent Successfully'
                    : isPartialSuccess
                      ? 'Campaign Partially Sent'
                      : 'Campaign Failed'}
              </DialogTitle>
              <p className="text-sm text-muted-foreground mt-1 truncate">
                {current.subjectTemplate}
              </p>
            </div>
          </div>
        </DialogHeader>

        {/* Stats section */}
        <div className="p-6 space-y-5">
          {sending ? (
            /* ===== Live progress (while status === 'sending') ===== */
            <div className="relative">
              <div className="flex items-center justify-between mb-2">
                <span className="text-sm text-muted-foreground flex items-center gap-2">
                  <Loader2 className="h-3.5 w-3.5 animate-spin text-primary" />
                  Sending…
                </span>
                <span className="text-sm font-medium tabular-nums">
                  {done} / {total}
                  {current.failureCount > 0 && (
                    <span className="text-red-500 ml-2">
                      {current.failureCount} failed
                    </span>
                  )}
                </span>
              </div>
              <div className="h-2 rounded-full bg-muted overflow-hidden">
                <div
                  className="h-full rounded-full bg-gradient-to-r from-primary to-primary/70 transition-all duration-500 ease-out"
                  style={{ width: `${pct}%` }}
                />
              </div>
              <p className="text-xs text-muted-foreground mt-2">
                Your campaign is being delivered in the background. You can keep
                this open to watch progress.
              </p>
            </div>
          ) : (
            /* ===== Terminal: delivery rate ===== */
            <div className="relative">
              <div className="flex items-center justify-between mb-2">
                <span className="text-sm text-muted-foreground">Delivery Rate</span>
                <span className="text-sm font-medium tabular-nums">{successRate}%</span>
              </div>
              <div className="h-2 rounded-full bg-muted overflow-hidden">
                <div
                  className={cn(
                    'h-full rounded-full transition-all duration-700 ease-out',
                    isFullSuccess
                      ? 'bg-gradient-to-r from-emerald-500 to-teal-400'
                      : isPartialSuccess
                        ? 'bg-gradient-to-r from-amber-500 to-orange-400'
                        : 'bg-gradient-to-r from-red-500 to-rose-400',
                  )}
                  style={{ width: `${successRate}%` }}
                />
              </div>
            </div>
          )}

          {/* Stats grid */}
          <div className="grid grid-cols-3 gap-3">
            <div className="rounded-xl border border-border/50 bg-muted/30 p-4 text-center">
              <p className="text-2xl font-display font-bold tabular-nums">
                {current.totalRecipients}
              </p>
              <p className="text-xs text-muted-foreground mt-1">Total</p>
            </div>
            <div className="rounded-xl border border-emerald-500/20 bg-emerald-500/5 p-4 text-center">
              <p className="text-2xl font-display font-bold tabular-nums text-emerald-500">
                {current.successCount}
              </p>
              <p className="text-xs text-emerald-500/70 mt-1">Delivered</p>
            </div>
            <div className="rounded-xl border border-red-500/20 bg-red-500/5 p-4 text-center">
              <p className="text-2xl font-display font-bold tabular-nums text-red-500">
                {current.failureCount}
              </p>
              <p className="text-xs text-red-500/70 mt-1">Failed</p>
            </div>
          </div>

          {/* Failed recipients list (terminal only) */}
          {!sending && failedRecipients.length > 0 && (
            <div className="space-y-3">
              <div className="flex items-center justify-between">
                <h4 className="text-sm font-medium flex items-center gap-2">
                  <XCircle className="h-4 w-4 text-red-500" />
                  Failed Deliveries
                </h4>
                <Badge variant="outline" className="text-xs border-red-500/30 text-red-500">
                  {failedRecipients.length}
                </Badge>
              </div>

              <ScrollArea className="h-[180px] rounded-xl border border-border/50 bg-muted/20">
                <div className="p-2 space-y-1">
                  {failedRecipients.map((recipient) => (
                    <div
                      key={recipient.id}
                      className="flex items-center justify-between gap-3 rounded-lg px-3 py-2.5 text-sm hover:bg-accent/50 transition-colors"
                    >
                      <div className="flex items-center gap-2 min-w-0">
                        <div className="h-7 w-7 rounded-full bg-red-500/10 flex items-center justify-center shrink-0">
                          <Mail className="h-3.5 w-3.5 text-red-500" />
                        </div>
                        <span className="font-mono text-xs truncate">
                          {recipient.emailAddress}
                        </span>
                      </div>
                      <span className="text-xs text-muted-foreground shrink-0 max-w-[140px] truncate">
                        {recipient.errorMessage || 'Delivery failed'}
                      </span>
                    </div>
                  ))}
                </div>
              </ScrollArea>

              {canRetry ? (
                <Button
                  variant="outline"
                  size="sm"
                  className="w-full gap-2 border-primary/30 text-primary hover:bg-primary/10"
                  onClick={() => retryMutation.mutate(current.id)}
                  disabled={retryMutation.isPending}
                >
                  {retryMutation.isPending ? (
                    <Loader2 className="h-4 w-4 animate-spin" />
                  ) : (
                    <RefreshCw className="h-4 w-4" />
                  )}
                  Retry Failed Recipients
                </Button>
              ) : (
                <p className="text-xs text-muted-foreground text-center py-2">
                  Admin access required to retry failed deliveries
                </p>
              )}
            </div>
          )}

          {/* Full success message (terminal only) */}
          {isFullSuccess && (
            <div className="flex items-center gap-3 rounded-xl border border-emerald-500/30 bg-emerald-500/10 p-4">
              <CheckCircle2 className="h-5 w-5 text-emerald-500 shrink-0" />
              <div>
                <p className="text-sm font-medium text-emerald-400">
                  All emails delivered successfully
                </p>
                <p className="text-xs text-emerald-500/70 mt-0.5">
                  Recipients will receive their personalized messages shortly
                </p>
              </div>
            </div>
          )}
        </div>

        {/* Footer */}
        <DialogFooter className="p-6 pt-4 border-t border-border/50 bg-muted/20">
          <Button
            variant="outline"
            onClick={() => onOpenChange(false)}
            className="flex-1 sm:flex-none"
          >
            {sending ? 'Run in Background' : 'Close'}
          </Button>
          {isFullSuccess && (
            <Button
              onClick={() => onOpenChange(false)}
              className="flex-1 sm:flex-none gap-2"
            >
              Done
              <ArrowRight className="h-4 w-4" />
            </Button>
          )}
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}
