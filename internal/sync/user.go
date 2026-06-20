package sync

import (
	"context"
	"fmt"
	"time"

	"github.com/solo-io/customer360/internal/db"
	"github.com/solo-io/customer360/internal/salesforce"
)

type userSyncer struct {
	engine *Engine
}

func (s *userSyncer) getSOQL(ctx context.Context, cursor time.Time) (string, error) {
	// Query active Salesforce users
	// We sync all active users to have a complete user directory
	return fmt.Sprintf(
		"SELECT Id, Email, Name, FirstName, LastName, Title, Department, IsActive, LastModifiedDate "+
			"FROM User "+
			"WHERE IsActive = true AND LastModifiedDate > %s "+
			"ORDER BY LastModifiedDate ASC",
		cursor.Format("2006-01-02T15:04:05Z"),
	), nil
}

// upsertRecordTx is the transaction-aware version of upsertRecord
func (s *userSyncer) upsertRecordTx(ctx context.Context, qtx SyncTx, record map[string]interface{}) error {
	sfID := salesforce.GetID(record)
	if sfID == "" {
		return fmt.Errorf("record missing Id")
	}

	email := salesforce.ParseString(record, "Email")
	if email == nil || *email == "" {
		// Skip users without email
		return nil
	}

	name := salesforce.ParseString(record, "Name")
	firstName := salesforce.ParseString(record, "FirstName")
	lastName := salesforce.ParseString(record, "LastName")
	title := salesforce.ParseString(record, "Title")
	department := salesforce.ParseString(record, "Department")
	isActive := salesforce.ParseBool(record, "IsActive")
	lastModified := salesforce.GetLastModifiedDate(record)

	params := db.UpsertUserFromSalesforceParams{
		SourceID:       toText(&sfID),
		Email:          *email,
		Name:           toText(name),
		FirstName:      toText(firstName),
		LastName:       toText(lastName),
		Title:          toText(title),
		Department:     toText(department),
		IsActive:       toBool(isActive),
		SfLastModified: toTimestamptz(lastModified),
	}

	_, err := qtx.UpsertUserFromSalesforce(ctx, params)
	return err
}
