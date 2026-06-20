package api

import (
	"encoding/json"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/api/docs"
	"github.com/solo-io/customer360/internal/audit"
	"github.com/solo-io/customer360/internal/db"
)

// Ensure docs package is imported for swagger annotations
var _ = docs.ErrorResponse{}

// ContactDetailResponse represents a contact with company info
type ContactDetailResponse struct {
	ID           string                 `json:"id"`
	FirstName    *string                `json:"firstName"`
	LastName     *string                `json:"lastName"`
	Email        *string                `json:"email"`
	Phone        *string                `json:"phone"`
	Title        *string                `json:"title"`
	Company      *CompanyBrief          `json:"company"`
	CreatedAt    string                 `json:"createdAt"`
	UpdatedAt    string                 `json:"updatedAt"`
	CustomFields map[string]interface{} `json:"customFields"`
}

// CompanyBrief is a minimal company reference
type CompanyBrief struct {
	ID   string  `json:"id"`
	Name *string `json:"name"`
}

// ContactActivityResponse represents an activity for the contact activity feed
type ContactActivityResponse struct {
	ID          string                 `json:"id"`
	Type        string                 `json:"type"` // email, call, meeting
	Title       string                 `json:"title"`
	Description *string                `json:"description"`
	Timestamp   time.Time              `json:"timestamp"`
	Metadata    map[string]interface{} `json:"metadata"`
}

// handleGetContact returns a contact by ID with company info
//
//	@Summary		Get contact
//	@Description	Returns a contact (end user) by ID with associated company information and custom fields.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id	path		string	true	"Contact ID (UUID)"
//	@Success		200	{object}	ContactDetailResponse
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid contact ID"
//	@Failure		404	{object}	docs.ErrorResponse	"Contact not found"
//	@Router			/contacts/{id} [get]
func (s *Server) handleGetContact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	// Fetch the end user
	endUser, err := s.queries.GetEndUserByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	// Build response
	response := ContactDetailResponse{
		ID:        uuidToString(endUser.ID),
		FirstName: textToPtr(endUser.FirstName),
		LastName:  textToPtr(endUser.LastName),
		Email:     textToPtr(endUser.Email),
		Phone:     textToPtr(endUser.Phone),
		Title:     textToPtr(endUser.Title),
	}

	if endUser.CreatedAt.Valid {
		response.CreatedAt = endUser.CreatedAt.Time.Format(time.RFC3339)
	}
	if endUser.UpdatedAt.Valid {
		response.UpdatedAt = endUser.UpdatedAt.Time.Format(time.RFC3339)
	}

	if endUser.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(endUser.CustomFields, &cf); err == nil {
			response.CustomFields = cf
		}
	}

	// Fetch company if linked
	if endUser.CompanyID.Valid {
		company, err := s.queries.GetCompanyByID(ctx, endUser.CompanyID)
		if err == nil {
			response.Company = &CompanyBrief{
				ID:   uuidToString(company.ID),
				Name: textToPtr(company.Name),
			}
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// UpdateEndUserRequest represents a request to update a contact.
// Only fields present in the request body are updated. firstName/lastName/email/title/phone
// are written to Salesforce (the system of record) and mirrored locally; customFields are
// merged into the local JSONB only.
type UpdateEndUserRequest struct {
	FirstName    *string                `json:"firstName,omitempty"`
	LastName     *string                `json:"lastName,omitempty"`
	Email        *string                `json:"email,omitempty"`
	Title        *string                `json:"title,omitempty"`
	Phone        *string                `json:"phone,omitempty"`
	CustomFields map[string]interface{} `json:"customFields,omitempty"`
}

// handleUpdateEndUser updates a contact (partial update)
//
//	@Summary		Update contact
//	@Description	Partially updates a contact (end user). Supports updating custom fields with deep merge semantics.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string				true	"Contact ID (UUID)"
//	@Param			request	body		UpdateEndUserRequest	true	"Fields to update"
//	@Success		200		{object}	ContactDetailResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid contact ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Contact not found"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/contacts/{id} [patch]
func (s *Server) handleUpdateEndUser(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	var req UpdateEndUserRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Get existing contact
	endUser, err := s.queries.GetEndUserByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	// Execute base-field updates if any (firstName/lastName/email/title/phone).
	// Salesforce is the system of record, so write there first.
	baseChange := req.FirstName != nil || req.LastName != nil || req.Email != nil ||
		req.Title != nil || req.Phone != nil
	if baseChange {
		if endUser.Source != "salesforce" || endUser.SourceID == "" {
			s.errorResponse(w, http.StatusBadRequest, "contact is not a salesforce record")
			return
		}
		if s.sfClient == nil {
			s.errorResponse(w, http.StatusInternalServerError, "salesforce client not configured")
			return
		}
		// LastName is required on the SF Contact object — reject explicit blank.
		if req.LastName != nil && strings.TrimSpace(*req.LastName) == "" {
			s.errorResponse(w, http.StatusBadRequest, "lastName cannot be empty")
			return
		}
		if req.Email != nil && strings.TrimSpace(*req.Email) == "" {
			s.errorResponse(w, http.StatusBadRequest, "email cannot be empty")
			return
		}

		sfFields := map[string]interface{}{}
		if req.FirstName != nil {
			sfFields["FirstName"] = *req.FirstName
		}
		if req.LastName != nil {
			sfFields["LastName"] = *req.LastName
		}
		if req.Email != nil {
			sfFields["Email"] = *req.Email
		}
		if req.Title != nil {
			sfFields["Title"] = *req.Title
		}
		if req.Phone != nil {
			sfFields["Phone"] = *req.Phone
		}
		if err := s.sfClient.UpdateRecord(ctx, "Contact", endUser.SourceID, sfFields); err != nil {
			s.logger.Error("failed to update contact in salesforce", "error", err, "contactID", id)
			s.errorResponse(w, http.StatusBadGateway, "failed to update salesforce: "+err.Error())
			return
		}

		params := db.UpdateEndUserBaseFieldsParams{ID: uuid}
		if req.FirstName != nil {
			params.FirstName = pgtype.Text{String: *req.FirstName, Valid: true}
		}
		if req.LastName != nil {
			params.LastName = pgtype.Text{String: *req.LastName, Valid: true}
		}
		if req.Email != nil {
			params.Email = pgtype.Text{String: *req.Email, Valid: true}
		}
		if req.Title != nil {
			params.Title = pgtype.Text{String: *req.Title, Valid: true}
		}
		if req.Phone != nil {
			params.Phone = pgtype.Text{String: *req.Phone, Valid: true}
		}
		if _, err := s.queries.UpdateEndUserBaseFields(ctx, params); err != nil {
			s.logger.Error("salesforce updated but local mirror failed", "error", err, "contactID", id)
			s.errorResponse(w, http.StatusInternalServerError, "salesforce updated but local mirror failed")
			return
		}
	}

	// Execute custom field updates if any (deep merge)
	if req.CustomFields != nil {
		cfJSON, _ := json.Marshal(req.CustomFields)
		_, err = s.queries.UpdateEndUserCustomFields(ctx, db.UpdateEndUserCustomFieldsParams{
			ID:           uuid,
			CustomFields: cfJSON,
		})
		if err != nil {
			s.logger.Error("failed to update custom fields", "error", err)
			s.errorResponse(w, http.StatusInternalServerError, "failed to update custom fields")
			return
		}
	}

	// Fetch updated contact
	endUser, err = s.queries.GetEndUserByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch updated contact")
		return
	}

	// Audit log
	user := getUserFromContext(ctx)
	if user != nil {
		name := ""
		if endUser.FirstName.Valid {
			name = endUser.FirstName.String
		}
		if endUser.LastName.Valid {
			if name != "" {
				name += " "
			}
			name += endUser.LastName.String
		}
		details := map[string]interface{}{}
		if req.FirstName != nil {
			details["firstName"] = *req.FirstName
		}
		if req.LastName != nil {
			details["lastName"] = *req.LastName
		}
		if req.Email != nil {
			details["email"] = *req.Email
		}
		if req.Title != nil {
			details["title"] = *req.Title
		}
		if req.Phone != nil {
			details["phone"] = *req.Phone
		}
		if req.CustomFields != nil {
			details["customFields"] = req.CustomFields
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "contact",
			ResourceID:   id,
			ResourceName: name,
			Details:      details,
			Request:      r,
		})
	}

	// Build response (reusing ContactDetailResponse)
	response := ContactDetailResponse{
		ID:        uuidToString(endUser.ID),
		FirstName: textToPtr(endUser.FirstName),
		LastName:  textToPtr(endUser.LastName),
		Email:     textToPtr(endUser.Email),
		Phone:     textToPtr(endUser.Phone),
		Title:     textToPtr(endUser.Title),
	}

	if endUser.CreatedAt.Valid {
		response.CreatedAt = endUser.CreatedAt.Time.Format(time.RFC3339)
	}
	if endUser.UpdatedAt.Valid {
		response.UpdatedAt = endUser.UpdatedAt.Time.Format(time.RFC3339)
	}

	if endUser.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(endUser.CustomFields, &cf); err == nil {
			response.CustomFields = cf
		}
	}

	s.jsonResponse(w, http.StatusOK, response)
}

// UpdateSupportContactsRequest is a partial update of the six support-contact flags.
// Each field is optional; only provided fields are written.
type UpdateSupportContactsRequest struct {
	GlooMeshSupportContact      *bool `json:"glooMeshSupportContact,omitempty"`
	GlooEdgeSupportContact      *bool `json:"glooEdgeSupportContact,omitempty"`
	FipsSupportContact          *bool `json:"fipsSupportContact,omitempty"`
	AgentgatewaySupportContact  *bool `json:"agentgatewaySupportContact,omitempty"`
	KagentSupportContact        *bool `json:"kagentSupportContact,omitempty"`
	AgentregistrySupportContact *bool `json:"agentregistrySupportContact,omitempty"`
}

// handleUpdateContactSupportContacts toggles a contact's support-contact flags in
// Salesforce and mirrors the change locally. Only fields present in the request body
// are updated. The Gloo Mesh/Edge/FIPS flags map to dedicated columns; the
// agentgateway/kagent/agentregistry flags live in the custom_fields JSONB.
//
//	@Summary		Update contact support-contact flags
//	@Description	Updates one or more of the six support-contact boolean flags on a contact, writing to Salesforce and mirroring locally.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string							true	"Contact ID (UUID)"
//	@Param			request	body		UpdateSupportContactsRequest	true	"Flags to update"
//	@Success		200		{object}	ContactDetailResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid contact ID or request body"
//	@Failure		404		{object}	docs.ErrorResponse	"Contact not found"
//	@Failure		502		{object}	docs.ErrorResponse	"Salesforce update failed"
//	@Router			/contacts/{id}/support-contacts [patch]
func (s *Server) handleUpdateContactSupportContacts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	var req UpdateSupportContactsRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	endUser, err := s.queries.GetEndUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	if endUser.Source != "salesforce" || endUser.SourceID == "" {
		s.errorResponse(w, http.StatusBadRequest, "contact is not a salesforce record")
		return
	}

	// Collect the (jsonKey -> *bool) pairs that were actually supplied.
	supplied := map[string]*bool{
		"glooMeshSupportContact":      req.GlooMeshSupportContact,
		"glooEdgeSupportContact":      req.GlooEdgeSupportContact,
		"fipsSupportContact":          req.FipsSupportContact,
		"agentgatewaySupportContact":  req.AgentgatewaySupportContact,
		"kagentSupportContact":        req.KagentSupportContact,
		"agentregistrySupportContact": req.AgentregistrySupportContact,
	}
	sfFields := map[string]interface{}{}
	cfPatch := map[string]interface{}{}
	for jsonKey, v := range supplied {
		if v == nil {
			continue
		}
		sfFields[supportContactSFFields[jsonKey]] = *v
		cfPatch[supportContactJSONBKeys[jsonKey]] = *v
	}
	if len(sfFields) == 0 {
		s.errorResponse(w, http.StatusBadRequest, "no support-contact fields supplied")
		return
	}

	// Write to Salesforce first; if SF rejects we don't want a local/SF drift.
	if s.sfClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "salesforce client not configured")
		return
	}
	if err := s.sfClient.UpdateRecord(ctx, "Contact", endUser.SourceID, sfFields); err != nil {
		s.logger.Error("failed to update support-contact fields in salesforce", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusBadGateway, "failed to update salesforce: "+err.Error())
		return
	}

	// Mirror locally.
	cfJSON, _ := json.Marshal(cfPatch)
	params := db.UpdateEndUserSupportContactsParams{
		ID:                id,
		CustomFieldsPatch: cfJSON,
	}
	if req.GlooEdgeSupportContact != nil {
		params.GlooEdgeSupportContact = pgtype.Bool{Bool: *req.GlooEdgeSupportContact, Valid: true}
	}
	if req.GlooMeshSupportContact != nil {
		params.GlooMeshSupportContact = pgtype.Bool{Bool: *req.GlooMeshSupportContact, Valid: true}
	}
	if req.FipsSupportContact != nil {
		params.FipsSupportContact = pgtype.Bool{Bool: *req.FipsSupportContact, Valid: true}
	}
	updated, err := s.queries.UpdateEndUserSupportContacts(ctx, params)
	if err != nil {
		s.logger.Error("salesforce updated but local mirror failed", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "salesforce updated but local mirror failed")
		return
	}

	if user := getUserFromContext(ctx); user != nil {
		name := ""
		if updated.FirstName.Valid {
			name = updated.FirstName.String
		}
		if updated.LastName.Valid {
			if name != "" {
				name += " "
			}
			name += updated.LastName.String
		}
		details := map[string]interface{}{}
		for jsonKey, v := range supplied {
			if v != nil {
				details[jsonKey] = *v
			}
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "contact",
			ResourceID:   idStr,
			ResourceName: name,
			Details:      details,
			Request:      r,
		})
	}

	// Build response (reusing ContactDetailResponse for parity with handleUpdateEndUser).
	response := ContactDetailResponse{
		ID:        uuidToString(updated.ID),
		FirstName: textToPtr(updated.FirstName),
		LastName:  textToPtr(updated.LastName),
		Email:     textToPtr(updated.Email),
		Phone:     textToPtr(updated.Phone),
		Title:     textToPtr(updated.Title),
	}
	if updated.CreatedAt.Valid {
		response.CreatedAt = updated.CreatedAt.Time.Format(time.RFC3339)
	}
	if updated.UpdatedAt.Valid {
		response.UpdatedAt = updated.UpdatedAt.Time.Format(time.RFC3339)
	}
	if updated.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(updated.CustomFields, &cf); err == nil {
			response.CustomFields = cf
		}
	}
	s.jsonResponse(w, http.StatusOK, response)
}

// handleArchiveContact archives a contact by writing invalid lead status to Salesforce.
//
//	@Summary		Archive contact
//	@Description	Marks a Salesforce-sourced contact as archived. Sets Lead_Status__c to "Invalid" and Nurture_Status__c (labeled "Disposition" in the SFDC UI) to "No longer at company" in Salesforce, then mirrors the change locally. Idempotent: a 200 is returned if the contact is already archived.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Param			id	path	string	true	"Contact ID (UUID)"
//	@Success		200	{object}	map[string]bool
//	@Failure		400	{object}	docs.ErrorResponse	"Invalid ID or non-Salesforce contact"
//	@Failure		404	{object}	docs.ErrorResponse	"Contact not found"
//	@Failure		502	{object}	docs.ErrorResponse	"Salesforce update failed"
//	@Router			/contacts/{id}/archive [post]
func (s *Server) handleArchiveContact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	idStr := r.PathValue("id")

	id, err := parseUUID(idStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	endUser, err := s.queries.GetEndUserByID(ctx, id)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	if endUser.Source != "salesforce" || endUser.SourceID == "" {
		s.errorResponse(w, http.StatusBadRequest, "contact is not a salesforce record")
		return
	}

	// Idempotency: if already archived, return success without touching SF or DB.
	if endUser.LeadStatus.Valid && endUser.LeadStatus.String == "Invalid" &&
		endUser.Disposition.Valid && endUser.Disposition.String == "No longer at company" {
		s.jsonResponse(w, http.StatusOK, map[string]bool{"archived": true})
		return
	}

	if s.sfClient == nil {
		s.errorResponse(w, http.StatusBadGateway, "salesforce client not configured")
		return
	}

	fields := map[string]interface{}{
		"Lead_Status__c":    "Invalid",
		"Nurture_Status__c": "No longer at company",
	}
	if err := s.sfClient.UpdateRecord(ctx, "Contact", endUser.SourceID, fields); err != nil {
		s.logger.Error("failed to archive contact in salesforce", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusBadGateway, "failed to update salesforce: "+err.Error())
		return
	}

	if err := s.queries.ArchiveEndUser(ctx, id); err != nil {
		s.logger.Error("salesforce updated but local archive failed", "error", err, "contactID", idStr)
		s.errorResponse(w, http.StatusInternalServerError, "salesforce updated but local archive failed")
		return
	}

	if user := getUserFromContext(ctx); user != nil {
		name := ""
		if endUser.FirstName.Valid {
			name = endUser.FirstName.String
		}
		if endUser.LastName.Valid {
			if name != "" {
				name += " "
			}
			name += endUser.LastName.String
		}
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionUpdate,
			ResourceType: "contact",
			ResourceID:   idStr,
			ResourceName: name,
			Details:      map[string]interface{}{"archived": true},
			Request:      r,
		})
	}

	s.jsonResponse(w, http.StatusOK, map[string]bool{"archived": true})
}

// handleGetContactActivities returns activities for a contact
//
//	@Summary		Get contact activities
//	@Description	Returns a paginated list of activities (emails, calls, meetings) for a contact. Results are sorted by timestamp descending. Use the type query parameter to filter by activity type.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Contact ID (UUID)"
//	@Param			type	query		string	false	"Activity type filter"	Enums(email, call, meeting)
//	@Param			limit	query		int		false	"Maximum number of results (default 25, max 100)"
//	@Param			offset	query		int		false	"Number of results to skip (default 0)"
//	@Success		200		{object}	object{activities=[]ContactActivityResponse,total=int}
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid contact ID"
//	@Failure		404		{object}	docs.ErrorResponse	"Contact not found"
//	@Router			/contacts/{id}/activities [get]
func (s *Server) handleGetContactActivities(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit and offset
	limit, offset := ParsePagination(r, DefaultPaginationConfig())
	activityType := r.URL.Query().Get("type") // "email", "call", "meeting", or "" for all

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid contact ID")
		return
	}

	// Verify the contact exists
	_, err = s.queries.GetEndUserByID(ctx, uuid)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "contact not found")
		return
	}

	activities := make([]ContactActivityResponse, 0)

	// Fetch emails if type is "" or "email"
	if activityType == "" || activityType == "email" {
		emails, err := s.queries.ListParticipantsByEndUserForEmails(ctx, db.ListParticipantsByEndUserForEmailsParams{
			EndUserID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch emails for contact", "error", err)
		} else {
			for _, emailParticipant := range emails {
				// Fetch full email data
				email, err := s.queries.GetGmailEmailByID(ctx, emailParticipant.EmailID)
				if err != nil {
					s.logger.Error("failed to fetch email details", "error", err, "emailID", uuidToString(emailParticipant.EmailID))
					continue
				}

				var title string
				if email.Subject.Valid && email.Subject.String != "" {
					title = email.Subject.String
				} else {
					title = "(No subject)"
				}

				var description *string
				if email.Snippet.Valid && email.Snippet.String != "" {
					description = &email.Snippet.String
				}

				// Fetch participants from the participants table
				emailParticipants, err := s.queries.ListParticipantsByEmail(ctx, email.ID)
				var participantsData []map[string]interface{}
				if err == nil {
					for _, p := range emailParticipants {
						participant := map[string]interface{}{
							"email":           p.Email,
							"name":            textToPtr(p.Name),
							"participantType": p.ParticipantType,
						}
						if p.EndUserID.Valid {
							participant["endUserId"] = uuidToString(p.EndUserID)
							if p.EndUserFirstName.Valid || p.EndUserLastName.Valid {
								fullName := ""
								if p.EndUserFirstName.Valid {
									fullName = p.EndUserFirstName.String
								}
								if p.EndUserLastName.Valid {
									if fullName != "" {
										fullName += " "
									}
									fullName += p.EndUserLastName.String
								}
								participant["endUserName"] = fullName
							}
						}
						participantsData = append(participantsData, participant)
					}
				}

				activities = append(activities, ContactActivityResponse{
					ID:          uuidToString(email.ID),
					Type:        "email",
					Title:       title,
					Description: description,
					Timestamp:   email.ReceivedAt.Time,
					Metadata: map[string]interface{}{
						"from":         email.FromAddress,
						"to":           email.ToAddresses,
						"cc":           email.CcAddresses,
						"threadId":     email.ThreadID,
						"messageId":    email.MessageID,
						"bodyText":     textToPtr(email.BodyText),
						"bodyHtml":     textToPtr(email.BodyHtml),
						"participants": participantsData,
					},
				})
			}
		}
	}

	// Fetch Gong calls if type is "" or "call"
	if activityType == "" || activityType == "call" {
		callParticipants, err := s.queries.ListParticipantsByEndUser(ctx, db.ListParticipantsByEndUserParams{
			EndUserID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch calls for contact", "error", err)
		} else {
			for _, cp := range callParticipants {
				// Fetch full Gong call data
				call, err := s.queries.GetGongCallByID(ctx, cp.GongCallID)
				if err != nil {
					s.logger.Error("failed to fetch call details", "error", err, "callID", uuidToString(cp.GongCallID))
					continue
				}

				var title string
				if call.Title.Valid && call.Title.String != "" {
					title = call.Title.String
				} else {
					title = "(Untitled call)"
				}

				var description *string
				if call.Brief.Valid && call.Brief.String != "" {
					description = &call.Brief.String
				}

				var userName *string
				if call.PrimaryUserName.Valid && call.PrimaryUserName.String != "" {
					userName = &call.PrimaryUserName.String
				}

				var timestamp time.Time
				if call.StartedAt.Valid {
					timestamp = call.StartedAt.Time
				} else {
					timestamp = call.CreatedAt.Time
				}

				// Format duration for display
				var durationStr string
				if call.DurationSeconds.Valid {
					mins := call.DurationSeconds.Int32 / 60
					secs := call.DurationSeconds.Int32 % 60
					if mins > 0 {
						durationStr = strconv.Itoa(int(mins)) + "m " + strconv.Itoa(int(secs)) + "s"
					} else {
						durationStr = strconv.Itoa(int(secs)) + "s"
					}
				}

				// Parse JSON fields for metadata
				var outline interface{}
				var actionItems interface{}
				var transcript interface{}
				if len(call.Outline) > 0 {
					_ = json.Unmarshal(call.Outline, &outline)
				}
				if len(call.ActionItems) > 0 {
					_ = json.Unmarshal(call.ActionItems, &actionItems)
				}
				if len(call.Transcript) > 0 {
					_ = json.Unmarshal(call.Transcript, &transcript)
				}

				// Fetch participants from the participants table (includes end user links)
				participants, err := s.queries.ListParticipantsByGongCall(ctx, call.ID)
				var partiesData []map[string]interface{}
				if err == nil {
					for _, p := range participants {
						party := map[string]interface{}{
							"id":           p.GongPartyID,
							"speakerId":    textToPtr(p.SpeakerID),
							"emailAddress": textToPtr(p.Email),
							"name":         textToPtr(p.Name),
							"title":        textToPtr(p.Title),
							"affiliation":  textToPtr(p.Affiliation),
						}
						// Add end user info if matched
						if p.EndUserID.Valid {
							party["endUserId"] = uuidToString(p.EndUserID)
							if p.EndUserFirstName.Valid || p.EndUserLastName.Valid {
								fullName := ""
								if p.EndUserFirstName.Valid {
									fullName = p.EndUserFirstName.String
								}
								if p.EndUserLastName.Valid {
									if fullName != "" {
										fullName += " "
									}
									fullName += p.EndUserLastName.String
								}
								party["endUserName"] = fullName
							}
						}
						partiesData = append(partiesData, party)
					}
				}

				activities = append(activities, ContactActivityResponse{
					ID:          uuidToString(call.ID),
					Type:        "call",
					Title:       title,
					Description: description,
					Timestamp:   timestamp,
					Metadata: map[string]interface{}{
						"gongCallId":  call.GongCallID,
						"duration":    durationStr,
						"durationSec": call.DurationSeconds.Int32,
						"direction":   textToPtr(call.Direction),
						"scope":       textToPtr(call.Scope),
						"url":         textToPtr(call.Url),
						"highlights":  call.Highlights,
						"outline":     outline,
						"actionItems": actionItems,
						"parties":     partiesData,
						"transcript":  transcript,
						"userName":    userName,
					},
				})
			}
		}
	}

	// Fetch calendar events if type is "" or "meeting"
	if activityType == "" || activityType == "meeting" {
		eventAttendees, err := s.queries.ListEventsByEndUser(ctx, db.ListEventsByEndUserParams{
			EndUserID: uuid,
			Limit:     int32(limit),
			Offset:    int32(offset),
		})
		if err != nil {
			s.logger.Error("failed to fetch events for contact", "error", err)
		} else {
			for _, ea := range eventAttendees {
				// Fetch full event data
				event, err := s.queries.GetCalendarEventByID(ctx, ea.EventID)
				if err != nil {
					s.logger.Error("failed to fetch event details", "error", err, "eventID", uuidToString(ea.EventID))
					continue
				}

				var title string
				if event.Title.Valid && event.Title.String != "" {
					title = event.Title.String
				} else {
					title = "(Untitled event)"
				}

				var description *string
				if event.Description.Valid && event.Description.String != "" {
					description = &event.Description.String
				}

				var organizerName *string
				if event.OrganizerDisplayName.Valid && event.OrganizerDisplayName.String != "" {
					organizerName = &event.OrganizerDisplayName.String
				} else if event.OrganizerEmail.Valid {
					organizerName = &event.OrganizerEmail.String
				}

				// Fetch attendees from the attendees table (includes end user links)
				attendees, err := s.queries.ListAttendeesByEvent(ctx, event.ID)
				var attendeesData []map[string]interface{}
				if err == nil {
					for _, a := range attendees {
						attendee := map[string]interface{}{
							"email":          a.Email,
							"displayName":    textToPtr(a.DisplayName),
							"responseStatus": textToPtr(a.ResponseStatus),
							"isOrganizer":    a.IsOrganizer,
							"isSelf":         a.IsSelf,
						}
						if a.EndUserID.Valid {
							attendee["endUserId"] = uuidToString(a.EndUserID)
							if a.EndUserFirstName.Valid || a.EndUserLastName.Valid {
								fullName := ""
								if a.EndUserFirstName.Valid {
									fullName = a.EndUserFirstName.String
								}
								if a.EndUserLastName.Valid {
									if fullName != "" {
										fullName += " "
									}
									fullName += a.EndUserLastName.String
								}
								attendee["endUserName"] = fullName
							}
						}
						attendeesData = append(attendeesData, attendee)
					}
				}

				activities = append(activities, ContactActivityResponse{
					ID:          uuidToString(event.ID),
					Type:        "meeting",
					Title:       title,
					Description: description,
					Timestamp:   event.StartTime.Time,
					Metadata: map[string]interface{}{
						"location":      textToPtr(event.Location),
						"endTime":       event.EndTime.Time,
						"isAllDay":      event.IsAllDay,
						"htmlLink":      textToPtr(event.HtmlLink),
						"hangoutLink":   textToPtr(event.HangoutLink),
						"attendees":     attendeesData,
						"organizerName": organizerName,
					},
				})
			}
		}
	}

	// Sort by timestamp descending
	sort.Slice(activities, func(i, j int) bool {
		return activities[i].Timestamp.After(activities[j].Timestamp)
	})

	// Apply limit after sorting (since we fetched limit from each source)
	if len(activities) > limit {
		activities = activities[:limit]
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"activities": activities,
		"total":      len(activities),
	})
}

// ContactWithActivityResponse represents a contact with activity counts
type ContactWithActivityResponse struct {
	ID                          string                 `json:"id"`
	FirstName                   *string                `json:"firstName"`
	LastName                    *string                `json:"lastName"`
	Email                       *string                `json:"email"`
	Phone                       *string                `json:"phone"`
	Title                       *string                `json:"title"`
	CompanyID                   string                 `json:"companyId"`
	IsPrimary                   bool                   `json:"isPrimary"`
	Role                        *string                `json:"role"`
	GongCallCount               int64                  `json:"gongCallCount"`
	EmailCount                  int64                  `json:"emailCount"`
	CalendarEventCount          int64                  `json:"calendarEventCount"`
	ZendeskTicketCount          int64                  `json:"zendeskTicketCount"`
	TotalActivityCount          int64                  `json:"totalActivityCount"`
	LeadStatus                  *string                `json:"leadStatus"`
	Disposition                 *string                `json:"disposition"`
	GlooEdgeSupportContact      bool                   `json:"glooEdgeSupportContact"`
	GlooMeshSupportContact      bool                   `json:"glooMeshSupportContact"`
	FipsSupportContact          bool                   `json:"fipsSupportContact"`
	AgentgatewaySupportContact  bool                   `json:"agentgatewaySupportContact"`
	KagentSupportContact        bool                   `json:"kagentSupportContact"`
	AgentregistrySupportContact bool                   `json:"agentregistrySupportContact"`
	CustomFields                map[string]interface{} `json:"customFields"`
}

// handleGetCompanyContacts returns contacts for a company sorted by activity count
// GET /api/companies/{id}/contacts
//
//	@Summary		List company contacts
//	@Description	Returns contacts (end users) associated with a company, sorted by total activity count. Includes activity counts for Gong calls, emails, and calendar events.
//	@Tags			companies
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Param			id		path		string	true	"Company UUID"
//	@Param			limit	query		int		false	"Page size (max 100)"	default(25)
//	@Param			offset	query		int		false	"Page offset"			default(0)
//	@Success		200		{object}	object{data=[]ContactWithActivityResponse,total=int64}
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		500		{object}	docs.ErrorResponse
//	@Router			/companies/{id}/contacts [get]
func (s *Server) handleGetCompanyContacts(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	id := r.PathValue("id")

	// Parse limit and offset
	limit := 25
	offset := 0
	if l := r.URL.Query().Get("limit"); l != "" {
		if parsed, err := strconv.Atoi(l); err == nil && parsed > 0 && parsed <= 100 {
			limit = parsed
		}
	}
	if o := r.URL.Query().Get("offset"); o != "" {
		if parsed, err := strconv.Atoi(o); err == nil && parsed >= 0 {
			offset = parsed
		}
	}

	// Parse UUID
	uuid, err := parseUUID(id)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Fetch contacts with activity counts
	contacts, err := s.queries.ListEndUsersByCompanyWithActivityCounts(ctx, db.ListEndUsersByCompanyWithActivityCountsParams{
		CompanyID: uuid,
		Limit:     int32(limit),
		Offset:    int32(offset),
	})
	if err != nil {
		s.logger.Error("failed to fetch contacts", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch contacts")
		return
	}

	// Get total count
	total, err := s.queries.CountEndUsersByCompany(ctx, uuid)
	if err != nil {
		s.logger.Error("failed to count contacts", "error", err)
		total = 0
	}

	// Convert to API response
	response := make([]ContactWithActivityResponse, 0, len(contacts))
	for _, c := range contacts {
		contact := ContactWithActivityResponse{
			ID:                     uuidToString(c.ID),
			FirstName:              textToPtr(c.FirstName),
			LastName:               textToPtr(c.LastName),
			Email:                  textToPtr(c.Email),
			Phone:                  textToPtr(c.Phone),
			Title:                  textToPtr(c.Title),
			CompanyID:              uuidToString(c.CompanyID),
			IsPrimary:              false, // Could add logic to determine primary
			Role:                   nil,   // Could add role from another field
			GongCallCount:          c.GongCallCount,
			EmailCount:             c.EmailCount,
			CalendarEventCount:     c.CalendarEventCount,
			ZendeskTicketCount:     c.ZendeskTicketCount,
			TotalActivityCount:     c.TotalActivityCount,
			LeadStatus:             textToPtr(c.LeadStatus),
			Disposition:            textToPtr(c.Disposition),
			GlooEdgeSupportContact: c.GlooEdgeSupportContact.Valid && c.GlooEdgeSupportContact.Bool,
			GlooMeshSupportContact: c.GlooMeshSupportContact.Valid && c.GlooMeshSupportContact.Bool,
			FipsSupportContact:     c.FipsSupportContact.Valid && c.FipsSupportContact.Bool,
		}

		if c.CustomFields != nil {
			var cf map[string]interface{}
			if err := json.Unmarshal(c.CustomFields, &cf); err == nil {
				contact.CustomFields = cf
				contact.AgentgatewaySupportContact = cfBool(cf, "agentgateway__support__contact")
				contact.KagentSupportContact = cfBool(cf, "kagent__support__contact")
				contact.AgentregistrySupportContact = cfBool(cf, "agentregistry__support__contact")
			}
		}

		response = append(response, contact)
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"data":  response,
		"total": total,
	})
}

// CreateContactRequest represents a request to create a new contact in Salesforce
type CreateContactRequest struct {
	FirstName                   *string `json:"firstName,omitempty"`
	LastName                    string  `json:"lastName"`
	Email                       string  `json:"email"`
	Title                       *string `json:"title,omitempty"`
	LeadSource                  string  `json:"leadSource"`
	GlooMeshSupportContact      *bool   `json:"glooMeshSupportContact,omitempty"`
	GlooEdgeSupportContact      *bool   `json:"glooEdgeSupportContact,omitempty"`
	FipsSupportContact          *bool   `json:"fipsSupportContact,omitempty"`
	AgentgatewaySupportContact  *bool   `json:"agentgatewaySupportContact,omitempty"`
	KagentSupportContact        *bool   `json:"kagentSupportContact,omitempty"`
	AgentregistrySupportContact *bool   `json:"agentregistrySupportContact,omitempty"`
}

// cfBool reads a boolean from a custom_fields map, returning false for missing or non-bool values.
func cfBool(cf map[string]interface{}, key string) bool {
	if cf == nil {
		return false
	}
	v, ok := cf[key].(bool)
	return ok && v
}

// supportContactSFFields maps the JSON request keys (and JSONB keys) to their Salesforce custom-field API names.
var supportContactSFFields = map[string]string{
	"glooMeshSupportContact":      "Gloo_Mesh_Support_Contact__c",
	"glooEdgeSupportContact":      "Support_Contact__c",
	"fipsSupportContact":          "FIPS_Support_Contact__c",
	"agentgatewaySupportContact":  "agentgateway_Support_Contact__c",
	"kagentSupportContact":        "kagent_Support_Contact__c",
	"agentregistrySupportContact": "agentregistry_Support_Contact__c",
}

// supportContactJSONBKeys maps the JSON request keys to the corresponding key inside end_users.custom_fields.
var supportContactJSONBKeys = map[string]string{
	"glooMeshSupportContact":      "gloo_mesh_support_contact",
	"glooEdgeSupportContact":      "gloo_edge_support_contact",
	"fipsSupportContact":          "fips_support_contact",
	"agentgatewaySupportContact":  "agentgateway__support__contact",
	"kagentSupportContact":        "kagent__support__contact",
	"agentregistrySupportContact": "agentregistry__support__contact",
}

// handleCreateContact creates a new contact in Salesforce and mirrors it locally
// POST /api/companies/{id}/contacts
//
//	@Summary		Create contact
//	@Description	Creates a new contact in Salesforce and mirrors it in the local database.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Accept			json
//	@Produce		json
//	@Param			id		path		string					true	"Company ID (UUID)"
//	@Param			request	body		CreateContactRequest	true	"Contact details"
//	@Success		201		{object}	ContactDetailResponse
//	@Failure		400		{object}	docs.ErrorResponse	"Invalid company ID or request body"
//	@Failure		401		{object}	docs.ErrorResponse
//	@Failure		404		{object}	docs.ErrorResponse	"Company not found"
//	@Failure		502		{object}	docs.ErrorResponse	"Salesforce create failed"
//	@Failure		500		{object}	docs.ErrorResponse	"Server error"
//	@Router			/companies/{id}/contacts [post]
func (s *Server) handleCreateContact(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	companyIDStr := r.PathValue("id")

	companyID, err := parseUUID(companyIDStr)
	if err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid company ID")
		return
	}

	// Fetch company to get Salesforce Account ID
	company, err := s.queries.GetCompanyByID(ctx, companyID)
	if err != nil {
		s.errorResponse(w, http.StatusNotFound, "company not found")
		return
	}

	var req CreateContactRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		s.errorResponse(w, http.StatusBadRequest, "invalid request body")
		return
	}

	// Validate required fields
	if req.LastName == "" || req.Email == "" || req.LeadSource == "" {
		s.errorResponse(w, http.StatusBadRequest, "lastName, email, and leadSource are required")
		return
	}

	if s.sfClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "salesforce client not configured")
		return
	}

	// Build Salesforce field map
	sfFields := map[string]interface{}{
		"LastName": req.LastName,
		"Email":    req.Email,
	}

	if req.FirstName != nil && *req.FirstName != "" {
		sfFields["FirstName"] = *req.FirstName
	}
	if req.Title != nil && *req.Title != "" {
		sfFields["Title"] = *req.Title
	}
	if req.LeadSource != "" {
		sfFields["LeadSource"] = req.LeadSource
	}
	if req.GlooMeshSupportContact != nil {
		sfFields["Gloo_Mesh_Support_Contact__c"] = *req.GlooMeshSupportContact
	}
	if req.GlooEdgeSupportContact != nil {
		sfFields["Support_Contact__c"] = *req.GlooEdgeSupportContact
	}
	if req.FipsSupportContact != nil {
		sfFields["FIPS_Support_Contact__c"] = *req.FipsSupportContact
	}
	if req.AgentgatewaySupportContact != nil {
		sfFields["agentgateway_Support_Contact__c"] = *req.AgentgatewaySupportContact
	}
	if req.KagentSupportContact != nil {
		sfFields["kagent_Support_Contact__c"] = *req.KagentSupportContact
	}
	if req.AgentregistrySupportContact != nil {
		sfFields["agentregistry_Support_Contact__c"] = *req.AgentregistrySupportContact
	}

	// Add Account reference
	if company.SourceID != "" {
		sfFields["AccountId"] = company.SourceID
	} else {
		s.errorResponse(w, http.StatusBadRequest, "company does not have a salesforce account ID")
		return
	}

	// Dedup: invariant is one Contact per email in Salesforce. Fail the create
	// if a Contact with this email already exists (soft-deleted records excluded
	// — those can be re-created intentionally).
	emailEscaped := strings.ReplaceAll(req.Email, "'", "\\'")
	existing, err := s.sfClient.Query(ctx, "SELECT Id, AccountId, Name FROM Contact WHERE Email = '"+emailEscaped+"' LIMIT 1")
	if err != nil {
		s.logger.Error("failed to check salesforce for duplicate contact", "error", err, "email", req.Email)
		s.errorResponse(w, http.StatusBadGateway, "failed to check for duplicate contact: "+err.Error())
		return
	}
	if len(existing.Records) > 0 {
		existingID, _ := existing.Records[0]["Id"].(string)
		existingAccountID, _ := existing.Records[0]["AccountId"].(string)
		s.jsonResponse(w, http.StatusConflict, map[string]interface{}{
			"error":                "contact with this email already exists in salesforce",
			"existingSalesforceId": existingID,
			"existingAccountId":    existingAccountID,
		})
		return
	}

	// Create in Salesforce
	sfContactID, err := s.sfClient.CreateRecord(ctx, "Contact", sfFields)
	if err != nil {
		s.logger.Error("failed to create contact in salesforce", "error", err, "companyID", companyIDStr)
		s.errorResponse(w, http.StatusBadGateway, "failed to create in salesforce: "+err.Error())
		return
	}

	// Seed custom_fields with the agent-* support flags (these are only stored in JSONB locally,
	// since they are sourced via field_mappings rather than dedicated columns).
	cfSeed := map[string]interface{}{}
	if req.AgentgatewaySupportContact != nil {
		cfSeed["agentgateway__support__contact"] = *req.AgentgatewaySupportContact
	}
	if req.KagentSupportContact != nil {
		cfSeed["kagent__support__contact"] = *req.KagentSupportContact
	}
	if req.AgentregistrySupportContact != nil {
		cfSeed["agentregistry__support__contact"] = *req.AgentregistrySupportContact
	}
	cfJSON, _ := json.Marshal(cfSeed)

	// Create local mirror record
	params := db.CreateEndUserParams{
		Source:                 "salesforce",
		SourceID:               sfContactID,
		CompanyID:              companyID,
		CompanySourceID:        strToText(company.SourceID),
		FirstName:              ptrToText(req.FirstName),
		LastName:               strToText(req.LastName),
		Email:                  strToText(req.Email),
		Title:                  ptrToText(req.Title),
		GlooEdgeSupportContact: ptrToBool(req.GlooEdgeSupportContact),
		GlooMeshSupportContact: ptrToBool(req.GlooMeshSupportContact),
		FipsSupportContact:     ptrToBool(req.FipsSupportContact),
		CustomFields:           cfJSON,
	}

	endUser, err := s.queries.CreateEndUser(ctx, params)
	if err != nil {
		s.logger.Error("failed to create local contact record", "error", err, "companyID", companyIDStr, "sfContactID", sfContactID)
		s.errorResponse(w, http.StatusInternalServerError, "created in salesforce but failed to mirror locally")
		return
	}

	// Audit log
	user := getUserFromContext(ctx)
	if user != nil {
		s.auditLogger.LogAsync(ctx, audit.Entry{
			UserEmail:    user.Email,
			UserName:     user.Name,
			Action:       audit.ActionCreate,
			ResourceType: "contact",
			ResourceID:   uuidToString(endUser.ID),
			ResourceName: req.LastName,
			Details: map[string]interface{}{
				"firstName":                   req.FirstName,
				"email":                       req.Email,
				"leadSource":                  req.LeadSource,
				"glooMeshSupportContact":      req.GlooMeshSupportContact,
				"glooEdgeSupportContact":      req.GlooEdgeSupportContact,
				"fipsSupportContact":          req.FipsSupportContact,
				"agentgatewaySupportContact":  req.AgentgatewaySupportContact,
				"kagentSupportContact":        req.KagentSupportContact,
				"agentregistrySupportContact": req.AgentregistrySupportContact,
			},
			Request: r,
		})
	}

	// Build response
	response := ContactDetailResponse{
		ID:        uuidToString(endUser.ID),
		FirstName: textToPtr(endUser.FirstName),
		LastName:  textToPtr(endUser.LastName),
		Email:     textToPtr(endUser.Email),
		Phone:     textToPtr(endUser.Phone),
		Title:     textToPtr(endUser.Title),
		Company: &CompanyBrief{
			ID:   uuidToString(company.ID),
			Name: textToPtr(company.Name),
		},
	}

	if endUser.CreatedAt.Valid {
		response.CreatedAt = endUser.CreatedAt.Time.Format(time.RFC3339)
	}
	if endUser.UpdatedAt.Valid {
		response.UpdatedAt = endUser.UpdatedAt.Time.Format(time.RFC3339)
	}

	if endUser.CustomFields != nil {
		var cf map[string]interface{}
		if err := json.Unmarshal(endUser.CustomFields, &cf); err == nil {
			response.CustomFields = cf
		}
	}

	s.jsonResponse(w, http.StatusCreated, response)
}

// LeadSourceOption represents a lead source picklist option
type LeadSourceOption struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// handleGetLeadSourceOptions returns available Lead Source options from Salesforce
// GET /api/contacts/lead-source-options
//
//	@Summary		Get lead source options
//	@Description	Returns available picklist values for the Lead_Source__c field from Salesforce Contact metadata.
//	@Tags			contacts
//	@Security		CookieAuth
//	@Security		APIKeyAuth
//	@Produce		json
//	@Success		200		{object}	object{options=[]LeadSourceOption}
//	@Failure		500		{object}	docs.ErrorResponse	"Failed to fetch lead source options"
//	@Router			/contacts/lead-source-options [get]
func (s *Server) handleGetLeadSourceOptions(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()

	if s.sfClient == nil {
		s.errorResponse(w, http.StatusInternalServerError, "salesforce client not configured")
		return
	}

	// Describe Contact object to get field metadata
	describe, err := s.sfClient.Describe(ctx, "Contact")
	if err != nil {
		s.logger.Error("failed to describe Contact object", "error", err)
		s.errorResponse(w, http.StatusInternalServerError, "failed to fetch lead source options")
		return
	}

	// Find lead source field - check all possible field names
	var options []LeadSourceOption
	fieldNames := []string{"LeadSource", "Lead_Source__c", "LEAD_SOURCE__C"}

	for _, fname := range fieldNames {
		for _, field := range describe.Fields {
			if field.Name == fname && len(field.PicklistValues) > 0 {
				for _, pv := range field.PicklistValues {
					options = append(options, LeadSourceOption{
						Label: pv.Label,
						Value: pv.Value,
					})
				}
				break
			}
		}
		if len(options) > 0 {
			break
		}
	}

	// If still no options found, log available fields for debugging
	if len(options) == 0 {
		s.logger.Warn("no lead source picklist values found", "totalFields", len(describe.Fields))
		// Log first 10 field names
		for i, field := range describe.Fields {
			if i >= 10 {
				break
			}
			s.logger.Info("available field", "name", field.Name, "type", field.Type, "picklistCount", len(field.PicklistValues))
		}
	}

	s.jsonResponse(w, http.StatusOK, map[string]interface{}{
		"options": options,
	})
}
