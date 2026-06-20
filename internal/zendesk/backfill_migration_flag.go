package zendesk

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

// migrationFlagSearchQuery is the Zendesk Search API query that matches every
// ticket where the "migration related" checkbox is checked. The custom field
// must have the "Searchable" attribute enabled in Zendesk for this to return
// results.
const migrationFlagSearchQuery = "type:ticket custom_field_49219970297108:true"

// BackfillTicketMigrationFlag asks Zendesk for every ticket where the
// migration-related checkbox is true and writes is_migration_related=true on
// the matching rows. Tickets that don't match (box unchecked or never set)
// are left at their existing value (NULL by default after migration 069);
// going-forward sync fills in explicit false as tickets get updated.
//
// perRequestDelay is honored after each DB update — pass 0 for tests, a
// modest value (~25ms) in production if the matched set is very large.
func (s *Syncer) BackfillTicketMigrationFlag(ctx context.Context, perRequestDelay time.Duration) (*SyncResult, error) {
	result := &SyncResult{}

	tickets, err := s.client.SearchTickets(ctx, migrationFlagSearchQuery)
	if err != nil {
		return result, fmt.Errorf("searching tickets: %w", err)
	}

	for _, ticket := range tickets {
		result.TicketsProcessed++

		ticketID := fmt.Sprintf("%d", ticket.ID)
		err := s.queries.UpdateZendeskTicketMigrationFlag(ctx, db.UpdateZendeskTicketMigrationFlagParams{
			TicketID:           ticketID,
			IsMigrationRelated: pgtype.Bool{Bool: true, Valid: true},
		})
		if err != nil {
			s.logger.Warn("failed to update ticket migration flag",
				"ticket_id", ticket.ID,
				"error", err)
			result.Errors++
			continue
		}

		result.TicketsSaved++
		if perRequestDelay > 0 {
			time.Sleep(perRequestDelay)
		}
	}

	return result, nil
}
