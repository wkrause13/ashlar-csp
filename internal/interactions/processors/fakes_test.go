package processors

import (
	"context"
	"errors"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/solo-io/customer360/internal/db"
)

type fakeWriter struct {
	nextChunkID int64
	nextInterID byte

	upsertInteractionCalls int
	deleteChunkCalls       int
	upsertChunkCalls       int
	createChunkJobCalls    int

	upsertInteractionArgs []db.UpsertInteractionParams
	deleteChunkArgs       []pgtype.UUID
	upsertChunkArgs       []db.UpsertInteractionChunkParams
	createChunkJobArgs    []db.CreateChunkJobParams

	upsertInteractionErrAt int
	upsertChunkErrAt       int
	createChunkJobErrAt    int
}

func newFakeWriter() *fakeWriter {
	return &fakeWriter{nextChunkID: 1, nextInterID: 1}
}

func (w *fakeWriter) UpsertInteraction(ctx context.Context, arg db.UpsertInteractionParams) (db.Interaction, error) {
	w.upsertInteractionCalls++
	w.upsertInteractionArgs = append(w.upsertInteractionArgs, arg)
	if w.upsertInteractionErrAt > 0 && w.upsertInteractionCalls == w.upsertInteractionErrAt {
		return db.Interaction{}, errors.New("UpsertInteraction failed")
	}

	idByte := w.nextInterID
	w.nextInterID++
	return db.Interaction{
		ID: pgtype.UUID{
			Bytes: [16]byte{idByte},
			Valid: true,
		},
		CompanyID:       arg.CompanyID,
		SourceType:      arg.SourceType,
		SourceRecordID:  arg.SourceRecordID,
		ConversationKey: arg.ConversationKey,
		OccurredAt:      arg.OccurredAt,
		Title:           arg.Title,
		Preview:         arg.Preview,
		Metadata:        arg.Metadata,
	}, nil
}

func (w *fakeWriter) DeleteInteractionChunksByInteractionID(ctx context.Context, interactionID pgtype.UUID) error {
	w.deleteChunkCalls++
	w.deleteChunkArgs = append(w.deleteChunkArgs, interactionID)
	return nil
}

func (w *fakeWriter) UpsertInteractionChunk(ctx context.Context, arg db.UpsertInteractionChunkParams) (db.UpsertInteractionChunkRow, error) {
	w.upsertChunkCalls++
	w.upsertChunkArgs = append(w.upsertChunkArgs, arg)
	if w.upsertChunkErrAt > 0 && w.upsertChunkCalls == w.upsertChunkErrAt {
		return db.UpsertInteractionChunkRow{}, errors.New("UpsertInteractionChunk failed")
	}

	id := w.nextChunkID
	w.nextChunkID++
	return db.UpsertInteractionChunkRow{
		ID:            id,
		InteractionID: arg.InteractionID,
		CompanyID:     arg.CompanyID,
		SourceType:    arg.SourceType,
		OccurredAt:    arg.OccurredAt,
		ChunkIndex:    arg.ChunkIndex,
		ChunkKind:     arg.ChunkKind,
		StartMs:       arg.StartMs,
		EndMs:         arg.EndMs,
		Speaker:       arg.Speaker,
		Title:         arg.Title,
		Content:       arg.Content,
		ContentHash:   arg.ContentHash,
		Metadata:      arg.Metadata,
	}, nil
}

func (w *fakeWriter) CreateChunkJob(ctx context.Context, arg db.CreateChunkJobParams) (db.InteractionChunkJob, error) {
	w.createChunkJobCalls++
	w.createChunkJobArgs = append(w.createChunkJobArgs, arg)
	if w.createChunkJobErrAt > 0 && w.createChunkJobCalls == w.createChunkJobErrAt {
		return db.InteractionChunkJob{}, errors.New("CreateChunkJob failed")
	}

	return db.InteractionChunkJob{
		ID:      1,
		ChunkID: arg.ChunkID,
		JobType: arg.JobType,
	}, nil
}

type fakeTx struct {
	*fakeWriter
	execCalls []string
}

func newFakeTx() *fakeTx {
	return &fakeTx{fakeWriter: newFakeWriter()}
}

func (t *fakeTx) Exec(ctx context.Context, sql string, arguments ...any) (pgconn.CommandTag, error) {
	t.execCalls = append(t.execCalls, sql)
	return pgconn.CommandTag{}, nil
}

type fakeStore struct {
	activityLogs    []db.ListActivityLogsForBackfillRow
	transcript      db.ActivityLogTranscript
	calendarEvents  []db.ListCalendarEventsForBackfillRow
	gmailEmails     []db.ListGmailEmailsForBackfillRow
	gongCalls       []db.ListGongCallsForBackfillRow
	zendeskComments []db.ListZendeskCommentsForBackfillRow

	listActivityLogsArgs    []db.ListActivityLogsForBackfillParams
	listCalendarEventsArgs  []db.ListCalendarEventsForBackfillParams
	listGmailEmailsArgs     []db.ListGmailEmailsForBackfillParams
	listGongCallsArgs       []db.ListGongCallsForBackfillParams
	listZendeskCommentsArgs []db.ListZendeskCommentsForBackfillParams

	withinTxCalls int
	lastTx        *fakeTx

	withinTxErr error

	upsertInteractionErrAt int
	upsertChunkErrAt       int
	createChunkJobErrAt    int
}

func (s *fakeStore) WithinTx(ctx context.Context, fn func(ctx context.Context, tx InteractionTx) error) error {
	s.withinTxCalls++
	if s.withinTxErr != nil {
		return s.withinTxErr
	}
	tx := newFakeTx()
	tx.upsertInteractionErrAt = s.upsertInteractionErrAt
	tx.upsertChunkErrAt = s.upsertChunkErrAt
	tx.createChunkJobErrAt = s.createChunkJobErrAt
	s.lastTx = tx
	return fn(ctx, tx)
}

func (s *fakeStore) CountActivityLogsForBackfill(ctx context.Context, arg db.CountActivityLogsForBackfillParams) (int64, error) {
	return int64(len(s.activityLogs)), nil
}

func (s *fakeStore) ListActivityLogsForBackfill(ctx context.Context, arg db.ListActivityLogsForBackfillParams) ([]db.ListActivityLogsForBackfillRow, error) {
	s.listActivityLogsArgs = append(s.listActivityLogsArgs, arg)
	return s.activityLogs, nil
}

func (s *fakeStore) GetActivityLogTranscript(ctx context.Context, activityLogID pgtype.UUID) (db.ActivityLogTranscript, error) {
	return s.transcript, nil
}

func (s *fakeStore) CountCalendarEventsForBackfill(ctx context.Context, arg db.CountCalendarEventsForBackfillParams) (int64, error) {
	return int64(len(s.calendarEvents)), nil
}

func (s *fakeStore) ListCalendarEventsForBackfill(ctx context.Context, arg db.ListCalendarEventsForBackfillParams) ([]db.ListCalendarEventsForBackfillRow, error) {
	s.listCalendarEventsArgs = append(s.listCalendarEventsArgs, arg)
	return s.calendarEvents, nil
}

func (s *fakeStore) CountGmailEmailsForBackfill(ctx context.Context, arg db.CountGmailEmailsForBackfillParams) (int64, error) {
	return int64(len(s.gmailEmails)), nil
}

func (s *fakeStore) ListGmailEmailsForBackfill(ctx context.Context, arg db.ListGmailEmailsForBackfillParams) ([]db.ListGmailEmailsForBackfillRow, error) {
	s.listGmailEmailsArgs = append(s.listGmailEmailsArgs, arg)
	return s.gmailEmails, nil
}

func (s *fakeStore) CountGongCallsForBackfill(ctx context.Context, arg db.CountGongCallsForBackfillParams) (int64, error) {
	return int64(len(s.gongCalls)), nil
}

func (s *fakeStore) ListGongCallsForBackfill(ctx context.Context, arg db.ListGongCallsForBackfillParams) ([]db.ListGongCallsForBackfillRow, error) {
	s.listGongCallsArgs = append(s.listGongCallsArgs, arg)
	return s.gongCalls, nil
}

func (s *fakeStore) CountZendeskCommentsForBackfill(ctx context.Context, arg db.CountZendeskCommentsForBackfillParams) (int64, error) {
	return int64(len(s.zendeskComments)), nil
}

func (s *fakeStore) ListZendeskCommentsForBackfill(ctx context.Context, arg db.ListZendeskCommentsForBackfillParams) ([]db.ListZendeskCommentsForBackfillRow, error) {
	s.listZendeskCommentsArgs = append(s.listZendeskCommentsArgs, arg)
	return s.zendeskComments, nil
}
