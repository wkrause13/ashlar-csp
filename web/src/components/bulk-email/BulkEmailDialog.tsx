import { useState, useEffect, useRef, useCallback } from 'react'
import {
  Dialog,
  DialogContent,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { ScrollArea } from '@/components/ui/scroll-area'
import { Badge } from '@/components/ui/badge'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
  DropdownMenuSeparator,
} from '@/components/ui/dropdown-menu'
import {
  Tooltip,
  TooltipContent,
  TooltipProvider,
  TooltipTrigger,
} from '@/components/ui/tooltip'
import { Textarea } from '@/components/ui/textarea'
import { TiptapEditor } from './TiptapEditor'
import { BulkEmailStatusDialog } from './BulkEmailStatusDialog'
import { api } from '@/api/client'
import type { BulkEmailCampaignDetail, EmailServiceAccount } from '@/api/types'
import {
  Mail,
  X,
  Plus,
  ChevronDown,
  ChevronLeft,
  ChevronRight,
  Send,
  Loader2,
  AlertCircle,
  User,
  Users,
  Eye,
  Pencil,
  Sparkles,
  AtSign,
  Building2,
  UserCircle,
  Hash,
  Zap,
} from 'lucide-react'
import { useQuery } from '@tanstack/react-query'
import { useAuth } from '@/context/AuthContext'
import { cn } from '@/lib/utils'

// ---------------------------------------------------------------------------
// Types
// ---------------------------------------------------------------------------

export interface BulkEmailRecipientData {
  id?: string
  email: string
  firstName?: string
  lastName?: string
  title?: string
  companyName?: string
}

interface BulkEmailDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  recipients: BulkEmailRecipientData[]
  viewId?: string
  onSendComplete: (campaign: BulkEmailCampaignDetail) => void
}

// ---------------------------------------------------------------------------
// Merge Fields with Icons
// ---------------------------------------------------------------------------

const MERGE_FIELDS = [
  { label: 'First Name', value: '{{first_name}}', icon: UserCircle },
  { label: 'Last Name', value: '{{last_name}}', icon: UserCircle },
  { label: 'Full Name', value: '{{full_name}}', icon: User },
  { label: 'Email', value: '{{email}}', icon: AtSign },
  { label: 'Title', value: '{{title}}', icon: Hash },
  { label: 'Company Name', value: '{{company_name}}', icon: Building2 },
]

// ---------------------------------------------------------------------------
// Preview helper
// ---------------------------------------------------------------------------

function renderPreview(
  template: string,
  recipient: BulkEmailRecipientData,
): string {
  return template
    .replace(/\{\{first_name\}\}/g, recipient.firstName || '')
    .replace(/\{\{last_name\}\}/g, recipient.lastName || '')
    .replace(
      /\{\{full_name\}\}/g,
      [recipient.firstName, recipient.lastName].filter(Boolean).join(' ') || '',
    )
    .replace(/\{\{email\}\}/g, recipient.email || '')
    .replace(/\{\{title\}\}/g, recipient.title || '')
    .replace(/\{\{company_name\}\}/g, recipient.companyName || '')
}

function highlightEmptyFields(html: string): string {
  return html.replace(
    /\{\{[a-z_]+\}\}/g,
    (match) =>
      `<span class="inline-flex items-center gap-1 bg-amber-500/20 text-amber-300 dark:text-amber-200 px-1.5 py-0.5 rounded text-xs font-mono border border-amber-500/30">${match}</span>`,
  )
}

// ---------------------------------------------------------------------------
// Email validation helper
// ---------------------------------------------------------------------------

function isValidEmail(email: string): boolean {
  return /^[^\s@]+@[^\s@]+\.[^\s@]+$/.test(email)
}

// ---------------------------------------------------------------------------
// Recipient Initials
// ---------------------------------------------------------------------------

function getInitials(recipient: BulkEmailRecipientData): string {
  if (recipient.firstName && recipient.lastName) {
    return `${recipient.firstName[0]}${recipient.lastName[0]}`.toUpperCase()
  }
  if (recipient.firstName) return recipient.firstName[0].toUpperCase()
  return recipient.email[0].toUpperCase()
}

function getColorFromEmail(email: string): string {
  const colors = [
    'from-violet-500 to-purple-600',
    'from-blue-500 to-cyan-500',
    'from-emerald-500 to-teal-500',
    'from-amber-500 to-orange-500',
    'from-rose-500 to-pink-500',
    'from-indigo-500 to-blue-500',
  ]
  const hash = email.split('').reduce((acc, char) => acc + char.charCodeAt(0), 0)
  return colors[hash % colors.length]
}

// ---------------------------------------------------------------------------
// Component
// ---------------------------------------------------------------------------

export function BulkEmailDialog({
  open,
  onOpenChange,
  recipients,
  viewId,
  onSendComplete,
}: BulkEmailDialogProps) {
  const { isAdmin } = useAuth()

  // ---- State ----
  const [subjectTemplate, setSubjectTemplate] = useState('')
  const [bodyTemplate, setBodyTemplate] = useState('')
  const [recipientList, setRecipientList] = useState<BulkEmailRecipientData[]>([])
  const [manualEmail, setManualEmail] = useState('')
  const [pasteText, setPasteText] = useState('')
  const [showPreview, setShowPreview] = useState(false)
  const [previewIndex, setPreviewIndex] = useState(0)
  const [isSending, setIsSending] = useState(false)
  const [sendResult, setSendResult] = useState<BulkEmailCampaignDetail | null>(null)
  const [showConfirm, setShowConfirm] = useState(false)
  const [sendError, setSendError] = useState<string | null>(null)
  const [showAddRecipients, setShowAddRecipients] = useState(false)
  const [selectedServiceAccountId, setSelectedServiceAccountId] = useState<string | null>(null)

  const subjectRef = useRef<HTMLInputElement>(null)

  // ---- Quota ----
  const { data: settings } = useQuery({
    queryKey: ['bulk-email-quota'],
    queryFn: () => api.getBulkEmailQuota(),
    enabled: open,
  })

  // ---- Service Accounts ----
  const { data: serviceAccounts = [] } = useQuery({
    queryKey: ['my-service-accounts'],
    queryFn: () => api.listMyServiceAccounts(),
    enabled: open,
  })

  // Get selected service account details
  const selectedServiceAccount = serviceAccounts.find(
    (sa: EmailServiceAccount) => sa.id === selectedServiceAccountId
  )

  // ---- Reset state on open ----
  useEffect(() => {
    if (open) {
      setSubjectTemplate('')
      setBodyTemplate('')
      setRecipientList([...recipients])
      setManualEmail('')
      setPasteText('')
      setShowPreview(false)
      setPreviewIndex(0)
      setIsSending(false)
      setSendResult(null)
      setShowConfirm(false)
      setSendError(null)
      setShowAddRecipients(false)
      setSelectedServiceAccountId(null)
    }
  }, [open, recipients])

  // ---- Recipient helpers ----
  const addRecipients = useCallback((newEmails: BulkEmailRecipientData[]) => {
    setRecipientList((prev) => {
      const existingEmails = new Set(prev.map((r) => r.email.toLowerCase()))
      const unique = newEmails.filter(
        (r) => !existingEmails.has(r.email.toLowerCase()),
      )
      return [...prev, ...unique]
    })
  }, [])

  const handleAddManual = () => {
    const email = manualEmail.trim()
    if (!email || !isValidEmail(email)) return
    addRecipients([{ email }])
    setManualEmail('')
  }

  const handleAddPasted = () => {
    const emails = pasteText
      .split(/[,\n]+/)
      .map((e) => e.trim())
      .filter((e) => e && isValidEmail(e))
    if (emails.length === 0) return
    addRecipients(emails.map((email) => ({ email })))
    setPasteText('')
  }

  const handleRemoveRecipient = (index: number) => {
    setRecipientList((prev) => prev.filter((_, i) => i !== index))
  }

  // ---- Subject merge field insertion ----
  const handleInsertSubjectField = (fieldValue: string) => {
    const input = subjectRef.current
    if (input) {
      const start = input.selectionStart ?? subjectTemplate.length
      const end = input.selectionEnd ?? subjectTemplate.length
      const next =
        subjectTemplate.slice(0, start) + fieldValue + subjectTemplate.slice(end)
      setSubjectTemplate(next)
      requestAnimationFrame(() => {
        input.focus()
        const pos = start + fieldValue.length
        input.setSelectionRange(pos, pos)
      })
    } else {
      setSubjectTemplate((prev) => prev + fieldValue)
    }
  }

  // ---- Send flow ----
  const handleSend = async () => {
    setShowConfirm(false)
    setIsSending(true)
    setSendError(null)
    try {
      const result = await api.createBulkEmailCampaign({
        subjectTemplate,
        bodyTemplate,
        recipients: recipientList.map((r) => ({
          endUserId: r.id,
          email: r.email,
        })),
        viewId,
        serviceAccountId: selectedServiceAccountId || undefined,
      })
      setSendResult(result)
      onSendComplete(result)
    } catch (err) {
      setSendError(
        err instanceof Error ? err.message : 'Failed to send campaign',
      )
    } finally {
      setIsSending(false)
    }
  }

  // ---- Preview navigation ----
  const previewRecipient = recipientList[previewIndex] ?? null
  const clampedIndex = Math.min(previewIndex, Math.max(0, recipientList.length - 1))
  if (clampedIndex !== previewIndex && recipientList.length > 0) {
    setPreviewIndex(clampedIndex)
  }

  // ---- Derived ----
  const canSend =
    subjectTemplate.trim().length > 0 &&
    bodyTemplate.trim().length > 0 &&
    recipientList.length > 0

  const recipientDisplayName = (r: BulkEmailRecipientData) => {
    const name = [r.firstName, r.lastName].filter(Boolean).join(' ')
    return name || r.email
  }

  const quotaPercentage = settings
    ? Math.round((settings.dailySendCount / settings.dailySendLimit) * 100)
    : 0

  // ---- If sendResult exists, show BulkEmailStatusDialog ----
  // The campaign comes back from the async 202 with status "sending" and zero
  // counts; BulkEmailStatusDialog polls it to terminal status and renders live
  // progress. We keep the returned campaign here purely to seed the dialog with
  // its id; retries are handled inside the status dialog.
  if (sendResult) {
    return (
      <BulkEmailStatusDialog
        open={open}
        onOpenChange={onOpenChange}
        campaign={sendResult}
        canRetry={isAdmin}
        onRetry={(refreshed) => setSendResult(refreshed)}
      />
    )
  }

  // ---- Main dialog ----
  return (
    <TooltipProvider>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-w-4xl h-[85vh] max-h-[800px] overflow-hidden flex flex-col p-0 gap-0 bg-card/95 backdrop-blur-xl border-border/50">
          {/* ===================== Header ===================== */}
          <DialogHeader className="px-6 pt-6 pb-4 border-b border-border/50 flex-shrink-0">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-3">
                <div className="relative">
                  <div className="h-10 w-10 rounded-xl bg-gradient-to-br from-primary/20 to-primary/5 flex items-center justify-center border border-primary/20">
                    <Mail className="h-5 w-5 text-primary" />
                  </div>
                  <div className="absolute -bottom-0.5 -right-0.5 h-3 w-3 rounded-full bg-primary border-2 border-card animate-pulse" />
                </div>
                <div>
                  <DialogTitle className="text-xl font-display font-semibold tracking-tight">
                    Compose Campaign
                  </DialogTitle>
                  <p className="text-sm text-muted-foreground mt-0.5">
                    Personalized bulk email with merge fields
                  </p>
                </div>
              </div>

              {/* Quota indicator */}
              {settings && (
                <div className="flex items-center gap-3 text-sm">
                  <div className="flex items-center gap-2">
                    <div className="h-1.5 w-24 rounded-full bg-muted overflow-hidden">
                      <div
                        className={cn(
                          'h-full rounded-full transition-all duration-500',
                          quotaPercentage > 80
                            ? 'bg-amber-500'
                            : quotaPercentage > 95
                              ? 'bg-red-500'
                              : 'bg-primary',
                        )}
                        style={{ width: `${Math.min(quotaPercentage, 100)}%` }}
                      />
                    </div>
                    <span className="text-xs text-muted-foreground tabular-nums">
                      {settings.dailySendCount}/{settings.dailySendLimit}
                    </span>
                  </div>
                </div>
              )}
            </div>
          </DialogHeader>

          {/* ===================== Main Content ===================== */}
          <div className="flex-1 flex overflow-hidden">
            {/* Left: Recipient Sidebar */}
            <div className="w-72 border-r border-border/50 flex flex-col bg-muted/30">
              {/* Recipients header */}
              <div className="px-4 py-3 border-b border-border/50 flex items-center justify-between">
                <div className="flex items-center gap-2">
                  <Users className="h-4 w-4 text-muted-foreground" />
                  <span className="text-sm font-medium">Recipients</span>
                </div>
                <Badge
                  variant="secondary"
                  className={cn(
                    'tabular-nums text-xs transition-all duration-300',
                    recipientList.length > 0 && 'bg-primary/10 text-primary border-primary/20',
                  )}
                >
                  {recipientList.length}
                </Badge>
              </div>

              {/* Recipients list */}
              <ScrollArea className="flex-1">
                <div className="p-2 space-y-1">
                  {recipientList.length === 0 ? (
                    <div className="px-3 py-8 text-center">
                      <div className="h-12 w-12 rounded-full bg-muted mx-auto flex items-center justify-center mb-3">
                        <Users className="h-5 w-5 text-muted-foreground" />
                      </div>
                      <p className="text-sm text-muted-foreground">No recipients yet</p>
                      <p className="text-xs text-muted-foreground/70 mt-1">
                        Add recipients below
                      </p>
                    </div>
                  ) : (
                    recipientList.map((r, idx) => (
                      <div
                        key={`${r.email}-${idx}`}
                        className="group flex items-center gap-2.5 rounded-lg px-2.5 py-2 hover:bg-accent/50 transition-colors cursor-default"
                      >
                        {/* Avatar */}
                        <div
                          className={cn(
                            'h-8 w-8 rounded-full bg-gradient-to-br flex items-center justify-center text-xs font-medium text-white shrink-0 shadow-sm',
                            getColorFromEmail(r.email),
                          )}
                        >
                          {getInitials(r)}
                        </div>

                        {/* Info */}
                        <div className="flex-1 min-w-0">
                          <p className="text-sm font-medium truncate leading-tight">
                            {recipientDisplayName(r)}
                          </p>
                          {recipientDisplayName(r) !== r.email && (
                            <p className="text-xs text-muted-foreground truncate">
                              {r.email}
                            </p>
                          )}
                        </div>

                        {/* Status/Remove */}
                        <div className="flex items-center gap-1.5 shrink-0">
                          {!r.id && (
                            <Tooltip>
                              <TooltipTrigger asChild>
                                <div className="h-1.5 w-1.5 rounded-full bg-amber-500" />
                              </TooltipTrigger>
                              <TooltipContent side="left" className="text-xs">
                                No profile linked
                              </TooltipContent>
                            </Tooltip>
                          )}
                          <Button
                            type="button"
                            variant="ghost"
                            size="icon"
                            className="h-7 w-7 shrink-0 text-muted-foreground hover:text-destructive hover:bg-destructive/10"
                            onClick={(e) => {
                              e.stopPropagation()
                              handleRemoveRecipient(idx)
                            }}
                            aria-label="Remove recipient"
                          >
                            <X className="h-4 w-4" />
                          </Button>
                        </div>
                      </div>
                    ))
                  )}
                </div>
              </ScrollArea>

              {/* Add recipients section */}
              <div className="p-3 border-t border-border/50 space-y-2">
                <Button
                  type="button"
                  variant="outline"
                  size="sm"
                  onClick={() => setShowAddRecipients(!showAddRecipients)}
                  className={cn(
                    'w-full justify-between text-xs h-8 transition-all',
                    showAddRecipients && 'bg-accent',
                  )}
                >
                  <span className="flex items-center gap-1.5">
                    <Plus className="h-3 w-3" />
                    Add Recipients
                  </span>
                  <ChevronDown
                    className={cn(
                      'h-3 w-3 transition-transform duration-200',
                      showAddRecipients && 'rotate-180',
                    )}
                  />
                </Button>

                {showAddRecipients && (
                  <div className="space-y-2 pt-1 animate-in slide-in-from-top-2 duration-200">
                    {/* Single email */}
                    <div className="flex gap-1.5">
                      <Input
                        type="email"
                        placeholder="email@example.com"
                        value={manualEmail}
                        onChange={(e) => setManualEmail(e.target.value)}
                        onKeyDown={(e) => {
                          if (e.key === 'Enter') {
                            e.preventDefault()
                            handleAddManual()
                          }
                        }}
                        className="flex-1 h-8 text-xs"
                      />
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={handleAddManual}
                        disabled={!manualEmail.trim() || !isValidEmail(manualEmail.trim())}
                        className="h-8 px-2"
                      >
                        <Plus className="h-3 w-3" />
                      </Button>
                    </div>

                    {/* Paste multiple */}
                    <div className="space-y-1.5">
                      <Textarea
                        placeholder="Paste multiple emails..."
                        value={pasteText}
                        onChange={(e) => setPasteText(e.target.value)}
                        rows={2}
                        className="text-xs resize-none"
                      />
                      <Button
                        type="button"
                        variant="secondary"
                        size="sm"
                        onClick={handleAddPasted}
                        disabled={!pasteText.trim()}
                        className="w-full h-7 text-xs"
                      >
                        Add from Paste
                      </Button>
                    </div>
                  </div>
                )}
              </div>
            </div>

            {/* Right: Compose Area */}
            <div className="flex-1 flex flex-col overflow-hidden">
              {/* View toggle */}
              <div className="px-6 py-3 border-b border-border/50 flex items-center justify-between">
                <div className="flex items-center gap-1 p-0.5 rounded-lg bg-muted/50">
                  <button
                    type="button"
                    onClick={() => setShowPreview(false)}
                    className={cn(
                      'flex items-center gap-1.5 px-3 py-1.5 rounded-md text-sm font-medium transition-all duration-200',
                      !showPreview
                        ? 'bg-background text-foreground shadow-sm'
                        : 'text-muted-foreground hover:text-foreground',
                    )}
                  >
                    <Pencil className="h-3.5 w-3.5" />
                    Edit
                  </button>
                  <button
                    type="button"
                    onClick={() => setShowPreview(true)}
                    className={cn(
                      'flex items-center gap-1.5 px-3 py-1.5 rounded-md text-sm font-medium transition-all duration-200',
                      showPreview
                        ? 'bg-background text-foreground shadow-sm'
                        : 'text-muted-foreground hover:text-foreground',
                    )}
                  >
                    <Eye className="h-3.5 w-3.5" />
                    Preview
                  </button>
                </div>

                {/* Merge fields dropdown */}
                <DropdownMenu>
                  <DropdownMenuTrigger asChild>
                    <Button
                      type="button"
                      variant="outline"
                      size="sm"
                      className="gap-1.5 text-xs h-8"
                    >
                      <Sparkles className="h-3.5 w-3.5 text-primary" />
                      Insert Field
                      <ChevronDown className="h-3 w-3 opacity-50" />
                    </Button>
                  </DropdownMenuTrigger>
                  <DropdownMenuContent align="end" className="w-48">
                    <div className="px-2 py-1.5 text-xs font-medium text-muted-foreground">
                      Personalization
                    </div>
                    <DropdownMenuSeparator />
                    {MERGE_FIELDS.map((f) => (
                      <DropdownMenuItem
                        key={f.value}
                        onClick={() => handleInsertSubjectField(f.value)}
                        className="gap-2"
                      >
                        <f.icon className="h-3.5 w-3.5 text-muted-foreground" />
                        <span>{f.label}</span>
                        <span className="ml-auto text-[10px] font-mono text-muted-foreground">
                          {f.value}
                        </span>
                      </DropdownMenuItem>
                    ))}
                  </DropdownMenuContent>
                </DropdownMenu>
              </div>

              {/* Content area */}
              <ScrollArea className="flex-1">
                <div className="p-6 space-y-5">
                  {!showPreview ? (
                    <>
                      {/* Service Account Selector (if any are available) */}
                      {serviceAccounts.length > 0 && (
                        <div className="space-y-2">
                          <Label className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                            Send From
                          </Label>
                          <DropdownMenu>
                            <DropdownMenuTrigger asChild>
                              <Button
                                variant="outline"
                                className="w-full justify-between h-10 font-normal"
                              >
                                <div className="flex items-center gap-2">
                                  <Mail className="h-4 w-4 text-muted-foreground" />
                                  <span>
                                    {selectedServiceAccount
                                      ? selectedServiceAccount.email
                                      : 'My personal Gmail'}
                                  </span>
                                </div>
                                <ChevronDown className="h-4 w-4 opacity-50" />
                              </Button>
                            </DropdownMenuTrigger>
                            <DropdownMenuContent align="start" className="w-80">
                              <DropdownMenuItem
                                onClick={() => setSelectedServiceAccountId(null)}
                                className="gap-2"
                              >
                                <div className="h-8 w-8 rounded-full bg-gradient-to-br from-blue-500 to-cyan-500 flex items-center justify-center text-white text-xs font-medium">
                                  Me
                                </div>
                                <div className="flex-1 min-w-0">
                                  <p className="text-sm font-medium">My personal Gmail</p>
                                  <p className="text-xs text-muted-foreground truncate">
                                    Send as yourself
                                  </p>
                                </div>
                                {!selectedServiceAccountId && (
                                  <div className="h-2 w-2 rounded-full bg-primary" />
                                )}
                              </DropdownMenuItem>
                              <DropdownMenuSeparator />
                              <div className="px-2 py-1.5 text-xs font-medium text-muted-foreground">
                                Shared Accounts
                              </div>
                              {serviceAccounts.map((sa: EmailServiceAccount) => (
                                <DropdownMenuItem
                                  key={sa.id}
                                  onClick={() => setSelectedServiceAccountId(sa.id)}
                                  className="gap-2"
                                >
                                  <div className="h-8 w-8 rounded-full bg-gradient-to-br from-emerald-500 to-teal-500 flex items-center justify-center text-white text-xs font-medium">
                                    {sa.email.slice(0, 2).toUpperCase()}
                                  </div>
                                  <div className="flex-1 min-w-0">
                                    <p className="text-sm font-medium truncate">{sa.email}</p>
                                    <p className="text-xs text-muted-foreground">
                                      Shared service account
                                    </p>
                                  </div>
                                  {selectedServiceAccountId === sa.id && (
                                    <div className="h-2 w-2 rounded-full bg-primary" />
                                  )}
                                </DropdownMenuItem>
                              ))}
                            </DropdownMenuContent>
                          </DropdownMenu>
                        </div>
                      )}

                      {/* Subject Input */}
                      <div className="space-y-2">
                        <Label
                          htmlFor="subject-input"
                          className="text-xs font-medium text-muted-foreground uppercase tracking-wider"
                        >
                          Subject Line
                        </Label>
                        <Input
                          id="subject-input"
                          ref={subjectRef}
                          placeholder="Write a compelling subject..."
                          value={subjectTemplate}
                          onChange={(e) => setSubjectTemplate(e.target.value)}
                          className="text-lg font-medium h-12 bg-transparent border-0 border-b rounded-none px-0 focus-visible:ring-0 focus-visible:border-primary placeholder:text-muted-foreground/50"
                        />
                      </div>

                      {/* Body Editor */}
                      <div className="space-y-2">
                        <Label className="text-xs font-medium text-muted-foreground uppercase tracking-wider">
                          Message Body
                        </Label>
                        <TiptapEditor
                          content={bodyTemplate}
                          onChange={setBodyTemplate}
                          placeholder="Write your message..."
                          mergeFields={MERGE_FIELDS}
                        />
                      </div>
                    </>
                  ) : (
                    /* Preview Mode */
                    <div className="space-y-4">
                      {recipientList.length === 0 ? (
                        <div className="rounded-xl border-2 border-dashed border-border/50 p-12 text-center">
                          <div className="h-16 w-16 rounded-full bg-muted mx-auto flex items-center justify-center mb-4">
                            <Eye className="h-7 w-7 text-muted-foreground" />
                          </div>
                          <p className="text-muted-foreground">
                            Add recipients to preview personalized emails
                          </p>
                        </div>
                      ) : previewRecipient ? (
                        <div className="space-y-5">
                          {/* Preview navigation */}
                          <div className="flex items-center justify-between p-3 rounded-lg bg-muted/50 border border-border/50">
                            <div className="flex items-center gap-3">
                              <div
                                className={cn(
                                  'h-10 w-10 rounded-full bg-gradient-to-br flex items-center justify-center text-sm font-medium text-white',
                                  getColorFromEmail(previewRecipient.email),
                                )}
                              >
                                {getInitials(previewRecipient)}
                              </div>
                              <div>
                                <p className="font-medium">
                                  {recipientDisplayName(previewRecipient)}
                                </p>
                                <p className="text-xs text-muted-foreground">
                                  {previewRecipient.email}
                                </p>
                              </div>
                            </div>
                            <div className="flex items-center gap-1">
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-8 w-8 p-0"
                                disabled={previewIndex <= 0}
                                onClick={() => setPreviewIndex((i) => Math.max(0, i - 1))}
                              >
                                <ChevronLeft className="h-4 w-4" />
                              </Button>
                              <span className="tabular-nums text-sm text-muted-foreground min-w-[4rem] text-center">
                                {previewIndex + 1} of {recipientList.length}
                              </span>
                              <Button
                                type="button"
                                variant="ghost"
                                size="sm"
                                className="h-8 w-8 p-0"
                                disabled={previewIndex >= recipientList.length - 1}
                                onClick={() =>
                                  setPreviewIndex((i) =>
                                    Math.min(recipientList.length - 1, i + 1),
                                  )
                                }
                              >
                                <ChevronRight className="h-4 w-4" />
                              </Button>
                            </div>
                          </div>

                          {/* Email preview card */}
                          <div className="rounded-xl border border-border/50 overflow-hidden bg-background/50">
                            {/* Subject preview */}
                            <div className="px-5 py-4 border-b border-border/50">
                              <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider mb-1.5">
                                Subject
                              </p>
                              <p
                                className="text-lg font-medium"
                                dangerouslySetInnerHTML={{
                                  __html:
                                    highlightEmptyFields(
                                      renderPreview(subjectTemplate, previewRecipient),
                                    ) || '<span class="text-muted-foreground italic">No subject</span>',
                                }}
                              />
                            </div>

                            {/* Body preview */}
                            <div className="px-5 py-4">
                              <p className="text-xs font-medium text-muted-foreground uppercase tracking-wider mb-3">
                                Body
                              </p>
                              <div
                                className="prose prose-sm max-w-none"
                                dangerouslySetInnerHTML={{
                                  __html:
                                    highlightEmptyFields(
                                      renderPreview(bodyTemplate, previewRecipient),
                                    ) || '<span class="text-muted-foreground italic">No content</span>',
                                }}
                              />
                            </div>
                          </div>
                        </div>
                      ) : null}
                    </div>
                  )}

                  {/* Error message */}
                  {sendError && (
                    <div className="flex items-center gap-3 rounded-lg border border-red-500/30 bg-red-500/10 p-4 text-sm animate-in fade-in slide-in-from-bottom-2">
                      <AlertCircle className="h-5 w-5 shrink-0 text-red-500" />
                      <p className="text-red-400">{sendError}</p>
                    </div>
                  )}
                </div>
              </ScrollArea>

              {/* ===================== Footer ===================== */}
              <div className="px-6 py-4 border-t border-border/50 flex items-center justify-between gap-4 bg-muted/30">
                <div className="flex items-center gap-3 text-sm text-muted-foreground">
                  <div className="flex items-center gap-2">
                    <div className="flex -space-x-2">
                      {recipientList.slice(0, 3).map((r, i) => (
                        <div
                          key={i}
                          className={cn(
                            'h-6 w-6 rounded-full bg-gradient-to-br flex items-center justify-center text-[10px] font-medium text-white border-2 border-card',
                            getColorFromEmail(r.email),
                          )}
                        >
                          {getInitials(r)}
                        </div>
                      ))}
                      {recipientList.length > 3 && (
                        <div className="h-6 w-6 rounded-full bg-muted flex items-center justify-center text-[10px] font-medium border-2 border-card">
                          +{recipientList.length - 3}
                        </div>
                      )}
                    </div>
                    <span>
                      {recipientList.length} recipient{recipientList.length !== 1 ? 's' : ''}
                    </span>
                  </div>
                </div>

                <div className="flex items-center gap-2">
                  <Button
                    type="button"
                    variant="ghost"
                    onClick={() => onOpenChange(false)}
                    disabled={isSending}
                  >
                    Cancel
                  </Button>
                  <Button
                    type="button"
                    disabled={!canSend || isSending}
                    onClick={() => setShowConfirm(true)}
                    className="gap-2 min-w-[120px] bg-primary hover:bg-primary/90"
                  >
                    {isSending ? (
                      <>
                        <Loader2 className="h-4 w-4 animate-spin" />
                        Sending...
                      </>
                    ) : (
                      <>
                        <Send className="h-4 w-4" />
                        Send Campaign
                      </>
                    )}
                  </Button>
                </div>
              </div>
            </div>
          </div>
        </DialogContent>
      </Dialog>

      {/* ===================== Confirmation Alert ===================== */}
      <AlertDialog open={showConfirm} onOpenChange={setShowConfirm}>
        <AlertDialogContent className="max-w-md">
          <AlertDialogHeader>
            <div className="mx-auto h-14 w-14 rounded-full bg-primary/10 flex items-center justify-center mb-2">
              <Zap className="h-7 w-7 text-primary" />
            </div>
            <AlertDialogTitle className="text-center text-xl">
              Ready to Send?
            </AlertDialogTitle>
            <AlertDialogDescription className="text-center">
              This will send your campaign to{' '}
              <span className="font-semibold text-foreground">
                {recipientList.length}
              </span>{' '}
              recipient{recipientList.length !== 1 ? 's' : ''}. This action cannot be
              undone.
            </AlertDialogDescription>
          </AlertDialogHeader>

          {/* Preview summary */}
          <div className="my-4 p-4 rounded-lg bg-muted/50 border border-border/50 space-y-2">
            <div className="flex items-center justify-between text-sm">
              <span className="text-muted-foreground">Subject</span>
              <span className="font-medium truncate max-w-[200px]">
                {subjectTemplate || '—'}
              </span>
            </div>
            <div className="flex items-center justify-between text-sm">
              <span className="text-muted-foreground">Recipients</span>
              <span className="font-medium">{recipientList.length}</span>
            </div>
          </div>

          <AlertDialogFooter className="sm:space-x-2">
            <AlertDialogCancel className="flex-1">Cancel</AlertDialogCancel>
            <AlertDialogAction
              onClick={handleSend}
              className="flex-1 gap-2 bg-primary hover:bg-primary/90"
            >
              <Send className="h-4 w-4" />
              Send Now
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </TooltipProvider>
  )
}
