package db

import (
	"context"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// Transaction extends Querier with transaction management methods.
// This interface allows mocking database transactions for unit testing.
type Transaction interface {
	Querier

	// Commit commits the transaction
	Commit(ctx context.Context) error

	// Rollback rolls back the transaction
	Rollback(ctx context.Context) error

	// Exec executes a query without returning rows (for savepoints, etc)
	Exec(ctx context.Context, sql string, arguments ...interface{}) (commandTag pgconn.CommandTag, err error)
}

// TransactionImpl wraps a pgx.Tx to implement the Transaction interface
type TransactionImpl struct {
	tx  pgx.Tx
	qtx *Queries
}

// NewTransaction creates a new Transaction from a pgx.Tx
func NewTransaction(tx pgx.Tx) *TransactionImpl {
	return &TransactionImpl{
		tx:  tx,
		qtx: New(tx),
	}
}

// Commit commits the transaction
func (t *TransactionImpl) Commit(ctx context.Context) error {
	return t.tx.Commit(ctx)
}

// Rollback rolls back the transaction
func (t *TransactionImpl) Rollback(ctx context.Context) error {
	return t.tx.Rollback(ctx)
}

// Exec executes a query without returning rows
func (t *TransactionImpl) Exec(ctx context.Context, sql string, arguments ...interface{}) (commandTag pgconn.CommandTag, err error) {
	return t.tx.Exec(ctx, sql, arguments...)
}

// ============================================================================
// Delegated Querier methods
// ============================================================================

func (t *TransactionImpl) AddExternalAttendee(ctx context.Context, arg AddExternalAttendeeParams) error {
	return t.qtx.AddExternalAttendee(ctx, arg)
}

func (t *TransactionImpl) AddInternalAttendee(ctx context.Context, arg AddInternalAttendeeParams) error {
	return t.qtx.AddInternalAttendee(ctx, arg)
}

func (t *TransactionImpl) BatchUpdateViewCategoryOrders(ctx context.Context, arg BatchUpdateViewCategoryOrdersParams) error {
	return t.qtx.BatchUpdateViewCategoryOrders(ctx, arg)
}

func (t *TransactionImpl) BulkLinkCalendarEventsToCompanyByAttendee(ctx context.Context, arg BulkLinkCalendarEventsToCompanyByAttendeeParams) error {
	return t.qtx.BulkLinkCalendarEventsToCompanyByAttendee(ctx, arg)
}

func (t *TransactionImpl) BulkLinkGmailEmailsToCompanyByDomain(ctx context.Context, arg BulkLinkGmailEmailsToCompanyByDomainParams) error {
	return t.qtx.BulkLinkGmailEmailsToCompanyByDomain(ctx, arg)
}

func (t *TransactionImpl) BatchUpdateCompanyCustomFields(ctx context.Context, arg BatchUpdateCompanyCustomFieldsParams) error {
	return t.qtx.BatchUpdateCompanyCustomFields(ctx, arg)
}

func (t *TransactionImpl) ClaimSentimentJobs(ctx context.Context, arg ClaimSentimentJobsParams) ([]ClaimSentimentJobsRow, error) {
	return t.qtx.ClaimSentimentJobs(ctx, arg)
}

func (t *TransactionImpl) ClearDefaultView(ctx context.Context, entityType string) error {
	return t.qtx.ClearDefaultView(ctx, entityType)
}

func (t *TransactionImpl) ClearExternalAttendees(ctx context.Context, activityLogID pgtype.UUID) error {
	return t.qtx.ClearExternalAttendees(ctx, activityLogID)
}

func (t *TransactionImpl) ClearInternalAttendees(ctx context.Context, activityLogID pgtype.UUID) error {
	return t.qtx.ClearInternalAttendees(ctx, activityLogID)
}

func (t *TransactionImpl) ClearLocalLastModified(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.ClearLocalLastModified(ctx, id)
}

func (t *TransactionImpl) ClearTaskLocalLastModified(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.ClearTaskLocalLastModified(ctx, id)
}

func (t *TransactionImpl) CountActivityLogsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountActivityLogsByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountActivityLogsForBackfill(ctx context.Context, arg CountActivityLogsForBackfillParams) (int64, error) {
	return t.qtx.CountActivityLogsForBackfill(ctx, arg)
}

func (t *TransactionImpl) CountAdmins(ctx context.Context) (int64, error) {
	return t.qtx.CountAdmins(ctx)
}

func (t *TransactionImpl) CountAllInteractions(ctx context.Context) (int64, error) {
	return t.qtx.CountAllInteractions(ctx)
}

func (t *TransactionImpl) CountAllZendeskTickets(ctx context.Context) (int64, error) {
	return t.qtx.CountAllZendeskTickets(ctx)
}

func (t *TransactionImpl) CountAssets(ctx context.Context) (int64, error) {
	return t.qtx.CountAssets(ctx)
}

func (t *TransactionImpl) CountAuditLogs(ctx context.Context) (int64, error) {
	return t.qtx.CountAuditLogs(ctx)
}

func (t *TransactionImpl) CountAuditLogsByUser(ctx context.Context, userEmail string) (int64, error) {
	return t.qtx.CountAuditLogsByUser(ctx, userEmail)
}

func (t *TransactionImpl) CountAuditLogsFiltered(ctx context.Context, arg CountAuditLogsFilteredParams) (int64, error) {
	return t.qtx.CountAuditLogsFiltered(ctx, arg)
}

func (t *TransactionImpl) CountCalendarEventsByIntegration(ctx context.Context, integrationID pgtype.UUID) (int64, error) {
	return t.qtx.CountCalendarEventsByIntegration(ctx, integrationID)
}

func (t *TransactionImpl) CountCalendarEventsForBackfill(ctx context.Context, arg CountCalendarEventsForBackfillParams) (int64, error) {
	return t.qtx.CountCalendarEventsForBackfill(ctx, arg)
}

func (t *TransactionImpl) CountChunkJobsByStatus(ctx context.Context, status string) (int64, error) {
	return t.qtx.CountChunkJobsByStatus(ctx, status)
}

func (t *TransactionImpl) CountChunks(ctx context.Context) (int64, error) {
	return t.qtx.CountChunks(ctx)
}

func (t *TransactionImpl) CountChunksByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountChunksByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountChunksWithEmbedding(ctx context.Context) (int64, error) {
	return t.qtx.CountChunksWithEmbedding(ctx)
}

func (t *TransactionImpl) CountCommentsByTicket(ctx context.Context, ticketID pgtype.UUID) (int64, error) {
	return t.qtx.CountCommentsByTicket(ctx, ticketID)
}

func (t *TransactionImpl) CountCompanies(ctx context.Context) (int64, error) {
	return t.qtx.CountCompanies(ctx)
}

func (t *TransactionImpl) CountCompaniesSearch(ctx context.Context, dollar_1 pgtype.Text) (int64, error) {
	return t.qtx.CountCompaniesSearch(ctx, dollar_1)
}

func (t *TransactionImpl) CountEndUsers(ctx context.Context) (int64, error) {
	return t.qtx.CountEndUsers(ctx)
}

func (t *TransactionImpl) CountEndUsersByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountEndUsersByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountFieldsByDirection(ctx context.Context, objectName string) ([]CountFieldsByDirectionRow, error) {
	return t.qtx.CountFieldsByDirection(ctx, objectName)
}

func (t *TransactionImpl) CountGithubIssues(ctx context.Context) (int64, error) {
	return t.qtx.CountGithubIssues(ctx)
}

func (t *TransactionImpl) CountGithubIssuesByCompanyID(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountGithubIssuesByCompanyID(ctx, companyID)
}

func (t *TransactionImpl) CountGmailEmailsByIntegration(ctx context.Context, integrationID pgtype.UUID) (int64, error) {
	return t.qtx.CountGmailEmailsByIntegration(ctx, integrationID)
}

func (t *TransactionImpl) CountGmailEmailsForBackfill(ctx context.Context, arg CountGmailEmailsForBackfillParams) (int64, error) {
	return t.qtx.CountGmailEmailsForBackfill(ctx, arg)
}

func (t *TransactionImpl) CountGongCalls(ctx context.Context) (int64, error) {
	return t.qtx.CountGongCalls(ctx)
}

func (t *TransactionImpl) CountGongCallsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountGongCallsByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountGongCallsForAISummarization(ctx context.Context, arg CountGongCallsForAISummarizationParams) (int64, error) {
	return t.qtx.CountGongCallsForAISummarization(ctx, arg)
}

func (t *TransactionImpl) CountGongCallsForBackfill(ctx context.Context, arg CountGongCallsForBackfillParams) (int64, error) {
	return t.qtx.CountGongCallsForBackfill(ctx, arg)
}

func (t *TransactionImpl) CountInteractionsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountInteractionsByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountOpenTicketsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountOpenTicketsByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountOpportunities(ctx context.Context) (int64, error) {
	return t.qtx.CountOpportunities(ctx)
}

func (t *TransactionImpl) CountOpportunityLineItems(ctx context.Context) (int64, error) {
	return t.qtx.CountOpportunityLineItems(ctx)
}

func (t *TransactionImpl) CountSearchActivityLogsByCompany(ctx context.Context, arg CountSearchActivityLogsByCompanyParams) (int64, error) {
	return t.qtx.CountSearchActivityLogsByCompany(ctx, arg)
}

func (t *TransactionImpl) CountSearchCalendarEventsByCompany(ctx context.Context, arg CountSearchCalendarEventsByCompanyParams) (int64, error) {
	return t.qtx.CountSearchCalendarEventsByCompany(ctx, arg)
}

func (t *TransactionImpl) CountSearchGmailEmailsByCompany(ctx context.Context, arg CountSearchGmailEmailsByCompanyParams) (int64, error) {
	return t.qtx.CountSearchGmailEmailsByCompany(ctx, arg)
}

func (t *TransactionImpl) CountSearchGongCallsByCompany(ctx context.Context, arg CountSearchGongCallsByCompanyParams) (int64, error) {
	return t.qtx.CountSearchGongCallsByCompany(ctx, arg)
}

func (t *TransactionImpl) CountSearchTicketsByCompany(ctx context.Context, arg CountSearchTicketsByCompanyParams) (int64, error) {
	return t.qtx.CountSearchTicketsByCompany(ctx, arg)
}

func (t *TransactionImpl) CountTasks(ctx context.Context) (int64, error) {
	return t.qtx.CountTasks(ctx)
}

func (t *TransactionImpl) CountTicketsByCompany(ctx context.Context, companyID pgtype.UUID) (int64, error) {
	return t.qtx.CountTicketsByCompany(ctx, companyID)
}

func (t *TransactionImpl) CountTicketsByStatus(ctx context.Context, companyID pgtype.UUID) ([]CountTicketsByStatusRow, error) {
	return t.qtx.CountTicketsByStatus(ctx, companyID)
}

func (t *TransactionImpl) CountUsers(ctx context.Context) (int64, error) {
	return t.qtx.CountUsers(ctx)
}

func (t *TransactionImpl) CountViews(ctx context.Context, entityType string) (int64, error) {
	return t.qtx.CountViews(ctx, entityType)
}

func (t *TransactionImpl) CountViewsInCategory(ctx context.Context, categoryID pgtype.UUID) (int64, error) {
	return t.qtx.CountViewsInCategory(ctx, categoryID)
}

func (t *TransactionImpl) CountZendeskCommentsForBackfill(ctx context.Context, arg CountZendeskCommentsForBackfillParams) (int64, error) {
	return t.qtx.CountZendeskCommentsForBackfill(ctx, arg)
}

func (t *TransactionImpl) CreateActivityLog(ctx context.Context, arg CreateActivityLogParams) (CreateActivityLogRow, error) {
	return t.qtx.CreateActivityLog(ctx, arg)
}

func (t *TransactionImpl) CreateActivityType(ctx context.Context, arg CreateActivityTypeParams) (ActivityType, error) {
	return t.qtx.CreateActivityType(ctx, arg)
}

func (t *TransactionImpl) CreateAuditLog(ctx context.Context, arg CreateAuditLogParams) (AuditLog, error) {
	return t.qtx.CreateAuditLog(ctx, arg)
}

func (t *TransactionImpl) CreateChunkJob(ctx context.Context, arg CreateChunkJobParams) (InteractionChunkJob, error) {
	return t.qtx.CreateChunkJob(ctx, arg)
}

func (t *TransactionImpl) CreateGmailAttachment(ctx context.Context, arg CreateGmailAttachmentParams) (GmailAttachment, error) {
	return t.qtx.CreateGmailAttachment(ctx, arg)
}

func (t *TransactionImpl) CreateGoogleIntegration(ctx context.Context, arg CreateGoogleIntegrationParams) (GoogleIntegration, error) {
	return t.qtx.CreateGoogleIntegration(ctx, arg)
}

func (t *TransactionImpl) CreateTask(ctx context.Context, arg CreateTaskParams) (Task, error) {
	return t.qtx.CreateTask(ctx, arg)
}

func (t *TransactionImpl) CreateTaskFromGong(ctx context.Context, arg CreateTaskFromGongParams) (Task, error) {
	return t.qtx.CreateTaskFromGong(ctx, arg)
}

func (t *TransactionImpl) CreateView(ctx context.Context, arg CreateViewParams) (View, error) {
	return t.qtx.CreateView(ctx, arg)
}

func (t *TransactionImpl) CreateViewCategory(ctx context.Context, arg CreateViewCategoryParams) (ViewCategory, error) {
	return t.qtx.CreateViewCategory(ctx, arg)
}

func (t *TransactionImpl) DeactivateGoogleIntegration(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeactivateGoogleIntegration(ctx, id)
}

func (t *TransactionImpl) DeleteActivityLog(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteActivityLog(ctx, id)
}

func (t *TransactionImpl) DeleteActivityType(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteActivityType(ctx, id)
}

func (t *TransactionImpl) DeleteCalendarEvent(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteCalendarEvent(ctx, id)
}

func (t *TransactionImpl) DeleteCalendarEventsByIntegration(ctx context.Context, integrationID pgtype.UUID) error {
	return t.qtx.DeleteCalendarEventsByIntegration(ctx, integrationID)
}

func (t *TransactionImpl) DeleteCancelledCalendarEvents(ctx context.Context, integrationID pgtype.UUID) error {
	return t.qtx.DeleteCancelledCalendarEvents(ctx, integrationID)
}

func (t *TransactionImpl) DeleteCommentsByTicket(ctx context.Context, ticketID pgtype.UUID) error {
	return t.qtx.DeleteCommentsByTicket(ctx, ticketID)
}

func (t *TransactionImpl) DeleteFieldMapping(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteFieldMapping(ctx, id)
}

func (t *TransactionImpl) DeleteGithubIssue(ctx context.Context, asanaGid string) error {
	return t.qtx.DeleteGithubIssue(ctx, asanaGid)
}

func (t *TransactionImpl) CountCustomFieldMappings(ctx context.Context, arg CountCustomFieldMappingsParams) (int64, error) {
	return t.qtx.CountCustomFieldMappings(ctx, arg)
}

func (t *TransactionImpl) GetEffectiveFieldMappings(ctx context.Context, arg GetEffectiveFieldMappingsParams) ([]FieldMapping, error) {
	return t.qtx.GetEffectiveFieldMappings(ctx, arg)
}

func (t *TransactionImpl) UpdateCompanyCustomFields(ctx context.Context, arg UpdateCompanyCustomFieldsParams) (Company, error) {
	return t.qtx.UpdateCompanyCustomFields(ctx, arg)
}

func (t *TransactionImpl) UpdateEndUserCustomFields(ctx context.Context, arg UpdateEndUserCustomFieldsParams) (EndUser, error) {
	return t.qtx.UpdateEndUserCustomFields(ctx, arg)
}

func (t *TransactionImpl) UpdateAssetCustomFields(ctx context.Context, arg UpdateAssetCustomFieldsParams) (Asset, error) {
	return t.qtx.UpdateAssetCustomFields(ctx, arg)
}

func (t *TransactionImpl) UpdateOpportunityCustomFields(ctx context.Context, arg UpdateOpportunityCustomFieldsParams) (Opportunity, error) {
	return t.qtx.UpdateOpportunityCustomFields(ctx, arg)
}

func (t *TransactionImpl) UpdateOpportunityLineItemCustomFields(ctx context.Context, arg UpdateOpportunityLineItemCustomFieldsParams) (OpportunityLineItem, error) {
	return t.qtx.UpdateOpportunityLineItemCustomFields(ctx, arg)
}

func (t *TransactionImpl) DeleteGmailEmail(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteGmailEmail(ctx, id)
}

func (t *TransactionImpl) DeleteGmailEmailsByIntegration(ctx context.Context, integrationID pgtype.UUID) error {
	return t.qtx.DeleteGmailEmailsByIntegration(ctx, integrationID)
}

func (t *TransactionImpl) SoftDeleteGoogleIntegration(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.SoftDeleteGoogleIntegration(ctx, id)
}

func (t *TransactionImpl) HardDeleteGoogleIntegration(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.HardDeleteGoogleIntegration(ctx, id)
}

func (t *TransactionImpl) DeleteTask(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteTask(ctx, id)
}

func (t *TransactionImpl) DeleteTaskComments(ctx context.Context, taskID pgtype.UUID) error {
	return t.qtx.DeleteTaskComments(ctx, taskID)
}

func (t *TransactionImpl) DeleteUser(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteUser(ctx, id)
}

func (t *TransactionImpl) DeleteView(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteView(ctx, id)
}

func (t *TransactionImpl) DeleteViewCategory(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.DeleteViewCategory(ctx, id)
}

func (t *TransactionImpl) GetActiveARRByCompany(ctx context.Context, companyID pgtype.UUID) (pgtype.Numeric, error) {
	return t.qtx.GetActiveARRByCompany(ctx, companyID)
}

func (t *TransactionImpl) GetActiveLineItemsByCompany(ctx context.Context, companyID pgtype.UUID) ([]OpportunityLineItem, error) {
	return t.qtx.GetActiveLineItemsByCompany(ctx, companyID)
}

func (t *TransactionImpl) GetOpportunityLineItemsByCompany(ctx context.Context, companyID pgtype.UUID) ([]OpportunityLineItem, error) {
	return t.qtx.GetOpportunityLineItemsByCompany(ctx, companyID)
}

func (t *TransactionImpl) GetActiveProductsByCompany(ctx context.Context, companyID pgtype.UUID) ([]pgtype.Text, error) {
	return t.qtx.GetActiveProductsByCompany(ctx, companyID)
}

func (t *TransactionImpl) GetActivityLog(ctx context.Context, id pgtype.UUID) (GetActivityLogRow, error) {
	return t.qtx.GetActivityLog(ctx, id)
}

func (t *TransactionImpl) GetActivityLogByID(ctx context.Context, id pgtype.UUID) (GetActivityLogByIDRow, error) {
	return t.qtx.GetActivityLogByID(ctx, id)
}

func (t *TransactionImpl) GetActivityType(ctx context.Context, id pgtype.UUID) (ActivityType, error) {
	return t.qtx.GetActivityType(ctx, id)
}

func (t *TransactionImpl) GetAllCompaniesActiveARR(ctx context.Context) ([]GetAllCompaniesActiveARRRow, error) {
	return t.qtx.GetAllCompaniesActiveARR(ctx)
}

func (t *TransactionImpl) GetAssetByID(ctx context.Context, id pgtype.UUID) (Asset, error) {
	return t.qtx.GetAssetByID(ctx, id)
}

func (t *TransactionImpl) GetAssetBySourceID(ctx context.Context, arg GetAssetBySourceIDParams) (Asset, error) {
	return t.qtx.GetAssetBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetAtRiskAccounts(ctx context.Context, limit int32) ([]GetAtRiskAccountsRow, error) {
	return t.qtx.GetAtRiskAccounts(ctx, limit)
}

func (t *TransactionImpl) GetCalendarEventByEventID(ctx context.Context, arg GetCalendarEventByEventIDParams) (GetCalendarEventByEventIDRow, error) {
	return t.qtx.GetCalendarEventByEventID(ctx, arg)
}

func (t *TransactionImpl) GetCalendarEventByID(ctx context.Context, id pgtype.UUID) (GetCalendarEventByIDRow, error) {
	return t.qtx.GetCalendarEventByID(ctx, id)
}

func (t *TransactionImpl) GetChurnFlaggedAccounts(ctx context.Context, limit int32) ([]GetChurnFlaggedAccountsRow, error) {
	return t.qtx.GetChurnFlaggedAccounts(ctx, limit)
}

func (t *TransactionImpl) GetCommentByID(ctx context.Context, id pgtype.UUID) (GetCommentByIDRow, error) {
	return t.qtx.GetCommentByID(ctx, id)
}

func (t *TransactionImpl) GetCompaniesWithLocalChanges(ctx context.Context) ([]Company, error) {
	return t.qtx.GetCompaniesWithLocalChanges(ctx)
}

func (t *TransactionImpl) GetCompanyByID(ctx context.Context, id pgtype.UUID) (Company, error) {
	return t.qtx.GetCompanyByID(ctx, id)
}

func (t *TransactionImpl) GetCompanyByName(ctx context.Context, name pgtype.Text) (Company, error) {
	return t.qtx.GetCompanyByName(ctx, name)
}

func (t *TransactionImpl) GetCompanyBySourceID(ctx context.Context, arg GetCompanyBySourceIDParams) (Company, error) {
	return t.qtx.GetCompanyBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetCriticalTickets(ctx context.Context, limit int32) ([]GetCriticalTicketsRow, error) {
	return t.qtx.GetCriticalTickets(ctx, limit)
}

func (t *TransactionImpl) GetDefaultView(ctx context.Context, entityType string) (View, error) {
	return t.qtx.GetDefaultView(ctx, entityType)
}

func (t *TransactionImpl) GetEndUserByEmail(ctx context.Context, lower string) (EndUser, error) {
	return t.qtx.GetEndUserByEmail(ctx, lower)
}

func (t *TransactionImpl) GetEndUserByEmailAndCompany(ctx context.Context, arg GetEndUserByEmailAndCompanyParams) (EndUser, error) {
	return t.qtx.GetEndUserByEmailAndCompany(ctx, arg)
}

func (t *TransactionImpl) GetEndUserByID(ctx context.Context, id pgtype.UUID) (EndUser, error) {
	return t.qtx.GetEndUserByID(ctx, id)
}

func (t *TransactionImpl) GetEndUserBySourceID(ctx context.Context, arg GetEndUserBySourceIDParams) (EndUser, error) {
	return t.qtx.GetEndUserBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetExternalAttendees(ctx context.Context, activityLogID pgtype.UUID) ([]EndUser, error) {
	return t.qtx.GetExternalAttendees(ctx, activityLogID)
}

func (t *TransactionImpl) GetFieldMapping(ctx context.Context, arg GetFieldMappingParams) (FieldMapping, error) {
	return t.qtx.GetFieldMapping(ctx, arg)
}

func (t *TransactionImpl) GetFieldMappingByID(ctx context.Context, id pgtype.UUID) (FieldMapping, error) {
	return t.qtx.GetFieldMappingByID(ctx, id)
}

func (t *TransactionImpl) GetFieldMappingByLocalName(ctx context.Context, arg GetFieldMappingByLocalNameParams) (FieldMapping, error) {
	return t.qtx.GetFieldMappingByLocalName(ctx, arg)
}

func (t *TransactionImpl) GetFieldMappings(ctx context.Context, objectName string) ([]FieldMapping, error) {
	return t.qtx.GetFieldMappings(ctx, objectName)
}

func (t *TransactionImpl) GetFieldMappingsByDirection(ctx context.Context, arg GetFieldMappingsByDirectionParams) ([]FieldMapping, error) {
	return t.qtx.GetFieldMappingsByDirection(ctx, arg)
}

func (t *TransactionImpl) GetGithubIssueByAsanaGID(ctx context.Context, asanaGid string) (GithubIssue, error) {
	return t.qtx.GetGithubIssueByAsanaGID(ctx, asanaGid)
}

func (t *TransactionImpl) GetGithubIssueByID(ctx context.Context, id pgtype.UUID) (GithubIssue, error) {
	return t.qtx.GetGithubIssueByID(ctx, id)
}

func (t *TransactionImpl) GetGmailAttachment(ctx context.Context, id pgtype.UUID) (GmailAttachment, error) {
	return t.qtx.GetGmailAttachment(ctx, id)
}

func (t *TransactionImpl) GetGmailAttachmentByContentID(ctx context.Context, arg GetGmailAttachmentByContentIDParams) (GmailAttachment, error) {
	return t.qtx.GetGmailAttachmentByContentID(ctx, arg)
}

func (t *TransactionImpl) GetGmailAttachments(ctx context.Context, emailID pgtype.UUID) ([]GmailAttachment, error) {
	return t.qtx.GetGmailAttachments(ctx, emailID)
}

func (t *TransactionImpl) GetGmailEmailByID(ctx context.Context, id pgtype.UUID) (GetGmailEmailByIDRow, error) {
	return t.qtx.GetGmailEmailByID(ctx, id)
}

func (t *TransactionImpl) GetGmailEmailByMessageID(ctx context.Context, arg GetGmailEmailByMessageIDParams) (GetGmailEmailByMessageIDRow, error) {
	return t.qtx.GetGmailEmailByMessageID(ctx, arg)
}

func (t *TransactionImpl) GetGongCallByGongID(ctx context.Context, gongCallID string) (GetGongCallByGongIDRow, error) {
	return t.qtx.GetGongCallByGongID(ctx, gongCallID)
}

func (t *TransactionImpl) GetGongCallByID(ctx context.Context, id pgtype.UUID) (GetGongCallByIDRow, error) {
	return t.qtx.GetGongCallByID(ctx, id)
}

func (t *TransactionImpl) GetGongSyncCursor(ctx context.Context) (SyncCursor, error) {
	return t.qtx.GetGongSyncCursor(ctx)
}

func (t *TransactionImpl) GetGoogleIntegrationByEmail(ctx context.Context, connectedEmail string) (GoogleIntegration, error) {
	return t.qtx.GetGoogleIntegrationByEmail(ctx, connectedEmail)
}

func (t *TransactionImpl) GetGoogleIntegrationByID(ctx context.Context, id pgtype.UUID) (GoogleIntegration, error) {
	return t.qtx.GetGoogleIntegrationByID(ctx, id)
}

func (t *TransactionImpl) GetInteractionBySource(ctx context.Context, arg GetInteractionBySourceParams) (Interaction, error) {
	return t.qtx.GetInteractionBySource(ctx, arg)
}

func (t *TransactionImpl) GetInteractionPinnedStatus(ctx context.Context, id pgtype.UUID) (bool, error) {
	return t.qtx.GetInteractionPinnedStatus(ctx, id)
}

func (t *TransactionImpl) SetInteractionPinned(ctx context.Context, arg SetInteractionPinnedParams) error {
	return t.qtx.SetInteractionPinned(ctx, arg)
}

func (t *TransactionImpl) GetInteractionChunkByID(ctx context.Context, id int64) (InteractionChunk, error) {
	return t.qtx.GetInteractionChunkByID(ctx, id)
}

func (t *TransactionImpl) GetInteractionChunks(ctx context.Context, interactionID pgtype.UUID) ([]InteractionChunk, error) {
	return t.qtx.GetInteractionChunks(ctx, interactionID)
}

func (t *TransactionImpl) GetInternalAttendees(ctx context.Context, activityLogID pgtype.UUID) ([]User, error) {
	return t.qtx.GetInternalAttendees(ctx, activityLogID)
}

func (t *TransactionImpl) GetLatestGmailEmailByIntegration(ctx context.Context, integrationID pgtype.UUID) (GetLatestGmailEmailByIntegrationRow, error) {
	return t.qtx.GetLatestGmailEmailByIntegration(ctx, integrationID)
}

func (t *TransactionImpl) GetOpportunityByID(ctx context.Context, id pgtype.UUID) (Opportunity, error) {
	return t.qtx.GetOpportunityByID(ctx, id)
}

func (t *TransactionImpl) GetOpportunityBySourceID(ctx context.Context, arg GetOpportunityBySourceIDParams) (Opportunity, error) {
	return t.qtx.GetOpportunityBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetOpportunityLineItemByID(ctx context.Context, id pgtype.UUID) (OpportunityLineItem, error) {
	return t.qtx.GetOpportunityLineItemByID(ctx, id)
}

func (t *TransactionImpl) GetOpportunityLineItemBySourceID(ctx context.Context, arg GetOpportunityLineItemBySourceIDParams) (OpportunityLineItem, error) {
	return t.qtx.GetOpportunityLineItemBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetOverdueTasks(ctx context.Context, limit int32) ([]GetOverdueTasksRow, error) {
	return t.qtx.GetOverdueTasks(ctx, limit)
}

func (t *TransactionImpl) GetPendingChunkJobs(ctx context.Context, arg GetPendingChunkJobsParams) ([]GetPendingChunkJobsRow, error) {
	return t.qtx.GetPendingChunkJobs(ctx, arg)
}

func (t *TransactionImpl) GetPortfolioSummary(ctx context.Context) (GetPortfolioSummaryRow, error) {
	return t.qtx.GetPortfolioSummary(ctx)
}

func (t *TransactionImpl) GetReceiveFields(ctx context.Context, objectName string) ([]FieldMapping, error) {
	return t.qtx.GetReceiveFields(ctx, objectName)
}

func (t *TransactionImpl) GetRecentGongCallsByCompany(ctx context.Context, arg GetRecentGongCallsByCompanyParams) ([]GetRecentGongCallsByCompanyRow, error) {
	return t.qtx.GetRecentGongCallsByCompany(ctx, arg)
}

func (t *TransactionImpl) GetRenewalsPipeline(ctx context.Context) ([]GetRenewalsPipelineRow, error) {
	return t.qtx.GetRenewalsPipeline(ctx)
}

func (t *TransactionImpl) GetSendFields(ctx context.Context, objectName string) ([]FieldMapping, error) {
	return t.qtx.GetSendFields(ctx, objectName)
}

func (t *TransactionImpl) GetSyncCursor(ctx context.Context, objectName string) (SyncCursor, error) {
	return t.qtx.GetSyncCursor(ctx, objectName)
}

func (t *TransactionImpl) GetTaskByAsanaGID(ctx context.Context, asanaGid pgtype.Text) (Task, error) {
	return t.qtx.GetTaskByAsanaGID(ctx, asanaGid)
}

func (t *TransactionImpl) GetTaskByID(ctx context.Context, id pgtype.UUID) (Task, error) {
	return t.qtx.GetTaskByID(ctx, id)
}

func (t *TransactionImpl) GetTaskBySourceID(ctx context.Context, arg GetTaskBySourceIDParams) (Task, error) {
	return t.qtx.GetTaskBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetTaskCommentByAsanaGID(ctx context.Context, asanaGid string) (TaskComment, error) {
	return t.qtx.GetTaskCommentByAsanaGID(ctx, asanaGid)
}

func (t *TransactionImpl) GetTasksDueThisWeek(ctx context.Context, limit int32) ([]GetTasksDueThisWeekRow, error) {
	return t.qtx.GetTasksDueThisWeek(ctx, limit)
}

func (t *TransactionImpl) GetTasksWithLocalChanges(ctx context.Context) ([]Task, error) {
	return t.qtx.GetTasksWithLocalChanges(ctx)
}

func (t *TransactionImpl) GetTicketByID(ctx context.Context, id pgtype.UUID) (GetTicketByIDRow, error) {
	return t.qtx.GetTicketByID(ctx, id)
}

func (t *TransactionImpl) GetTicketByZendeskID(ctx context.Context, ticketID string) (GetTicketByZendeskIDRow, error) {
	return t.qtx.GetTicketByZendeskID(ctx, ticketID)
}

func (t *TransactionImpl) GetUpcomingMeetings(ctx context.Context, limit int32) ([]GetUpcomingMeetingsRow, error) {
	return t.qtx.GetUpcomingMeetings(ctx, limit)
}

func (t *TransactionImpl) GetUpcomingRenewalsByCompany(ctx context.Context, companyID pgtype.UUID) ([]GetUpcomingRenewalsByCompanyRow, error) {
	return t.qtx.GetUpcomingRenewalsByCompany(ctx, companyID)
}

func (t *TransactionImpl) GetUpcomingRenewalsWithHealth(ctx context.Context, limit int32) ([]GetUpcomingRenewalsWithHealthRow, error) {
	return t.qtx.GetUpcomingRenewalsWithHealth(ctx, limit)
}

func (t *TransactionImpl) GetUserByEmail(ctx context.Context, email string) (User, error) {
	return t.qtx.GetUserByEmail(ctx, email)
}

func (t *TransactionImpl) GetUserByID(ctx context.Context, id pgtype.UUID) (User, error) {
	return t.qtx.GetUserByID(ctx, id)
}

func (t *TransactionImpl) GetUserByName(ctx context.Context, lower string) (User, error) {
	return t.qtx.GetUserByName(ctx, lower)
}

func (t *TransactionImpl) GetUserBySourceID(ctx context.Context, arg GetUserBySourceIDParams) (User, error) {
	return t.qtx.GetUserBySourceID(ctx, arg)
}

func (t *TransactionImpl) GetView(ctx context.Context, id pgtype.UUID) (View, error) {
	return t.qtx.GetView(ctx, id)
}

func (t *TransactionImpl) GetViewCategory(ctx context.Context, id pgtype.UUID) (ViewCategory, error) {
	return t.qtx.GetViewCategory(ctx, id)
}

func (t *TransactionImpl) GetZendeskSyncCursor(ctx context.Context, cursorType string) (ZendeskSyncCursor, error) {
	return t.qtx.GetZendeskSyncCursor(ctx, cursorType)
}

func (t *TransactionImpl) HybridSearchChunks(ctx context.Context, arg HybridSearchChunksParams) ([]HybridSearchChunksRow, error) {
	return t.qtx.HybridSearchChunks(ctx, arg)
}

func (t *TransactionImpl) LinkAssetToCompany(ctx context.Context, arg LinkAssetToCompanyParams) error {
	return t.qtx.LinkAssetToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkCalendarEventToCompany(ctx context.Context, arg LinkCalendarEventToCompanyParams) error {
	return t.qtx.LinkCalendarEventToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkEndUserToCompany(ctx context.Context, arg LinkEndUserToCompanyParams) error {
	return t.qtx.LinkEndUserToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkGmailEmailToCompany(ctx context.Context, arg LinkGmailEmailToCompanyParams) error {
	return t.qtx.LinkGmailEmailToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkGongCallToCompany(ctx context.Context, arg LinkGongCallToCompanyParams) error {
	return t.qtx.LinkGongCallToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkOpportunityLineItemToOpportunity(ctx context.Context, arg LinkOpportunityLineItemToOpportunityParams) error {
	return t.qtx.LinkOpportunityLineItemToOpportunity(ctx, arg)
}

func (t *TransactionImpl) LinkOpportunityToCompany(ctx context.Context, arg LinkOpportunityToCompanyParams) error {
	return t.qtx.LinkOpportunityToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkTaskToCompany(ctx context.Context, arg LinkTaskToCompanyParams) error {
	return t.qtx.LinkTaskToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkTicketToCompany(ctx context.Context, arg LinkTicketToCompanyParams) error {
	return t.qtx.LinkTicketToCompany(ctx, arg)
}

func (t *TransactionImpl) LinkTicketToCompanyByZendeskID(ctx context.Context, arg LinkTicketToCompanyByZendeskIDParams) error {
	return t.qtx.LinkTicketToCompanyByZendeskID(ctx, arg)
}

func (t *TransactionImpl) ListActiveGoogleIntegrations(ctx context.Context) ([]GoogleIntegration, error) {
	return t.qtx.ListActiveGoogleIntegrations(ctx)
}

func (t *TransactionImpl) ListActivityLogsByCompany(ctx context.Context, arg ListActivityLogsByCompanyParams) ([]ListActivityLogsByCompanyRow, error) {
	return t.qtx.ListActivityLogsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListActivityLogsForBackfill(ctx context.Context, arg ListActivityLogsForBackfillParams) ([]ListActivityLogsForBackfillRow, error) {
	return t.qtx.ListActivityLogsForBackfill(ctx, arg)
}

func (t *TransactionImpl) ListActivityTypes(ctx context.Context) ([]ActivityType, error) {
	return t.qtx.ListActivityTypes(ctx)
}

func (t *TransactionImpl) ListAllUsers(ctx context.Context) ([]User, error) {
	return t.qtx.ListAllUsers(ctx)
}

func (t *TransactionImpl) ListAllZendeskTickets(ctx context.Context, arg ListAllZendeskTicketsParams) ([]ListAllZendeskTicketsRow, error) {
	return t.qtx.ListAllZendeskTickets(ctx, arg)
}

func (t *TransactionImpl) ListAssets(ctx context.Context, arg ListAssetsParams) ([]Asset, error) {
	return t.qtx.ListAssets(ctx, arg)
}

func (t *TransactionImpl) ListAssetsByCompany(ctx context.Context, companyID pgtype.UUID) ([]Asset, error) {
	return t.qtx.ListAssetsByCompany(ctx, companyID)
}

func (t *TransactionImpl) ListAttendeesByEvent(ctx context.Context, eventID pgtype.UUID) ([]ListAttendeesByEventRow, error) {
	return t.qtx.ListAttendeesByEvent(ctx, eventID)
}

func (t *TransactionImpl) ListAuditLogs(ctx context.Context, arg ListAuditLogsParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogs(ctx, arg)
}

func (t *TransactionImpl) ListAuditLogsByAction(ctx context.Context, arg ListAuditLogsByActionParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogsByAction(ctx, arg)
}

func (t *TransactionImpl) ListAuditLogsByResource(ctx context.Context, arg ListAuditLogsByResourceParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogsByResource(ctx, arg)
}

func (t *TransactionImpl) ListAuditLogsByResourceType(ctx context.Context, arg ListAuditLogsByResourceTypeParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogsByResourceType(ctx, arg)
}

func (t *TransactionImpl) ListAuditLogsByUser(ctx context.Context, arg ListAuditLogsByUserParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogsByUser(ctx, arg)
}

func (t *TransactionImpl) ListAuditLogsFiltered(ctx context.Context, arg ListAuditLogsFilteredParams) ([]AuditLog, error) {
	return t.qtx.ListAuditLogsFiltered(ctx, arg)
}

func (t *TransactionImpl) ListCalendarEventsByCompany(ctx context.Context, arg ListCalendarEventsByCompanyParams) ([]ListCalendarEventsByCompanyRow, error) {
	return t.qtx.ListCalendarEventsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListCalendarEventsForBackfill(ctx context.Context, arg ListCalendarEventsForBackfillParams) ([]ListCalendarEventsForBackfillRow, error) {
	return t.qtx.ListCalendarEventsForBackfill(ctx, arg)
}

func (t *TransactionImpl) ListCalendarEventsByIntegration(ctx context.Context, arg ListCalendarEventsByIntegrationParams) ([]ListCalendarEventsByIntegrationRow, error) {
	return t.qtx.ListCalendarEventsByIntegration(ctx, arg)
}

func (t *TransactionImpl) ListCalendarEventsInRange(ctx context.Context, arg ListCalendarEventsInRangeParams) ([]ListCalendarEventsInRangeRow, error) {
	return t.qtx.ListCalendarEventsInRange(ctx, arg)
}

func (t *TransactionImpl) ListChunksWithoutEmbedding(ctx context.Context, limit int32) ([]InteractionChunk, error) {
	return t.qtx.ListChunksWithoutEmbedding(ctx, limit)
}

func (t *TransactionImpl) ListChunksWithoutEmbeddingByCompany(ctx context.Context, arg ListChunksWithoutEmbeddingByCompanyParams) ([]InteractionChunk, error) {
	return t.qtx.ListChunksWithoutEmbeddingByCompany(ctx, arg)
}

func (t *TransactionImpl) ListClosedTicketsByCompany(ctx context.Context, arg ListClosedTicketsByCompanyParams) ([]ListClosedTicketsByCompanyRow, error) {
	return t.qtx.ListClosedTicketsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListCommentsByTicket(ctx context.Context, ticketID pgtype.UUID) ([]ListCommentsByTicketRow, error) {
	return t.qtx.ListCommentsByTicket(ctx, ticketID)
}

func (t *TransactionImpl) ListCompanies(ctx context.Context, arg ListCompaniesParams) ([]Company, error) {
	return t.qtx.ListCompanies(ctx, arg)
}

func (t *TransactionImpl) ListCompanyDomains(ctx context.Context) ([]ListCompanyDomainsRow, error) {
	return t.qtx.ListCompanyDomains(ctx)
}

func (t *TransactionImpl) ListCompanyNameToID(ctx context.Context) ([]ListCompanyNameToIDRow, error) {
	return t.qtx.ListCompanyNameToID(ctx)
}

func (t *TransactionImpl) ListEndUsers(ctx context.Context, arg ListEndUsersParams) ([]EndUser, error) {
	return t.qtx.ListEndUsers(ctx, arg)
}

func (t *TransactionImpl) ListEndUsersByCompany(ctx context.Context, companyID pgtype.UUID) ([]EndUser, error) {
	return t.qtx.ListEndUsersByCompany(ctx, companyID)
}

func (t *TransactionImpl) ListEndUsersByCompanyWithActivityCounts(ctx context.Context, arg ListEndUsersByCompanyWithActivityCountsParams) ([]ListEndUsersByCompanyWithActivityCountsRow, error) {
	return t.qtx.ListEndUsersByCompanyWithActivityCounts(ctx, arg)
}

func (t *TransactionImpl) ListEventsByEndUser(ctx context.Context, arg ListEventsByEndUserParams) ([]ListEventsByEndUserRow, error) {
	return t.qtx.ListEventsByEndUser(ctx, arg)
}

func (t *TransactionImpl) ListGithubIssuesByCompanyID(ctx context.Context, arg ListGithubIssuesByCompanyIDParams) ([]GithubIssue, error) {
	return t.qtx.ListGithubIssuesByCompanyID(ctx, arg)
}

func (t *TransactionImpl) ListGmailEmailsByCompany(ctx context.Context, arg ListGmailEmailsByCompanyParams) ([]ListGmailEmailsByCompanyRow, error) {
	return t.qtx.ListGmailEmailsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListGmailEmailsByIntegration(ctx context.Context, arg ListGmailEmailsByIntegrationParams) ([]ListGmailEmailsByIntegrationRow, error) {
	return t.qtx.ListGmailEmailsByIntegration(ctx, arg)
}

func (t *TransactionImpl) ListGmailEmailsByThread(ctx context.Context, arg ListGmailEmailsByThreadParams) ([]ListGmailEmailsByThreadRow, error) {
	return t.qtx.ListGmailEmailsByThread(ctx, arg)
}

func (t *TransactionImpl) ListGmailEmailsForBackfill(ctx context.Context, arg ListGmailEmailsForBackfillParams) ([]ListGmailEmailsForBackfillRow, error) {
	return t.qtx.ListGmailEmailsForBackfill(ctx, arg)
}

func (t *TransactionImpl) ListGongCalls(ctx context.Context, arg ListGongCallsParams) ([]ListGongCallsRow, error) {
	return t.qtx.ListGongCalls(ctx, arg)
}

func (t *TransactionImpl) ListGongCallsByCompany(ctx context.Context, arg ListGongCallsByCompanyParams) ([]ListGongCallsByCompanyRow, error) {
	return t.qtx.ListGongCallsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListGongCallsForAISummarization(ctx context.Context, arg ListGongCallsForAISummarizationParams) ([]ListGongCallsForAISummarizationRow, error) {
	return t.qtx.ListGongCallsForAISummarization(ctx, arg)
}

func (t *TransactionImpl) ListGongCallsForBackfill(ctx context.Context, arg ListGongCallsForBackfillParams) ([]ListGongCallsForBackfillRow, error) {
	return t.qtx.ListGongCallsForBackfill(ctx, arg)
}

func (t *TransactionImpl) ListGongCallsWithoutCompanyID(ctx context.Context) ([]ListGongCallsWithoutCompanyIDRow, error) {
	return t.qtx.ListGongCallsWithoutCompanyID(ctx)
}

func (t *TransactionImpl) ListInteractionsByCompany(ctx context.Context, arg ListInteractionsByCompanyParams) ([]ListInteractionsByCompanyRow, error) {
	return t.qtx.ListInteractionsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListInteractionsByCompanySince(ctx context.Context, arg ListInteractionsByCompanySinceParams) ([]ListInteractionsByCompanySinceRow, error) {
	return t.qtx.ListInteractionsByCompanySince(ctx, arg)
}

func (t *TransactionImpl) ListInternalUserNames(ctx context.Context) ([]ListInternalUserNamesRow, error) {
	return t.qtx.ListInternalUserNames(ctx)
}

func (t *TransactionImpl) ListObjectsWithMappings(ctx context.Context) ([]string, error) {
	return t.qtx.ListObjectsWithMappings(ctx)
}

func (t *TransactionImpl) ListOpenGithubIssuesByCompanyID(ctx context.Context, arg ListOpenGithubIssuesByCompanyIDParams) ([]GithubIssue, error) {
	return t.qtx.ListOpenGithubIssuesByCompanyID(ctx, arg)
}

func (t *TransactionImpl) ListOpenTicketsByCompany(ctx context.Context, arg ListOpenTicketsByCompanyParams) ([]ListOpenTicketsByCompanyRow, error) {
	return t.qtx.ListOpenTicketsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListOpportunities(ctx context.Context, arg ListOpportunitiesParams) ([]Opportunity, error) {
	return t.qtx.ListOpportunities(ctx, arg)
}

func (t *TransactionImpl) ListOpportunitiesByCompany(ctx context.Context, companyID pgtype.UUID) ([]Opportunity, error) {
	return t.qtx.ListOpportunitiesByCompany(ctx, companyID)
}

func (t *TransactionImpl) ListOpportunityLineItems(ctx context.Context, arg ListOpportunityLineItemsParams) ([]OpportunityLineItem, error) {
	return t.qtx.ListOpportunityLineItems(ctx, arg)
}

func (t *TransactionImpl) ListOpportunityLineItemsByOpportunity(ctx context.Context, opportunityID pgtype.UUID) ([]OpportunityLineItem, error) {
	return t.qtx.ListOpportunityLineItemsByOpportunity(ctx, opportunityID)
}

func (t *TransactionImpl) ListOpportunityLineItemsByOpportunitySourceID(ctx context.Context, opportunitySourceID pgtype.Text) ([]OpportunityLineItem, error) {
	return t.qtx.ListOpportunityLineItemsByOpportunitySourceID(ctx, opportunitySourceID)
}

func (t *TransactionImpl) ListParticipantsByEmail(ctx context.Context, emailID pgtype.UUID) ([]ListParticipantsByEmailRow, error) {
	return t.qtx.ListParticipantsByEmail(ctx, emailID)
}

func (t *TransactionImpl) ListParticipantsByEndUser(ctx context.Context, arg ListParticipantsByEndUserParams) ([]ListParticipantsByEndUserRow, error) {
	return t.qtx.ListParticipantsByEndUser(ctx, arg)
}

func (t *TransactionImpl) ListParticipantsByEndUserForEmails(ctx context.Context, arg ListParticipantsByEndUserForEmailsParams) ([]ListParticipantsByEndUserForEmailsRow, error) {
	return t.qtx.ListParticipantsByEndUserForEmails(ctx, arg)
}

func (t *TransactionImpl) ListParticipantsByGongCall(ctx context.Context, gongCallID pgtype.UUID) ([]ListParticipantsByGongCallRow, error) {
	return t.qtx.ListParticipantsByGongCall(ctx, gongCallID)
}

func (t *TransactionImpl) ListProcessedGongCallIDs(ctx context.Context, startedAt pgtype.Timestamptz) ([]string, error) {
	return t.qtx.ListProcessedGongCallIDs(ctx, startedAt)
}

func (t *TransactionImpl) ListSyncCursors(ctx context.Context) ([]SyncCursor, error) {
	return t.qtx.ListSyncCursors(ctx)
}

func (t *TransactionImpl) ListTaskComments(ctx context.Context, taskID pgtype.UUID) ([]TaskComment, error) {
	return t.qtx.ListTaskComments(ctx, taskID)
}

func (t *TransactionImpl) ListTasks(ctx context.Context, arg ListTasksParams) ([]Task, error) {
	return t.qtx.ListTasks(ctx, arg)
}

func (t *TransactionImpl) ListTasksByCompany(ctx context.Context, companyID pgtype.UUID) ([]Task, error) {
	return t.qtx.ListTasksByCompany(ctx, companyID)
}

func (t *TransactionImpl) ListTasksByCompanyWithDetails(ctx context.Context, arg ListTasksByCompanyWithDetailsParams) ([]ListTasksByCompanyWithDetailsRow, error) {
	return t.qtx.ListTasksByCompanyWithDetails(ctx, arg)
}

func (t *TransactionImpl) ListTicketsByCompany(ctx context.Context, arg ListTicketsByCompanyParams) ([]ListTicketsByCompanyRow, error) {
	return t.qtx.ListTicketsByCompany(ctx, arg)
}

func (t *TransactionImpl) ListUpcomingCalendarEvents(ctx context.Context, arg ListUpcomingCalendarEventsParams) ([]ListUpcomingCalendarEventsRow, error) {
	return t.qtx.ListUpcomingCalendarEvents(ctx, arg)
}

func (t *TransactionImpl) ListUsers(ctx context.Context, arg ListUsersParams) ([]User, error) {
	return t.qtx.ListUsers(ctx, arg)
}

func (t *TransactionImpl) ListViewCategories(ctx context.Context, entityType string) ([]ViewCategory, error) {
	return t.qtx.ListViewCategories(ctx, entityType)
}

func (t *TransactionImpl) ListViews(ctx context.Context, entityType string) ([]View, error) {
	return t.qtx.ListViews(ctx, entityType)
}

func (t *TransactionImpl) ListViewsForUser(ctx context.Context, arg ListViewsForUserParams) ([]View, error) {
	return t.qtx.ListViewsForUser(ctx, arg)
}

func (t *TransactionImpl) ListZendeskCommentsForBackfill(ctx context.Context, arg ListZendeskCommentsForBackfillParams) ([]ListZendeskCommentsForBackfillRow, error) {
	return t.qtx.ListZendeskCommentsForBackfill(ctx, arg)
}

func (t *TransactionImpl) MarkCalendarEventCancelled(ctx context.Context, eventID string) error {
	return t.qtx.MarkCalendarEventCancelled(ctx, eventID)
}

func (t *TransactionImpl) MarkChunkJobComplete(ctx context.Context, id int64) error {
	return t.qtx.MarkChunkJobComplete(ctx, id)
}

func (t *TransactionImpl) MoveViewToCategory(ctx context.Context, arg MoveViewToCategoryParams) error {
	return t.qtx.MoveViewToCategory(ctx, arg)
}

func (t *TransactionImpl) RemoveExternalAttendee(ctx context.Context, arg RemoveExternalAttendeeParams) error {
	return t.qtx.RemoveExternalAttendee(ctx, arg)
}

func (t *TransactionImpl) RemoveInternalAttendee(ctx context.Context, arg RemoveInternalAttendeeParams) error {
	return t.qtx.RemoveInternalAttendee(ctx, arg)
}

func (t *TransactionImpl) ResetAllSyncCursors(ctx context.Context) error {
	return t.qtx.ResetAllSyncCursors(ctx)
}

func (t *TransactionImpl) ResetSyncCursor(ctx context.Context, objectName string) error {
	return t.qtx.ResetSyncCursor(ctx, objectName)
}

func (t *TransactionImpl) ResetZendeskSyncCursor(ctx context.Context, cursorType string) error {
	return t.qtx.ResetZendeskSyncCursor(ctx, cursorType)
}

func (t *TransactionImpl) SearchActivityLogsByCompany(ctx context.Context, arg SearchActivityLogsByCompanyParams) ([]SearchActivityLogsByCompanyRow, error) {
	return t.qtx.SearchActivityLogsByCompany(ctx, arg)
}

func (t *TransactionImpl) SearchCalendarEventsByAttendeeEmail(ctx context.Context, arg SearchCalendarEventsByAttendeeEmailParams) ([]SearchCalendarEventsByAttendeeEmailRow, error) {
	return t.qtx.SearchCalendarEventsByAttendeeEmail(ctx, arg)
}

func (t *TransactionImpl) SearchCalendarEventsByCompany(ctx context.Context, arg SearchCalendarEventsByCompanyParams) ([]SearchCalendarEventsByCompanyRow, error) {
	return t.qtx.SearchCalendarEventsByCompany(ctx, arg)
}

func (t *TransactionImpl) SearchChunksByFTS(ctx context.Context, arg SearchChunksByFTSParams) ([]SearchChunksByFTSRow, error) {
	return t.qtx.SearchChunksByFTS(ctx, arg)
}

func (t *TransactionImpl) SearchChunksByFTSWithSourceType(ctx context.Context, arg SearchChunksByFTSWithSourceTypeParams) ([]SearchChunksByFTSWithSourceTypeRow, error) {
	return t.qtx.SearchChunksByFTSWithSourceType(ctx, arg)
}

func (t *TransactionImpl) SearchCommentsByTicket(ctx context.Context, arg SearchCommentsByTicketParams) ([]SearchCommentsByTicketRow, error) {
	return t.qtx.SearchCommentsByTicket(ctx, arg)
}

func (t *TransactionImpl) SearchCompanies(ctx context.Context, arg SearchCompaniesParams) ([]Company, error) {
	return t.qtx.SearchCompanies(ctx, arg)
}

func (t *TransactionImpl) SearchEndUsers(ctx context.Context, arg SearchEndUsersParams) ([]SearchEndUsersRow, error) {
	return t.qtx.SearchEndUsers(ctx, arg)
}

func (t *TransactionImpl) SearchGmailEmailsByCompany(ctx context.Context, arg SearchGmailEmailsByCompanyParams) ([]SearchGmailEmailsByCompanyRow, error) {
	return t.qtx.SearchGmailEmailsByCompany(ctx, arg)
}

func (t *TransactionImpl) SearchGmailEmailsByFromAddress(ctx context.Context, arg SearchGmailEmailsByFromAddressParams) ([]SearchGmailEmailsByFromAddressRow, error) {
	return t.qtx.SearchGmailEmailsByFromAddress(ctx, arg)
}

func (t *TransactionImpl) SearchGongCallsByCompany(ctx context.Context, arg SearchGongCallsByCompanyParams) ([]SearchGongCallsByCompanyRow, error) {
	return t.qtx.SearchGongCallsByCompany(ctx, arg)
}

func (t *TransactionImpl) SearchOpportunities(ctx context.Context, arg SearchOpportunitiesParams) ([]SearchOpportunitiesRow, error) {
	return t.qtx.SearchOpportunities(ctx, arg)
}

func (t *TransactionImpl) SearchTicketsByCompany(ctx context.Context, arg SearchTicketsByCompanyParams) ([]SearchTicketsByCompanyRow, error) {
	return t.qtx.SearchTicketsByCompany(ctx, arg)
}

func (t *TransactionImpl) SetSyncCursor(ctx context.Context, arg SetSyncCursorParams) (SyncCursor, error) {
	return t.qtx.SetSyncCursor(ctx, arg)
}

func (t *TransactionImpl) SetViewAsDefault(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.SetViewAsDefault(ctx, id)
}

func (t *TransactionImpl) SetViewPinned(ctx context.Context, arg SetViewPinnedParams) error {
	return t.qtx.SetViewPinned(ctx, arg)
}

func (t *TransactionImpl) UpdateActivityLog(ctx context.Context, arg UpdateActivityLogParams) (UpdateActivityLogRow, error) {
	return t.qtx.UpdateActivityLog(ctx, arg)
}

func (t *TransactionImpl) UpdateActivityType(ctx context.Context, arg UpdateActivityTypeParams) (ActivityType, error) {
	return t.qtx.UpdateActivityType(ctx, arg)
}

func (t *TransactionImpl) UpdateCalendarLastSyncAt(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.UpdateCalendarLastSyncAt(ctx, id)
}

func (t *TransactionImpl) UpdateCalendarSyncCursor(ctx context.Context, arg UpdateCalendarSyncCursorParams) error {
	return t.qtx.UpdateCalendarSyncCursor(ctx, arg)
}

func (t *TransactionImpl) UpdateChunkEmbedding(ctx context.Context, arg UpdateChunkEmbeddingParams) error {
	return t.qtx.UpdateChunkEmbedding(ctx, arg)
}

func (t *TransactionImpl) UpdateChunkJobStatus(ctx context.Context, arg UpdateChunkJobStatusParams) error {
	return t.qtx.UpdateChunkJobStatus(ctx, arg)
}

func (t *TransactionImpl) UpdateCompanyField(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.UpdateCompanyField(ctx, id)
}

func (t *TransactionImpl) UpdateFieldDescription(ctx context.Context, arg UpdateFieldDescriptionParams) (FieldMapping, error) {
	return t.qtx.UpdateFieldDescription(ctx, arg)
}

func (t *TransactionImpl) UpdateFieldDirection(ctx context.Context, arg UpdateFieldDirectionParams) (FieldMapping, error) {
	return t.qtx.UpdateFieldDirection(ctx, arg)
}

func (t *TransactionImpl) UpdateGmailLastSyncAt(ctx context.Context, id pgtype.UUID) error {
	return t.qtx.UpdateGmailLastSyncAt(ctx, id)
}

func (t *TransactionImpl) UpdateGmailSyncCursor(ctx context.Context, arg UpdateGmailSyncCursorParams) error {
	return t.qtx.UpdateGmailSyncCursor(ctx, arg)
}

func (t *TransactionImpl) UpdateGongCallAISummary(ctx context.Context, arg UpdateGongCallAISummaryParams) error {
	return t.qtx.UpdateGongCallAISummary(ctx, arg)
}

func (t *TransactionImpl) UpdateGongCallSyncCursor(ctx context.Context, arg UpdateGongCallSyncCursorParams) error {
	return t.qtx.UpdateGongCallSyncCursor(ctx, arg)
}

func (t *TransactionImpl) UpdateGoogleIntegrationTokens(ctx context.Context, arg UpdateGoogleIntegrationTokensParams) (GoogleIntegration, error) {
	return t.qtx.UpdateGoogleIntegrationTokens(ctx, arg)
}

func (t *TransactionImpl) UpdateTaskAsanaGID(ctx context.Context, arg UpdateTaskAsanaGIDParams) error {
	return t.qtx.UpdateTaskAsanaGID(ctx, arg)
}

func (t *TransactionImpl) UpdateTaskStatus(ctx context.Context, arg UpdateTaskStatusParams) (Task, error) {
	return t.qtx.UpdateTaskStatus(ctx, arg)
}

func (t *TransactionImpl) UpdateUserLastLogin(ctx context.Context, arg UpdateUserLastLoginParams) error {
	return t.qtx.UpdateUserLastLogin(ctx, arg)
}

func (t *TransactionImpl) UpdateUserRole(ctx context.Context, arg UpdateUserRoleParams) (User, error) {
	return t.qtx.UpdateUserRole(ctx, arg)
}

func (t *TransactionImpl) UpdateView(ctx context.Context, arg UpdateViewParams) (View, error) {
	return t.qtx.UpdateView(ctx, arg)
}

func (t *TransactionImpl) UpdateViewCategory(ctx context.Context, arg UpdateViewCategoryParams) (ViewCategory, error) {
	return t.qtx.UpdateViewCategory(ctx, arg)
}

func (t *TransactionImpl) UpdateViewCategoryOrder(ctx context.Context, arg UpdateViewCategoryOrderParams) error {
	return t.qtx.UpdateViewCategoryOrder(ctx, arg)
}

func (t *TransactionImpl) UpdateViewFull(ctx context.Context, arg UpdateViewFullParams) (View, error) {
	return t.qtx.UpdateViewFull(ctx, arg)
}

func (t *TransactionImpl) UpdateZendeskSyncCursor(ctx context.Context, arg UpdateZendeskSyncCursorParams) error {
	return t.qtx.UpdateZendeskSyncCursor(ctx, arg)
}

func (t *TransactionImpl) UpsertAsset(ctx context.Context, arg UpsertAssetParams) (Asset, error) {
	return t.qtx.UpsertAsset(ctx, arg)
}

func (t *TransactionImpl) UpsertCalendarEvent(ctx context.Context, arg UpsertCalendarEventParams) (UpsertCalendarEventRow, error) {
	return t.qtx.UpsertCalendarEvent(ctx, arg)
}

func (t *TransactionImpl) UpsertCalendarEventAttendee(ctx context.Context, arg UpsertCalendarEventAttendeeParams) (CalendarEventAttendee, error) {
	return t.qtx.UpsertCalendarEventAttendee(ctx, arg)
}

func (t *TransactionImpl) UpsertCompany(ctx context.Context, arg UpsertCompanyParams) (Company, error) {
	return t.qtx.UpsertCompany(ctx, arg)
}

func (t *TransactionImpl) UpsertEndUser(ctx context.Context, arg UpsertEndUserParams) (EndUser, error) {
	return t.qtx.UpsertEndUser(ctx, arg)
}

func (t *TransactionImpl) UpsertFieldMapping(ctx context.Context, arg UpsertFieldMappingParams) (FieldMapping, error) {
	return t.qtx.UpsertFieldMapping(ctx, arg)
}

func (t *TransactionImpl) UpsertGithubIssue(ctx context.Context, arg UpsertGithubIssueParams) (GithubIssue, error) {
	return t.qtx.UpsertGithubIssue(ctx, arg)
}

func (t *TransactionImpl) UpsertGmailEmail(ctx context.Context, arg UpsertGmailEmailParams) (UpsertGmailEmailRow, error) {
	return t.qtx.UpsertGmailEmail(ctx, arg)
}

func (t *TransactionImpl) UpsertGmailEmailParticipant(ctx context.Context, arg UpsertGmailEmailParticipantParams) (GmailEmailParticipant, error) {
	return t.qtx.UpsertGmailEmailParticipant(ctx, arg)
}

func (t *TransactionImpl) UpsertGongCall(ctx context.Context, arg UpsertGongCallParams) (UpsertGongCallRow, error) {
	return t.qtx.UpsertGongCall(ctx, arg)
}

func (t *TransactionImpl) UpsertGongCallParticipant(ctx context.Context, arg UpsertGongCallParticipantParams) (GongCallParticipant, error) {
	return t.qtx.UpsertGongCallParticipant(ctx, arg)
}

func (t *TransactionImpl) UpsertInteraction(ctx context.Context, arg UpsertInteractionParams) (Interaction, error) {
	return t.qtx.UpsertInteraction(ctx, arg)
}

func (t *TransactionImpl) UpsertInteractionChunk(ctx context.Context, arg UpsertInteractionChunkParams) (UpsertInteractionChunkRow, error) {
	return t.qtx.UpsertInteractionChunk(ctx, arg)
}

func (t *TransactionImpl) UpsertOpportunity(ctx context.Context, arg UpsertOpportunityParams) (Opportunity, error) {
	return t.qtx.UpsertOpportunity(ctx, arg)
}

func (t *TransactionImpl) UpsertOpportunityLineItem(ctx context.Context, arg UpsertOpportunityLineItemParams) (OpportunityLineItem, error) {
	return t.qtx.UpsertOpportunityLineItem(ctx, arg)
}

func (t *TransactionImpl) UpsertSyncCursor(ctx context.Context, arg UpsertSyncCursorParams) (SyncCursor, error) {
	return t.qtx.UpsertSyncCursor(ctx, arg)
}

func (t *TransactionImpl) UpsertTask(ctx context.Context, arg UpsertTaskParams) (Task, error) {
	return t.qtx.UpsertTask(ctx, arg)
}

func (t *TransactionImpl) UpsertTaskComment(ctx context.Context, arg UpsertTaskCommentParams) (TaskComment, error) {
	return t.qtx.UpsertTaskComment(ctx, arg)
}

func (t *TransactionImpl) UpsertTaskFromAsana(ctx context.Context, arg UpsertTaskFromAsanaParams) (Task, error) {
	return t.qtx.UpsertTaskFromAsana(ctx, arg)
}

func (t *TransactionImpl) UpsertUser(ctx context.Context, arg UpsertUserParams) (User, error) {
	return t.qtx.UpsertUser(ctx, arg)
}

func (t *TransactionImpl) UpsertUserFromSalesforce(ctx context.Context, arg UpsertUserFromSalesforceParams) (User, error) {
	return t.qtx.UpsertUserFromSalesforce(ctx, arg)
}

func (t *TransactionImpl) UpsertZendeskComment(ctx context.Context, arg UpsertZendeskCommentParams) (UpsertZendeskCommentRow, error) {
	return t.qtx.UpsertZendeskComment(ctx, arg)
}

func (t *TransactionImpl) UpsertZendeskTicket(ctx context.Context, arg UpsertZendeskTicketParams) (UpsertZendeskTicketRow, error) {
	return t.qtx.UpsertZendeskTicket(ctx, arg)
}

func (t *TransactionImpl) VectorSearchChunks(ctx context.Context, arg VectorSearchChunksParams) ([]VectorSearchChunksRow, error) {
	return t.qtx.VectorSearchChunks(ctx, arg)
}
