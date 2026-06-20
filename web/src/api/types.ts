import type React from "react"

export interface SurfaceContext {
  sourceType: string;
  recordId: string;
  title: string;
}

export interface ObjectSummary {
  name: string
  fieldCount: number
  directionCounts: Record<string, number>
}

export interface FieldMapping {
  id: string
  objectName: string
  sfFieldName: string
  localFieldName: string
  direction: SyncDirection
  description: string | null
  sfFieldType: string | null
  localFieldType: string | null
  isRequired: boolean
  isUpdateable: boolean
  createdAt: string
  updatedAt: string
}

export type SyncDirection = 'receive' | 'send' | 'bidirectional' | 'none'

export interface SyncCursor {
  objectName: string
  lastModifiedCursor: string
  lastSyncAt: string | null
  recordsSynced: number
  status: string
  errorMessage: string | null
}

export interface SyncStatus {
  cursors: SyncCursor[]
  recordCounts: Record<string, number>
}

export interface Stats {
  recordCounts: Record<string, number>
  totalRecords: number
}

export interface UpdateFieldRequest {
  direction?: SyncDirection
  description?: string
}

export interface Company {
  id: string
  sourceId: string
  name: string | null
  website: string | null
  description: string | null
  icpFireLabel: string | null
  icpIntentLabel: string | null
  icpEngagementLabel: string | null
  propensityType: string | null
  churn: boolean | null
  businessUseCases: string | null
  clusterPoolSizeCores: string | null
  cloudProviders: string | null
  observabilitySolutions: string | null
  architectureNotesProfileLink: string | null
  csComments: string | null
  csTop30: boolean | null
  syncCadence: string | null
  cseOwner: string | null
  region: string | null
  billingState: string | null
  implementationOwnerRole: string | null
  corpSlackChannels: string | null
  publicSlackChannels: string | null
  productsInProduction: string | null
  csaOwner: string | null
  csmOwner: string | null
  csmOwnerExternalId: string | null
  ownerEmail: string | null
  featuresUtilized: string | null
  successPlanUrl: string | null
  logoUsage: string | null
  referenceAssetsStatus: string | null
  assetNotes: string | null
  productionStatusNotes: string | null
  productionStatus: string | null
  lifecyclePhase: string | null
  territoryName: string | null
  accountRating: string | null
  legalNotes: string | null
  companyDomains: string | null
  territoryRegion: string | null
  geoAreaPuddle: string | null
  ownerName: string | null
  sfLastModified: string | null
  localLastModified: string | null
  createdAt: string
  updatedAt: string
  closedWonArr: number | null
  csmHealthScore: number | null
  csmRenewalNotes: string | null
  enhancedSupportPresent: boolean | null
  sfAccountType?: string | null
  customFields?: Record<string, unknown>
  aiExcluded: boolean | null
  aiExclusionRestrictions: string | null
}

export interface CompanyListItem {
  id: string
  sourceId: string
  name: string | null
  productionStatus: string | null
  lifecyclePhase: string | null
  hasLocalChanges: boolean
  closedWonArr: number | null
  sfAccountType?: string | null
}

export interface CompanyListResponse {
  companies: CompanyListItem[]
  total: number
  limit: number
  offset: number
}

export interface UpdateAssetRequest {
  productionStatus?: string
  productionMvpDate?: string
  productionFullScaleDate?: string
  customFields?: Record<string, unknown>
}

export interface UpdateCompanyRequest {
  cseOwner?: string
  csComments?: string
  syncCadence?: string
  productionStatus?: string
  productionStatusNotes?: string
  lifecyclePhase?: string
  csTop30?: boolean
  architectureNotesProfileLink?: string
  successPlanUrl?: string
  assetNotes?: string
  legalNotes?: string
  csmRenewalNotes?: string | null
  csmHealthScore?: number
  csmChurnExpected?: 'full' | 'partial' | null
  csmExpansionExpected?: boolean | null
  csmCommercialResponsibility?: 'cs' | 'sales' | null
  // Technical fields (bidirectional sync)
  cloudProviders?: string
  featuresUtilized?: string
  businessUseCases?: string
  observabilitySolutions?: string
  // AI exclusion fields (admin-only)
  aiExcluded?: boolean
  aiExclusionRestrictions?: string
}

// ============================================
// Architecture Documentation Types
// ============================================

export interface ArchitectureDoc {
  id: string
  companyId: string
  content: string
  updatedAt: string
  updatedBy?: {
    id: string
    name: string
  }
}

export interface UpdateArchitectureDocRequest {
  content: string
}

// ============================================
// Data Table Types (Views, Filters, Columns)
// ============================================

export type EntityType = 'companies' | 'end_users' | 'opportunities' | 'assets' | 'tasks'

export interface FilterCondition {
  id: string
  field: string
  operator: string
  value: unknown
}

export interface FilterGroup {
  id: string
  logic: 'AND' | 'OR'
  conditions: (FilterCondition | FilterGroup)[]
}

export function isFilterGroup(item: FilterCondition | FilterGroup): item is FilterGroup {
  return 'logic' in item && 'conditions' in item
}

export interface ColumnConfig {
  field: string
  width: number
  visible: boolean
}

export interface SortConfig {
  field: string
  direction: 'asc' | 'desc'
}

export interface ViewConfig {
  columns: ColumnConfig[]
  filters: FilterGroup
  sort: SortConfig[]
  pageSize: number
}

export interface View {
  id: string
  entityType: EntityType
  name: string
  description?: string
  isDefault: boolean
  config: ViewConfig
  categoryId?: string
  groupBy?: string
  icon?: string
  color?: string
  isPinned: boolean
  isPrivate: boolean
  createdAt: string
  updatedAt: string
}

export interface CreateViewRequest {
  entityType: EntityType
  name: string
  description?: string
  isDefault?: boolean
  config: ViewConfig
  categoryId?: string
  groupBy?: string
  icon?: string
  color?: string
  isPinned?: boolean
  isPrivate?: boolean
}

export interface UpdateViewRequest {
  name: string
  description?: string
  config: ViewConfig
  categoryId?: string
  groupBy?: string
  icon?: string
  color?: string
  isPinned?: boolean
  isPrivate?: boolean
}

export interface ViewCategory {
  id: string
  name: string
  icon?: string
  color?: string
  order: number
  entityType: EntityType
  createdAt: string
  updatedAt: string
}

export interface CreateViewCategoryRequest {
  name: string
  icon?: string
  color?: string
  order?: number
  entityType: EntityType
}

export interface UpdateViewCategoryRequest {
  name: string
  icon?: string
  color?: string
}

export interface QueryParams {
  columns?: string[]
  filters?: FilterGroup
  sort?: SortConfig[]
  limit?: number
  offset?: number
}

export interface QueryResult<T = Record<string, unknown>> {
  data: T[]
  total: number
}

export type FieldType = 'string' | 'number' | 'date' | 'boolean' | 'array' | 'uuid' | 'select' | 'multiselect'

export interface FieldMetadata {
  name: string
  label: string
  type: FieldType
  operators: string[]
  filterable: boolean
  sortable: boolean
  options?: string[] // For select type fields - predefined dropdown values
  isSpecial?: boolean // Indicates special filter that requires custom backend handling
}

export const OPERATOR_LABELS: Record<string, string> = {
  eq: 'equals',
  neq: 'does not equal',
  gt: 'greater than',
  gte: 'greater than or equal',
  lt: 'less than',
  lte: 'less than or equal',
  contains: 'contains',
  not_contains: 'does not contain',
  starts_with: 'starts with',
  ends_with: 'ends with',
  is_empty: 'is empty',
  is_not_empty: 'is not empty',
  any_of: 'includes any of',
  all_of: 'includes all of',
  none_of: 'includes none of',
}

export const ENTITY_LABELS: Record<EntityType, string> = {
  companies: 'Companies',
  end_users: 'Contacts',
  opportunities: 'Opportunities',
  assets: 'Assets',
  tasks: 'Tasks',
}

// ============================================
// Activity, Task, and Ticket Types
// ============================================

export type ActivityType =
  | 'call' | 'email' | 'meeting' | 'note' | 'slack' | 'ticket' | 'deploy'  // Legacy types
  | 'gmail_email' | 'gong_call' | 'zendesk_ticket' | 'zendesk_comment' | 'calendar_event' | 'activity_log' | 'github_issue'  // Backend source types

// Response from looking up a Gong call by external ID
export interface GongCallLookup {
  id: string
  companyId: string
  title: string
}

export interface Activity {
  id: string
  type: ActivityType
  sourceType?: string
  sourceRecordId?: string | null
  conversationKey?: string | null
  title: string
  description: string | null
  timestamp: string
  occurredAt: string
  lastActivityAt: string
  contactId: string | null
  contactName: string | null
  userId: string | null
  userName: string | null
  metadata: Record<string, unknown>
  pinned: boolean
  // Recurrence fields for calendar events
  isRecurring?: boolean
  recurrenceCadence?: string
  recurringEventId?: string
}

export type TaskStatus = '' | 'in_progress' | 'blocked' | 'complete'
export type TaskPriority = 'low' | 'medium' | 'high'

export interface Task {
  id: string
  title: string
  description: string | null
  dueDate: string | null
  status: TaskStatus
  priority: TaskPriority
  assigneeId: string | null
  assigneeName: string | null
  externalAssignee: string | null
  companyId: string
  contactId: string | null
  asanaGid?: string | null
  goalId: string | null
  tags?: string[]
  source?: string
  sourceId?: string | null
  createdAt: string
  updatedAt: string
}

export interface TaskComment {
  id: string
  asanaGid: string
  authorGid: string | null
  authorName: string | null
  text: string | null
  htmlText: string | null
  createdAt: string
}

export interface TaskDetail extends Task {
  comments: TaskComment[]
  accounts: TaskAccountInfo[]
}

export interface TaskAccountInfo {
  id: string
  name: string
}

export interface TaskListItem {
  id: string
  title: string
  description: string | null
  status: TaskStatus
  priority: TaskPriority
  dueDate: string | null
  assigneeId: string | null
  assigneeName: string | null
  externalAssignee: string | null
  tags: string[]
  source: string
  sourceId?: string | null
  asanaGid: string | null
  goalId: string | null
  companyId: string
  companyName: string | null
  companyHealthStatus: 'healthy' | 'needs_attention' | 'at_risk' | null
  accounts: TaskAccountInfo[]
  createdAt: string
  updatedAt: string
}

export type GoalStatus = 'on_track' | 'at_risk' | 'off_track' | 'complete'
export type EvidenceStrength = 'low' | 'medium' | 'high'
export type GoalPriority = 'low' | 'medium' | 'high'

export interface ActivityGoal {
  id: string
  title: string
  status: GoalStatus
  rationale?: string | null
  evidenceStrength?: EvidenceStrength
  createdByAgent?: string | null
  lastEditedByAgent?: string | null
}

export interface GoalActivity {
  id: string
  sourceType: string
  sourceRecordId?: string | null
  conversationKey?: string | null
  rationale?: string | null
  evidenceStrength?: EvidenceStrength
  title: string
  preview?: string | null
  activityDate: string
  activityTypeName?: string | null
  activityTypeIcon?: string | null
  activityTypeColor?: string | null
  createdByAgent?: string | null
  lastEditedByAgent?: string | null
}

export interface Goal {
  id: string
  companyId: string
  title: string
  description: string | null
  goalStatement?: string | null
  whyThisMatters?: string | null
  evidenceSummary?: string | null
  successIndicators?: string[]
  priority?: GoalPriority
  status: GoalStatus
  ownerUserId: string
  ownerName: string
  startDate: string | null
  targetDate: string | null
  sortOrder: number
  tasks: Task[]
  activities: GoalActivity[]
  createdByAgent?: string | null
  lastEditedByAgent?: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateGoalRequest {
  title: string
  description?: string
  goalStatement?: string
  whyThisMatters?: string
  evidenceSummary?: string
  successIndicators?: string[]
  priority?: GoalPriority
  status?: GoalStatus
  ownerUserId?: string
  startDate?: string
  targetDate?: string
  sortOrder?: number
}

export interface UpdateGoalRequest {
  title?: string
  description?: string | null
  goalStatement?: string | null
  whyThisMatters?: string | null
  evidenceSummary?: string | null
  successIndicators?: string[]
  priority?: GoalPriority
  status?: GoalStatus
  ownerUserId?: string
  startDate?: string | null
  targetDate?: string | null
  sortOrder?: number
}

export interface ActiveUser {
  id: string
  email: string
  name: string
}

export interface TaskListStats {
  overdue: number
  dueToday: number
  open: number
}

export interface TaskListResponse {
  tasks: TaskListItem[]
  stats: TaskListStats
  total: number
}

export type TaskStatusFilter = 'all' | 'open' | 'in_progress' | 'blocked' | 'complete' | 'overdue'
export type TaskViewMode = 'flat' | 'time' | 'account'

export interface TaskListParams {
  status?: TaskStatusFilter
  priority?: TaskPriority | 'all'
  accounts?: string[]
  assignee?: string
  company?: string
  q?: string
  limit?: number
  offset?: number
}

export interface TaskFilterAssignee {
  id: string
  name: string
  email: string
}

export interface TaskFilterCompany {
  id: string
  name: string
}

export interface TasksFilterOptionsResponse {
  assignees: TaskFilterAssignee[]
  companies: TaskFilterCompany[]
}

export interface GithubIssue {
  id: string
  asanaGid: string
  title: string
  description: string | null
  completed: boolean
  completedAt: string | null
  dueDate: string | null
  assigneeName: string | null
  companyId: string | null
  companyName: string | null
  tags: string[]
  customFields: Record<string, CustomFieldValue>
  asanaCreatedAt: string | null
  asanaModifiedAt: string | null
  createdAt: string
  updatedAt: string
}

export interface GithubIssueComment {
  id: string
  text: string
  htmlText?: string
  authorName: string
  createdAt: string
}

export interface CustomFieldValue {
  gid: string
  name: string
  type: string
  value: unknown
  display_value?: string
}

export type TicketSeverity = 'low' | 'medium' | 'high' | 'critical'
export type TicketStatus = 'open' | 'in_progress' | 'waiting' | 'resolved' | 'closed'

export interface Ticket {
  id: string
  subject: string
  description: string | null
  status: TicketStatus
  severity: TicketSeverity
  companyId: string
  contactId: string | null
  contactName: string | null
  assigneeId: string | null
  assigneeName: string | null
  createdAt: string
  updatedAt: string
  resolvedAt: string | null
}

// Zendesk ticket from API
export interface ZendeskTicket {
  id: string
  ticketId: string
  subject: string
  description: string | null
  status: string  // new, open, pending, hold, solved, closed
  priority: string | null  // low, normal, high, urgent
  requesterEmail: string | null
  requesterName: string | null
  assigneeName: string | null
  organizationName: string | null
  url: string | null
  tags: string[]
  createdAt: string
  updatedAt: string
}

export interface Contact {
  id: string
  sourceId: string
  firstName: string | null
  lastName: string | null
  email: string | null
  title: string | null
  phone: string | null
  companyId: string
  companyName: string | null
  role: string | null
  isPrimary: boolean
  createdAt: string
  updatedAt: string
}

export interface ContactWithActivity {
  id: string
  firstName: string | null
  lastName: string | null
  email: string | null
  phone: string | null
  title: string | null
  companyId: string
  role: string | null
  isPrimary: boolean
  gongCallCount: number
  emailCount: number
  calendarEventCount: number
  zendeskTicketCount: number
  totalActivityCount: number
  leadStatus: string | null
  disposition: string | null
  glooEdgeSupportContact: boolean
  glooMeshSupportContact: boolean
  fipsSupportContact: boolean
  agentgatewaySupportContact: boolean
  kagentSupportContact: boolean
  agentregistrySupportContact: boolean
}

export interface ContactWithActivityResponse {
  data: ContactWithActivity[]
  total: number
}

export interface ContactDetail {
  id: string
  firstName: string | null
  lastName: string | null
  email: string | null
  phone: string | null
  title: string | null
  company: {
    id: string
    name: string | null
  } | null
  createdAt: string
  updatedAt: string
}

export interface ContactActivitiesResponse {
  activities: Activity[]
  total: number
}

export interface CreateContactRequest {
  firstName?: string
  lastName: string
  email: string
  title?: string
  leadSource: string
  glooMeshSupportContact?: boolean
  glooEdgeSupportContact?: boolean
  fipsSupportContact?: boolean
  agentgatewaySupportContact?: boolean
  kagentSupportContact?: boolean
  agentregistrySupportContact?: boolean
}

export interface UpdateSupportContactsRequest {
  glooMeshSupportContact?: boolean
  glooEdgeSupportContact?: boolean
  fipsSupportContact?: boolean
  agentgatewaySupportContact?: boolean
  kagentSupportContact?: boolean
  agentregistrySupportContact?: boolean
}

export interface UpdateContactRequest {
  firstName?: string
  lastName?: string
  email?: string
  title?: string
  phone?: string
}

export interface LeadSourceOption {
  label: string
  value: string
}

export interface LeadSourceOptionsResponse {
  options: LeadSourceOption[]
}

export interface Product {
  id: string
  name: string
  status: 'trial' | 'active' | 'expired' | 'cancelled'
  companyId: string
  environment: string | null
  version: string | null
  deployedAt: string | null
  expiresAt: string | null
  createdAt: string
  updatedAt: string
}

// ============================================
// Google Workspace Integration Types
// ============================================

export interface GoogleIntegration {
  id: string
  connectedEmail: string
  isActive: boolean
  lastGmailSyncAt: string | null
  lastCalendarSyncAt: string | null
  createdAt: string
}

export interface GoogleAuthUrlResponse {
  auth_url: string
}

export interface GoogleConnectRequest {
  code: string
}

export interface GoogleConnectResponse {
  integration_id: string
  connected_email: string
  message: string
}

// Zendesk ticket attachment metadata
export interface ZendeskAttachment {
  id: string
  fileName: string
  contentType: string
  sizeBytes: number
}

// Zendesk ticket comment from API
export interface ZendeskComment {
  id: string
  commentId: string
  authorId: string | null
  authorName: string | null
  authorEmail: string | null
  body: string | null
  htmlBody: string | null
  isPublic: boolean
  createdAt: string
  attachments?: ZendeskAttachment[]
}

// ============================================
// Audit Log Types
// ============================================

export type AuditAction = 'login' | 'logout' | 'create' | 'update' | 'delete' | 'connect' | 'disconnect' | 'reset' | 'duplicate' | 'set_default'
export type AuditResourceType = 'auth' | 'company' | 'task' | 'view' | 'field' | 'integration' | 'sync' | 'activity_type' | 'activity_log'

export interface AuditLog {
  id: string
  userEmail: string
  userName?: string
  action: AuditAction
  resourceType: AuditResourceType
  resourceId?: string
  resourceName?: string
  details?: Record<string, unknown>
  ipAddress?: string
  userAgent?: string
  createdAt: string
}

export interface AuditLogListResponse {
  logs: AuditLog[]
  total: number
  limit: number
  offset: number
}

export interface AuditLogFilters {
  user?: string
  action?: AuditAction
  resource_type?: AuditResourceType
  start_date?: string
  end_date?: string
  limit?: number
  offset?: number
}

export const AUDIT_ACTION_LABELS: Record<AuditAction, string> = {
  login: 'Login',
  logout: 'Logout',
  create: 'Create',
  update: 'Update',
  delete: 'Delete',
  connect: 'Connect',
  disconnect: 'Disconnect',
  reset: 'Reset',
  duplicate: 'Duplicate',
  set_default: 'Set Default',
}

export const AUDIT_RESOURCE_LABELS: Record<AuditResourceType, string> = {
  auth: 'Authentication',
  company: 'Company',
  task: 'Task',
  view: 'View',
  field: 'Field',
  integration: 'Integration',
  sync: 'Sync',
  activity_type: 'Activity Type',
  activity_log: 'Activity Log',
}

// ============================================
// Global Search Types
// ============================================

export type SearchResultType = 'company' | 'contact' | 'opportunity'

export interface SearchResult {
  id: string
  name: string
  type: SearchResultType
  subtitle?: string
  companyName?: string
  companyId?: string
  sfAccountType?: string | null
}

export interface InteractionResult {
  id: string
  interactionId: string
  companyId: string
  companyName: string
  sourceType: string
  title: string
  preview: string
  occurredAt: string
  score: number
}

export interface SearchResults {
  companies: SearchResult[]
  contacts: SearchResult[]
  opportunities: SearchResult[]
  interactions?: InteractionResult[]
}

export interface GlobalSearchResponse {
  query: string
  results: SearchResults
  totalCount: number
  searchMode?: string
}

// ============================================
// Renewal Types
// ============================================

export interface Renewal {
  id: string
  name: string
  arr: number
  termEndDate: string
}

export interface CompanyRenewalsResponse {
  products: string[]
  renewals: Renewal[]
  nextRenewalDate: string | null
}

// ============================================
// Activity Types and Activity Logs
// ============================================

export type CustomFieldType = 'text' | 'date' | 'dropdown' | 'checkbox'

export interface CustomFieldDefinition {
  id: string
  name: string
  type: CustomFieldType
  options?: string[]  // For dropdown fields
  required: boolean
}

export interface ActivityTypeConfig {
  id: string
  name: string
  description: string | null
  defaultContent: string | null
  customFields: CustomFieldDefinition[]
  icon: string
  color: string
  isActive: boolean
  systemType?: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateActivityTypeRequest {
  name: string
  description?: string
  defaultContent?: string
  customFields?: CustomFieldDefinition[]
  icon?: string
  color?: string
}

export interface UpdateActivityTypeRequest {
  name: string
  description?: string
  defaultContent?: string
  customFields?: CustomFieldDefinition[]
  icon?: string
  color?: string
}

export interface AttendeeUser {
  id: string
  name: string | null
  email: string
}

export interface AttendeeContact {
  id: string
  firstName: string | null
  lastName: string | null
  email: string | null
  title: string | null
}

export interface ActivityLogTranscriptSentence {
  start?: number
  end?: number
  text: string
}

export interface ActivityLogTranscriptSegment {
  speakerId?: string | null
  speakerName?: string | null
  speakerLabel?: string | null
  speakerRole?: string | null
  topic?: string | null
  sentences: ActivityLogTranscriptSentence[]
}

export interface ActivityLogTranscriptActionItem {
  snippet?: string | null
  description?: string | null
  text?: string | null
  assignee?: string | null
  priority?: string | null
  dueDate?: string | null
  speakerId?: string | null
}

export interface ActivityLogTranscriptOutlineItem {
  section: string
  startTime?: number
  duration?: number
}

export interface ActivityLogTranscriptData {
  processingState?: string | null
  shortSummary: string | null
  detailedSummary: string | null
  highlights: string[]
  actionItems: ActivityLogTranscriptActionItem[]
  callOutline: ActivityLogTranscriptOutlineItem[]
  parsedTranscript: ActivityLogTranscriptSegment[]
  lastError?: string | null
  lastProcessedAt?: string | null
}

export interface ActivityLog {
  id: string
  companyId: string
  activityTypeId: string | null
  activityTypeName: string | null
  activityTypeIcon: string | null
  activityTypeColor: string | null
  systemType?: string | null
  subject: string | null
  content: string | null
  activityDate: string
  customFieldValues: Record<string, unknown>
  transcript?: ActivityLogTranscriptData
  createdByUserId: string | null
  createdByName: string | null
  createdByEmail: string | null
  internalAttendees: AttendeeUser[]
  externalAttendees: AttendeeContact[]
  goals: ActivityGoal[]
  createdAt: string
  updatedAt: string
}

export interface GoalActivityLinksResponse {
  goals: ActivityGoal[]
}

export interface GoalActivityLinkTarget {
  sourceType: string
  sourceRecordId?: string
  conversationKey?: string
}

export interface GoalAttributionRequest {
  goalId: string
  rationale?: string | null
  evidenceStrength?: EvidenceStrength
}

export interface ReplaceGoalActivityLinksRequest extends GoalActivityLinkTarget {
  goalIds?: string[]
  goalAttributions?: GoalAttributionRequest[]
}

export interface CreateActivityLogRequest {
  activityTypeId?: string
  subject?: string
  content?: string
  activityDate?: string
  customFieldValues?: Record<string, unknown>
  internalAttendees?: string[]
  externalAttendees?: string[]
  goalIds?: string[]
}

export interface UpdateActivityLogRequest {
  subject?: string
  content?: string
  activityDate?: string
  customFieldValues?: Record<string, unknown>
  internalAttendees?: string[]
  externalAttendees?: string[]
  goalIds?: string[]
}

export interface ActivityLogListResponse {
  logs: ActivityLog[]
  total: number
  limit: number
  offset: number
}

// ============================================
// CSM Dashboard Types
// ============================================

export interface PortfolioSummary {
  totalAccounts: number
  totalArr: number
  atRiskCount: number
  atRiskArr: number
  needsAttentionCount: number
  needsAttentionArr: number
  healthyCount: number
  healthyArr: number
}

export interface ActionTask {
  id: string
  title: string
  dueDate: string | null
  priority: string
  companyId: string
  companyName: string
}

export interface ActionTicket {
  id: string
  ticketId: string
  subject: string
  priority: string
  createdAt: string | null
  companyId: string
  companyName: string
}

export interface ChurnAccount {
  id: string
  name: string
  arr: number
}

export interface ActionMeeting {
  id: string
  title: string
  startTime: string
  endTime: string
  companyId: string
  companyName: string
}

export interface CriticalItems {
  overdueTasks: ActionTask[]
  criticalTickets: ActionTicket[]
  churnFlaggedAccounts: ChurnAccount[]
}

export interface ThisWeekItems {
  tasksDue: ActionTask[]
  renewalsInWindow: number
}

export interface UpcomingItems {
  scheduledMeetings: ActionMeeting[]
}

export interface ActionItems {
  critical: CriticalItems
  thisWeek: ThisWeekItems
  upcoming: UpcomingItems
}

export type HealthStatus = 'at_risk' | 'needs_attention' | 'healthy'

export interface DashboardAtRiskAccount {
  id: string
  name: string
  arr: number
  lastTouch: string | null
  nextRenewal: string | null
  criticalTicketCount: number
  overdueTaskCount: number
  productionStatus: string | null
  churn: boolean
  healthStatus: HealthStatus
  riskSignals: string[]
  csmHealthScore?: number
  avgSentiment?: number
  // Severity and affect from recent interactions
  maxSeverityScore?: number
  maxSeverityLabel?: string | null
  maxAffectStrength?: number
  maxAffectLabel?: string | null
}

export interface RenewalMetric {
  count: number
  arr: number
}

export interface HealthBreakdown {
  healthy: RenewalMetric
  atRisk: RenewalMetric
  needsAttention: RenewalMetric
}

export interface RenewalPeriod {
  accountCount: number
  totalArr: number
  healthBreakdown: HealthBreakdown
}

export interface RenewalsPipeline {
  next30Days: RenewalPeriod
  next60Days: RenewalPeriod
  next90Days: RenewalPeriod
  next120Days: RenewalPeriod
}

export interface HealthMismatch {
  id: string
  name: string
  arr: number
  csmStatus: string
  sentimentStatus: string
  csmHealthScore: number | null
  avgSentiment: number
  nextRenewal: string | null
}

/**
 * Parameters for getCsmDashboard API call.
 * All parameters are optional - omitting them returns unfiltered data.
 */
export interface GetCsmDashboardParams {
  /** Optional saved view ID to filter dashboard data by cohort */
  viewId?: string
  /** Optional preset number of days (e.g., 7, 30, 60, 90, 120) */
  days?: number
  /** Optional custom range start (YYYY-MM-DD) */
  start?: string
  /** Optional custom range end (YYYY-MM-DD) */
  end?: string
}

export interface CSMDashboardResponse {
  portfolioSummary: PortfolioSummary
  actionItems: ActionItems
  atRiskAccounts: DashboardAtRiskAccount[]
  renewalsPipeline: RenewalsPipeline
  sentimentRenewalsPipeline: RenewalsPipeline
  healthMismatches: HealthMismatch[]
  allMismatches?: HealthMismatch[] // All mismatches including non-renewal accounts
}

// ============================================
// Saved Filter Types (aliases for View types)
// ============================================

// SavedFilter is now an alias for View - both represent saved views in the database
export type SavedFilter = View

// FilterCategory is now an alias for ViewCategory
export type FilterCategory = ViewCategory

// ============================================
// AI Chat Types
// ============================================

export interface AIChatCompanyContext {
  id: string
  name: string | null
  closedWonArr: number | null
  productionStatus: string | null
  lifecyclePhase: string | null
  csmOwner: string | null
  ownerName: string | null
  ownerEmail: string | null
  cseOwner: string | null
  csaOwner: string | null
  region: string | null
  territoryRegion: string | null
  productsInProduction: string | null
  featuresUtilized: string | null
  cloudProviders: string | null
  businessUseCases: string | null
  syncCadence: string | null
  csTop30: boolean | null
  accountRating: string | null
  icpFireLabel: string | null
  propensityType: string | null
  churn: boolean | null
}

export interface AIChatRequest {
  message: string
  companyId?: string
  companyContext?: AIChatCompanyContext
  sourceTypes?: string[]
  scope?: 'docs' | 'accounts' | 'all' // Chat scope: docs (documentation), accounts (company data), all (combined)
  context_id?: string // A2A session ID for multi-turn conversations
}

/**
 * Citation to a documentation source for docs-scoped chat.
 * Returned when scope='docs' in AI chat requests.
 */
export interface DocCitation {
  doc_slug: string
  doc_title: string
  heading: string
  heading_anchor: string
  section_path: string
}

/**
 * Structured error response for API errors.
 * Used for graceful degradation when AI services are unavailable.
 * AI unavailability returns { error: string, code: "AI_UNAVAILABLE" }
 */
export interface APIErrorResponse {
  error: string
  code?: string
}

export interface AIChatSource {
  companyId: string
  companyName: string
  sourceType: string
  sourceRecordId: string
  occurredAt: string
  title?: string
  content: string
}

export interface AIChatResponse {
  message: string
  sources: AIChatSource[]
  doc_citations?: DocCitation[] // Documentation citations when scope='docs'
  promptTokens: number
  totalTokens: number
}

export interface AISourceResponse {
  id: string
  type: string  // 'call', 'email', 'meeting', 'ticket', 'note'
  title: string
  description?: string
  timestamp: string
  contactName?: string
  userName?: string
  metadata: Record<string, unknown>
}

// Opportunity Line Items
export interface OpportunityLineItem {
  id: string
  sourceId: string
  opportunityId?: string
  opportunitySourceId?: string
  productSourceId?: string
  productCode?: string
  productName?: string
  quantity?: number
  unitPrice?: number
  totalPrice?: number
  listPrice?: number
  description?: string
  serviceDate?: string
  sortOrder?: number
  // Custom fields
  salesType?: string
  arrAmount?: number
  endDate?: string
  churnDate?: string
  useStartDate?: string
  useEndDate?: string
  familyName?: string
  activeArr?: number
  licenseType?: string
  environment?: string
  isWon?: boolean
  isServices?: boolean
  specialProduct?: boolean
  nonProd?: boolean
  contractYear?: number
  offeredDiscount?: number
}

// Admin User Management
export interface AdminUser {
  id: string
  email: string
  name?: string
  role: 'admin' | 'user' | 'pending'
  isActive: boolean
  createdAt: string
  lastLogin?: string
}

// API Key Management
export interface APIKey {
  id: string
  name: string
  role: 'admin' | 'user'
  key?: string // Only returned on creation or when viewing
  creatorId: string
  creatorEmail: string
  creatorName?: string
  expiresAt?: string
  createdAt: string
  lastUsedAt?: string
}

export interface APIKeyListResponse {
  keys: APIKey[]
  total: number
  limit?: number
  offset?: number
}

export interface CreateAPIKeyRequest {
  name: string
  role: 'admin' | 'user'
  expiresAt?: string // ISO 8601 timestamp
}

// Admin Field Mapping
export interface AdminFieldMapping {
  id: string
  customerId: string | null
  objectName: string
  sfFieldName: string
  localFieldName: string
  direction: SyncDirection
  description: string | null
  sfFieldType: string | null
  localFieldType: string | null
  isCustom: boolean
  isSearchable: boolean
  indexStatus: 'pending' | 'creating' | 'ready' | 'error' | 'dropping'
  indexName: string | null
  lastIndexError: string | null
  createdAt: string
  updatedAt: string
}

export interface CreateFieldMappingRequest {
  objectName: string
  sfFieldName: string
  localFieldName: string
  direction: SyncDirection
  description?: string
  sfFieldType?: string
  isSearchable?: boolean
}

export interface UpdateFieldMappingRequest {
  direction?: SyncDirection
  description?: string
  isSearchable?: boolean
}

export interface SalesforceField {
  name: string
  label: string
  type: string
  isCustom: boolean
  isUpdateable: boolean
}

// ============================================
// Sentiment Analysis Types
// ============================================

export interface SentimentBucket {
  bucket: string
  avg_account_sentiment: number
  avg_support_sentiment: number
  neg_rate: number
  pos_rate: number
  neu_rate: number
  volatility: number
  min_sentiment: number
  account_interaction_count: number
  support_interaction_count: number
  confidence: 'low' | 'medium' | 'high'
}

export interface SentimentDriver {
  interaction_id: string
  source_record_id?: string
  occurred_at: string
  source_type: string
  interaction_score: number
  quote?: string
  quote_start?: number
  quote_end?: number
  chunk_id: number
  start_ms?: number
  end_ms?: number
  metadata?: Record<string, unknown>
  // V4 sentiment fields
  severity_score?: number
  severity_label?: string
  affect_strength?: number
  affect_label?: string
  // Zendesk-specific context
  ticket_subject?: string
  comment_snippet?: string
  zendesk_ticket_id?: string
  // Company info for portfolio-wide interactions
  company_id?: string
  company_name?: string
}

export interface ChurnRiskInteraction {
  interaction_id: string
  occurred_at: string
  source_type: string
  source_record_id?: string
  chunk_id: number
  quote?: string
  start_ms?: number
  end_ms?: number
  metadata?: Record<string, unknown>
  // Churn risk fields
  churn_risk_score: number
  churn_risk_label: string
  churn_risk_confidence: number
  churn_signals: string[]
  competitors_mentioned: string[]
  churn_evidence_quote?: string
  // Company info
  company_id: string
  company_name: string
}

export interface ChurnRiskInteractionsResponse {
  interactions: ChurnRiskInteraction[]
}

export interface SentimentCoverage {
  total_interactions: number
  with_sentiment: number
  missing_sentiment: number
  sources_present: string[]
}

export interface ContactAtRisk {
  contact_email: string
  contact_name: string
  negative_count: number
  last_negative_at: string
  sources: string[]
  interaction_ids: string[]
}

export interface SeverityCounts {
  critical: number
  high: number
  moderate: number
  low: number
}

export interface AffectCounts {
  intense: number
  moderate: number
  calm: number
}

export interface SentimentSummary {
  max_severity_score: number
  max_severity_label: string
  max_affect_strength: number
  max_affect_label: string
  sentiment_min: number
  sentiment_p10: number
  negative_interaction_count: number
  total_interaction_count: number
  is_high_impact: boolean
  severity_distribution: SeverityCounts
  affect_distribution: AffectCounts
}

export interface SentimentTrendResponse {
  timeseries: SentimentBucket[]
  drivers?: SentimentDriver[]
  coverage: SentimentCoverage
  slope_per_week: number
  contacts_at_risk?: ContactAtRisk[]
  summary?: SentimentSummary
}

// Ticket-level aggregated sentiment (V4)
export interface TicketSentiment {
  customer_comment_count: number
  customer_sentiment_avg: number
  customer_sentiment_min: number
  customer_sentiment_p10: number
  max_severity_score: number
  max_severity_label?: string
  max_affect_strength: number
  max_affect_label?: string
  negative_comment_count: number
  high_severity_count: number
}

// ============================================
// Sentiment Reporting Types
// ============================================

export type SegmentType = "tier" | "region" | "csm_owner"

export const SEGMENT_TYPE_LABELS: Record<SegmentType, string> = {
  tier: "Account Tier",
  region: "Region",
  csm_owner: "CSM Owner",
}

export const SEGMENT_TYPE_VALUES: SegmentType[] = ["tier", "region", "csm_owner"]

export type RiskCategory = "critical" | "at_risk" | "healthy" | "neutral"

export const RISK_CATEGORY_LABELS: Record<RiskCategory, string> = {
  critical: "Critical",
  at_risk: "At Risk",
  healthy: "Healthy",
  neutral: "Neutral",
}

export const RISK_CATEGORY_VALUES: RiskCategory[] = ["critical", "at_risk", "healthy", "neutral"]

export const RISK_CATEGORY_COLORS: Record<RiskCategory, string> = {
  critical: "#f43f5e",
  at_risk: "#fb923c",
  healthy: "#10b981",
  neutral: "#94a3b8",
}

export type TrendCategory = "improving" | "declining" | "stable"

export const TREND_CATEGORY_LABELS: Record<TrendCategory, string> = {
  improving: "Improving",
  declining: "Declining",
  stable: "Stable",
}

export const TREND_CATEGORY_VALUES: TrendCategory[] = ["improving", "declining", "stable"]

export const TREND_CATEGORY_ICONS: Record<TrendCategory, string> = {
  improving: "📈",
  declining: "📉",
  stable: "➡️",
}

export interface PortfolioTrendBucket {
  bucket: string
  avg_account_sentiment: number
  avg_support_sentiment: number
  account_interaction_count: number
  support_interaction_count: number
}

export interface SentimentDistribution {
  critical_count: number
  at_risk_count: number
  healthy_count: number
  neutral_count: number
  total_count: number
}

export interface SeverityDistribution {
  critical_count: number
  high_count: number
  medium_count: number
  low_count: number
  total_count: number
}

export interface HighImpactAccount {
  company_id: string
  company_name: string
  tier: string | null
  max_severity_score: number
  max_affect_strength: number
}

export interface TopRiskAccount {
  company_id: string
  company_name: string
  tier: string | null
  avg_account_sentiment: number
  avg_support_sentiment: number
  account_slope_per_week: number
  risk_score: number
}

export interface SegmentSentiment {
  segment_type: SegmentType
  segment_value: string
  avg_account_sentiment: number
  avg_support_sentiment: number
  volatility: number
  account_count: number
}

export interface PortfolioSentimentResponse {
  aggregate_trend: PortfolioTrendBucket[]
  distribution: SentimentDistribution
  top_risk_accounts: TopRiskAccount[]
  by_segment: SegmentSentiment[]
  severity_distribution: SeverityDistribution
  high_impact_accounts: HighImpactAccount[]
  high_impact_count: number
}

export interface AccountSentimentRow {
  company_id: string
  name: string
  tier: string | null
  csm_owner: string | null
  total_arr: number
  avg_account_sentiment: number
  avg_support_sentiment: number
  account_slope_per_week: number
  volatility: number
  neg_interactions: number
  last_activity: string
  primary_negative_source: string | null
  sparkline_data: number[]
  max_severity_score: number
  max_severity_label: string
  max_affect_strength: number
  max_affect_label: string
  sentiment_min: number
  high_severity_count: number
  is_high_impact: boolean
}

export interface AccountsSentimentResponse {
  accounts: AccountSentimentRow[]
  total_count: number
  page: number
  page_size: number
}

export interface NegativeInteractionsResponse {
  interactions: SentimentDriver[]
}

// ============================================
// Activity Widget Types
// ============================================

export type SortBy = "updated" | "created" | "relevant" | "contact"

export type SearchMode = "hybrid" | "exact" | "semantic"

export const SEARCH_MODE_LABELS: Record<SearchMode, string> = {
  hybrid: "Smart",
  exact: "Exact",
  semantic: "Semantic",
}

export const SEARCH_MODE_DESCRIPTIONS: Record<SearchMode, string> = {
  hybrid: "Combines keyword matching with conceptual similarity",
  exact: "Only matches exact keywords in the text",
  semantic: "Finds conceptually related content",
}

export type DatePreset =
  | "all"
  | "today"
  | "this-week"
  | "this-month"
  | "last-30-days"
  | "last-90-days"
  | "custom"

export interface ActivityFilters {
  types: ActivityType[]
  contactIds: string[]
  userIds: string[]
  datePreset: DatePreset
  dateFrom?: string // ISO datetime
  dateTo?: string // ISO datetime
  search?: string // Search query
  searchMode?: SearchMode // Search mode: hybrid (default), exact, semantic
}

export interface ActivitiesResponse {
  activities: ExtendedActivity[]
  nextCursor: string | null
  totalCount: number
  hasMore: boolean
}

export interface ExtendedActivity extends Activity {
  isPinned?: boolean
  isLogged?: boolean
  logData?: ActivityLog
  modalRef?: { kind: string; id: string }
}

export interface ActivityColor {
  bg: string
  text: string
  border?: string
  icon: React.ComponentType<{ className?: string }>
}

// LocalStorage keys
export const ACTIVITY_WIDGET_KEYS = {
  DEFAULT_SORT: "activityWidget.v1.defaultSort",
  SAVED_PRESETS: "activityWidget.v1.savedPresets",
} as const

// ============================================
// Documentation Types
// ============================================

export interface DocTocEntry {
  level: 2 | 3  // Only H2 and H3 headings are included in TOC
  text: string
  anchor: string
}

export interface DocDetail {
  slug: string
  title: string
  category: string
  description: string | null
  content: string
  toc: DocTocEntry[]
  order: number
}

// ============================================
// Documentation Navigation
// ============================================

export interface DocsNavArticle {
  slug: string
  title: string
  category: string
  order: number
  description: string
}

export interface DocsNavResponse {
  onboarding: DocsNavArticle[]
  features: DocsNavArticle[]
  admin: DocsNavArticle[]
}

// ============================================
// Documentation Search
// ============================================

export interface DocsSearchResult {
  doc_slug: string
  doc_title: string
  heading: string | null
  heading_anchor: string
  snippet: string
  score: number // cosine distance, lower = more similar
}

export interface DocsSearchResponse {
  results: DocsSearchResult[]
}

// ============================================
// Insights Streaming Types (Story 1.4)
// ============================================

/**
 * Message in the insights conversation.
 * Used for both user queries and assistant responses.
 */
export interface InsightsMessage {
  id: string
  role: 'user' | 'assistant'
  content: string
  timestamp: Date
  /** For assistant messages during streaming */
  isStreaming?: boolean
  streamingStatus?: StreamingStatus
  currentTool?: string
  /** For completed assistant messages with results */
  accounts?: InsightsAccount[]
  accountCount?: number
}

/**
 * Account returned from insights queries.
 * Used in the AccountResultsTable component for displaying query results.
 * NOTE: Field names use camelCase to match JSON responses from the Go backend.
 */
export interface InsightsAccount {
  id: string
  name: string
  arr?: number
  health?: 'at_risk' | 'needs_attention' | 'healthy'  // Maps to Go's "health" json tag
  renewalDate?: string | null   // ISO date string (maps to Go's "renewalDate")
  matchContext?: string         // Human-readable filter description
  matchScore?: number           // Relevance score 0-1
  matchCount?: number           // Number of matching interactions (semantic search)
  topSnippets?: string[]        // Contextual snippets from interactions (semantic search)
  matchInteractionId?: string   // Interaction ID for top semantic match
  matchSourceType?: string      // Source type for top semantic match
  matchStartMs?: number         // Start time in ms for call highlight
  productsOwned?: string[]      // Asset family names for the account
}

/**
 * Conversation message for history context.
 */
export interface InsightsConversationMessage {
  role: 'user' | 'assistant'
  content: string
}

/**
 * Request payload for streaming insights queries.
 */
export interface InsightsStreamRequest {
  message: string
  history?: InsightsConversationMessage[]
  context_id?: string
  view_id?: string
  days?: number
  start?: string
  end?: string
}

/**
 * Streaming status indicator states.
 * - thinking: AI is processing the query
 * - searching: AI is searching interactions (semantic queries)
 * - calling_tool: AI is invoking a specific tool
 * - tool_complete: Tool execution finished
 */
export type StreamingStatus = 'thinking' | 'searching' | 'calling_tool' | 'tool_complete'

/**
 * Status event from SSE stream.
 */
export interface InsightsStatusEvent {
  type: 'status'
  status: StreamingStatus
  tool?: string
  summary?: string
}

/**
 * Accounts event from SSE stream.
 * Contains account results and total count for display.
 * Backend may send accounts as JSON in content field or directly in accounts field.
 */
export interface InsightsAccountsEvent {
  type: 'accounts'
  accounts?: InsightsAccount[]
  content?: string  // JSON-encoded accounts array from backend
  totalCount?: number
}

/**
 * Response content event from SSE stream.
 */
export interface InsightsResponseEvent {
  type: 'response'
  content: string
  warning?: string  // Optional warning for partial results (NFR6)
}

/**
 * Error event from SSE stream.
 * Supports both simple string errors and structured error payloads with code.
 * The backend may send structured JSON in the `content` field for enhanced error handling.
 */
export interface InsightsErrorEvent {
  type: 'error'
  error?: string            // Simple error message (legacy format)
  content?: string          // Structured JSON payload with message and code
  code?: InsightsErrorCode  // Error code (extracted from content or directly set)
}

/**
 * Error codes returned from the backend for categorizing error types.
 * Used to display appropriate user-friendly messages and recovery options.
 */
export type InsightsErrorCode =
  | 'NETWORK_ERROR'    // Network/connection failure
  | 'AI_ERROR'         // Gemini API failure
  | 'TOOL_ERROR'       // Tool execution failure
  | 'TIMEOUT'          // Request timeout
  | 'PARTIAL_RESULTS'  // Some sources unavailable (warning, not hard error)

/**
 * Warning event for partial results (NFR6).
 * Sent when some data sources are unavailable but results can still be returned.
 */
export interface InsightsWarningEvent {
  type: 'warning'
  warning: string
}

/**
 * Union type for all SSE event types.
 */
/**
 * Session event carrying the A2A contextId for multi-turn conversations.
 */
export interface InsightsSessionEvent {
  type: 'session'
  context_id: string
}

export type InsightsStreamEvent =
  | InsightsStatusEvent
  | InsightsAccountsEvent
  | InsightsResponseEvent
  | InsightsErrorEvent
  | InsightsWarningEvent
  | InsightsSessionEvent

/**
 * Suggestion chip for the insights welcome state.
 * Displays a label with an associated query that populates the input on click.
 */
export interface InsightsSuggestion {
  id: string
  label: string
  query: string
}

// ============================================
// Renewals Tracking Types
// ============================================

export interface RenewalListItem {
  id: string
  sourceId: string
  name: string
  csmOwner: string | null
  csmHealthScore: number | null
  csmRenewalNotes: string | null
  csmRenewalNotesUpdatedAt: string | null
  csmChurnExpected: 'full' | 'partial' | null
  csmExpansionExpected: boolean | null
  csmCommercialResponsibility: 'cs' | 'sales' | null
  nextRenewalDate: string
  daysUntilRenewal: number
  closedWonArr: number
  isExCustomer: boolean
}

export interface RenewalListResponse {
  renewals: RenewalListItem[]
  total: number
  limit: number
  offset: number
}

export interface RenewalsFilterOptionsResponse {
  csmOwners: string[]
}

export interface RenewalsFilterParams {
  limit?: number
  offset?: number
  csm_owner?: string
  health_score_min?: number
  health_score_max?: number
  date_from?: string
  date_to?: string
  search?: string
}

export type UrgencyLevel = 'past' | 'urgent' | 'approaching' | 'normal'

export function getUrgencyLevel(daysUntilRenewal: number): UrgencyLevel {
  if (daysUntilRenewal < 0) return 'past'
  if (daysUntilRenewal <= 30) return 'urgent'
  if (daysUntilRenewal <= 90) return 'approaching'
  return 'normal'
}

// ============================================
// Slack Webhook Types
// ============================================

export interface SlackWebhook {
  id: string
  name: string
  description?: string
  defaultChannel?: string
  isActive: boolean
  lastUsedAt?: string
  lastErrorAt?: string
  lastErrorMessage?: string
  createdAt: string
  updatedAt: string
}

export interface CreateSlackWebhookRequest {
  name: string
  description?: string
  webhookUrl: string
  defaultChannel?: string
}

export interface UpdateSlackWebhookRequest {
  name?: string
  description?: string
  webhookUrl?: string
  defaultChannel?: string
  isActive?: boolean
}

// ============================================
// Event Trigger Types
// ============================================

export type TriggerEntityType = 'company' | 'opportunity' | 'interaction'
export type TriggerScope = 'personal' | 'team' | 'organization'
export type TriggerStatus = 'active' | 'disabled' | 'error'
export type TriggerConditionType =
  | 'time_before_date'
  | 'time_after_date'
  | 'time_in_stage'
  | 'sentiment_threshold'
  | 'severity_threshold'
  | 'affect_threshold'
  | 'field_equals'
  | 'field_not_equals'
  | 'field_comparison'
export type TriggerActionType = 'slack_message' | 'field_mutation' | 'agent_invocation'
export type TriggerExecutionStatus = 'success' | 'partial' | 'failed'

export interface TriggerCondition {
  id?: string
  parentId?: string
  type: TriggerConditionType | 'and' | 'or'
  config?: Record<string, unknown>
  order: number
  children?: TriggerCondition[]
}

export interface TriggerAction {
  id?: string
  type: TriggerActionType
  config: Record<string, unknown>
  order: number
  slackWebhookId?: string
}

export interface Trigger {
  id: string
  name: string
  description?: string
  entityType: TriggerEntityType
  scope: TriggerScope
  status: TriggerStatus
  cooldownHours: number
  scheduleIntervalMinutes: number
  maxFiresPerHour: number
  conditions: TriggerCondition
  actions: TriggerAction[]
  createdByUserId?: string
  createdAt: string
  updatedAt: string
  lastFiredAt?: string
  lastEvaluatedAt?: string
}

export interface CreateTriggerRequest {
  name: string
  description?: string
  entityType: TriggerEntityType
  scope?: TriggerScope
  cooldownHours?: number
  scheduleIntervalMinutes?: number
  maxFiresPerHour?: number
  conditions: TriggerCondition
  actions: TriggerAction[]
}

export interface UpdateTriggerRequest {
  name?: string
  description?: string
  scope?: TriggerScope
  cooldownHours?: number
  scheduleIntervalMinutes?: number
  maxFiresPerHour?: number
  conditions?: TriggerCondition
  actions?: TriggerAction[]
}

export interface TriggerActionResult {
  actionType: TriggerActionType
  status: TriggerExecutionStatus
  errorMessage?: string
  response?: Record<string, unknown>
}

export interface TriggerExecution {
  id: string
  triggerId: string
  entityType: TriggerEntityType
  entityId: string
  entitySnapshot?: Record<string, unknown>
  status: TriggerExecutionStatus
  actionResults: TriggerActionResult[]
  errorMessage?: string
  chainDepth: number
  parentExecutionId?: string
  executedAt: string
}

export interface TriggerExecutionListResponse {
  executions: TriggerExecution[]
  total: number
  limit: number
  offset: number
}

export interface TestTriggerRequest {
  entityId: string
}

export interface TestTriggerResult {
  wouldFire: boolean
  matchingEntities: number
  sampleEntity?: Record<string, unknown>
  conditionResults?: Record<string, unknown>
}

export interface LoopAnalysisResult {
  hasLoop: boolean
  loopPath?: string[]
  maxDepth: number
}

// ============================================
// Bulk Email / Mail Merge
// ============================================

// Campaign statuses — keep in sync with the Go constants in
// internal/api/bulk_email_sender.go.
export const BULK_EMAIL_STATUS = {
  SENDING: 'sending',
  COMPLETED: 'completed',
  PARTIAL: 'partial',
} as const;

export type BulkEmailCampaignStatus =
  (typeof BULK_EMAIL_STATUS)[keyof typeof BULK_EMAIL_STATUS];

export interface BulkEmailCampaign {
  id: string;
  userId: string;
  subjectTemplate: string;
  bodyTemplate: string;
  viewId?: string;
  serviceAccountId?: string;
  status: BulkEmailCampaignStatus;
  totalRecipients: number;
  successCount: number;
  failureCount: number;
  createdAt: string;
  updatedAt: string;
}

export interface BulkEmailRecipient {
  id: string;
  campaignId: string;
  endUserId?: string;
  emailAddress: string;
  status: 'pending' | 'sending' | 'sent' | 'failed' | 'bounced';
  errorMessage?: string;
  gmailMessageId?: string;
  sentAt?: string;
}

export interface BulkEmailCampaignDetail extends BulkEmailCampaign {
  recipients: BulkEmailRecipient[];
}

export interface BulkEmailSettings {
  id: string;
  dailySendLimit: number;
  dailySendCount: number;
  countResetAt: string;
  updatedAt: string;
}

export interface BulkEmailQuota {
  dailySendLimit: number;
  dailySendCount: number;
  countResetAt: string;
  updatedAt: string;
}

export interface BulkEmailBounce {
  id: string;
  campaignId: string;
  endUserId?: string;
  emailAddress: string;
  errorMessage?: string;
  campaignSubject: string;
  campaignCreatedAt: string;
  sentAt?: string;
}

export interface CreateBulkEmailCampaignRequest {
  subjectTemplate: string;
  bodyTemplate: string;
  recipients: Array<{ endUserId?: string; email: string }>;
  viewId?: string;
  serviceAccountId?: string;
}

// ============================================
// Email Service Accounts
// ============================================

export interface EmailServiceAccount {
  id: string;
  email: string;
  isActive: boolean;
  tokenExpiry: string;
  createdByUserId: string;
  createdAt: string;
  updatedAt: string;
  campaignCount?: number;
}

export interface ServiceAccountUser {
  id: string;
  userId: string;
  userEmail: string;
  userName: string;
  grantedByUserId: string;
  grantedByEmail: string;
  grantedByName: string;
  grantedAt: string;
}

export interface EmailServiceAccountDetail extends EmailServiceAccount {
  users: ServiceAccountUser[];
}

// ============================================
// Investigation Types
// ============================================

export type InvestigationMode = 'direct_answer' | 'reproduction' | 'implementation_plan' | 'clarification'
export type InvestigationStatus = 'pending' | 'running' | 'completed' | 'failed'
export type InvestigationConclusion = 'reproduced' | 'not_reproduced' | 'answered' | 'needs_info' | 'error'

export interface Investigation {
  id: string
  accountId: string
  initiatedBy?: string
  sourceType?: string
  sourceId?: string
  product: string
  productVersion?: string
  description: string
  mode: InvestigationMode
  status: InvestigationStatus
  playbookId?: string
  jobId?: string
  conclusion?: InvestigationConclusion
  summary?: string
  resolution?: string
  bundleUrl?: string
  environmentExpiresAt?: string
  createdAt: string
  updatedAt: string
}

export interface InvestigationLog {
  id: string
  investigationId: string
  stepNumber: number
  command: string
  output?: string
  status: 'success' | 'error' | 'skipped'
  executedAt: string
}

export interface InvestigationStatusEvent {
  type: 'investigation_status'
  investigationId: string
  status: InvestigationStatus
  currentStep?: string
  elapsedSeconds?: number
}

export interface InvestigationResultEvent {
  type: 'investigation_result'
  investigationId: string
  conclusion: InvestigationConclusion
  summary: string
  resolution?: string
  bundleUrl?: string
  logs: InvestigationLog[]
  environmentExpiresAt?: string
}

// ============================================
// Environment Types
// ============================================

export interface AccountEnvironment {
  id: string
  companyId: string
  name: string
  isProduction: boolean
  cloudProvider: string | null
  platform: string | null
  kubernetesVersion: string | null
  nodeCount: number | null
  meshSize: number | null
  callVolumeEstimate: string | null
  openshiftVersion: string | null
  serviceCount: number | null
  deploymentCount: number | null
  namespaceCount: number | null
  workspaceCount: number | null
  notes: string | null
  createdAt: string
  updatedAt: string
  updatedBy?: { id: string; name: string }
  products: EnvironmentProduct[]
  clusters: EnvironmentCluster[]
  teams: EnvironmentTeamLink[]
  featureUsage: EnvironmentFeatureUsage[]
}

export interface EnvironmentProduct {
  id: string
  environmentId: string
  productName: string
  productVersion: string | null
  distribution: string | null
  isSoloProduct: boolean
  features: string[] | null
  dataplaneMode: string | null
  mtlsMode: string | null
  outboundPolicy: string | null
  dnsCapture: boolean | null
  ambientEnabled: boolean | null
  tracingProvider: string | null
  sourceTicketId: string | null
  createdAt: string
  updatedAt: string
  updatedBy?: { id: string; name: string }
}

export interface EnvironmentCluster {
  id: string
  environmentId: string
  name: string
  region: string | null
  kubernetesVersion: string | null
  nodeCount: number | null
  notes: string | null
  cni: string | null
  cniVersion: string | null
  containerRuntime: string | null
  architecture: string | null
  instanceTypes: string[] | null
  proxyCount: number | null
  sidecarCount: number | null
  gatewayCount: number | null
  ztunnelCount: number | null
  apiServerUrl: string | null
  snapshotDate: string | null
  sourceTicketId: string | null
  cpuCores: number | null
  memoryGiB: number | null
  podCount: number | null
  namespaceCount: number | null
  callVolumeEstimate: string | null
  createdAt: string
  updatedAt: string
}

export interface EnvironmentFeatureUsage {
  id: string
  environmentId: string
  category: string
  featureName: string
  resourceCount: number
  lastSeenAt: string | null
  sourceTicketId: string | null
}

export interface EnvironmentTeamLink {
  id: string
  name: string
  function: string | null
  relationship: string
}

// ============================================
// Team Types
// ============================================

export interface AccountTeam {
  id: string
  companyId: string
  name: string
  function: string | null
  description: string | null
  createdAt: string
  updatedAt: string
  updatedBy?: { id: string; name: string }
  members: TeamMember[]
  environments: TeamEnvironmentLink[]
}

export interface TeamMember {
  contactId: string
  firstName: string
  lastName: string
  email: string
  title: string | null
  role: string | null
}

export interface TeamEnvironmentLink {
  environmentId: string
  environmentName: string
  relationship: string
}

// ============================================
// Suggestion Types
// ============================================

export interface EnvironmentSuggestion {
  id: string
  companyId: string
  suggestionType: string
  targetId: string
  proposedData: Record<string, unknown>
  reasoning: string
  sourceType: string | null
  sourceId: string | null
  confidence: number
  status: string
  dismissedReason: string | null
  reviewedBy?: { id: string; name: string }
  reviewedAt: string | null
  createdAt: string
}

// ============================================
// Environment Request Types
// ============================================

export interface CreateEnvironmentRequest {
  name: string
  isProduction?: boolean
  cloudProvider?: string
  platform?: string
  kubernetesVersion?: string
  nodeCount?: number
  meshSize?: number
  callVolumeEstimate?: string
  openshiftVersion?: string
  notes?: string
}

export interface UpdateEnvironmentRequest {
  name?: string
  isProduction?: boolean
  cloudProvider?: string
  platform?: string
  kubernetesVersion?: string
  nodeCount?: number
  meshSize?: number
  callVolumeEstimate?: string
  openshiftVersion?: string
  notes?: string
}

export interface CreateProductRequest {
  productName: string
  productVersion?: string
  distribution?: string
  isSoloProduct?: boolean
  features?: string[]
}

export interface UpdateProductRequest {
  productName?: string
  productVersion?: string
  distribution?: string
  isSoloProduct?: boolean
  features?: string[]
}

export interface CreateClusterRequest {
  name: string
  region?: string
  kubernetesVersion?: string
  nodeCount?: number
  notes?: string
  cpuCores?: number
  memoryGiB?: number
  podCount?: number
  namespaceCount?: number
  callVolumeEstimate?: string
}

export interface CreateTeamRequest {
  name: string
  function?: string
  description?: string
}

export interface UpdateTeamRequest {
  name?: string
  function?: string
  description?: string
}

// ============================================
// Version History Types (architecture doc + environment)
// ============================================

export interface VersionUser {
  id: string
  name: string
}

export interface VersionSummary {
  versionNumber: number
  description?: string
  createdAt: string
  createdBy?: VersionUser
}

// Architecture doc version detail extends summary with full content.
export interface ArchitectureDocVersionDetail extends VersionSummary {
  content: string
}

// Environment version detail returns the snapshotted environment, products,
// and clusters as siblings. Note: the `environment` field's nested
// `products` / `clusters` arrays are empty in this response — consumers
// should use the top-level `products` and `clusters` arrays instead.
export interface EnvironmentVersionDetail extends VersionSummary {
  environment: AccountEnvironment
  products: EnvironmentProduct[]
  clusters: EnvironmentCluster[]
}

// Digest (homepage)
export type DigestSeverity = "critical" | "high" | "elevated";
export type DigestSignalType =
  | "churn_interaction"
  | "escalation"
  | "support_ticket";

export interface DigestSignal {
  type: DigestSignalType;
  id: string;
  occurredAt: string;
  title: string;
  evidence?: string;
  severity: DigestSeverity;
  score?: number;
  link?: string;
  companyId: string;
  companyName: string;
  ackedBy?: string;
  ackedAt?: string;
  // Set on acknowledged signals: "acknowledged" re-surfaces on new ticket
  // activity, "not_applicable" is a permanent dismissal.
  disposition?: "acknowledged" | "not_applicable";
}

export interface DigestAccount {
  companyId: string;
  companyName: string;
  worstSeverity: DigestSeverity;
  signals: DigestSignal[];
}

export interface DigestResponse {
  accounts: DigestAccount[];
  acknowledged: DigestSignal[];
  warnings?: string[];
}
