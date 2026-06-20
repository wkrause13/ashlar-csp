-- A signal_acknowledgments row can now represent either a plain acknowledgment
-- ('acknowledged', the historic behavior) or a permanent dismissal
-- ('not_applicable'). A dismissed support ticket stays hidden from the digest
-- even when it gets fresh activity, whereas an acknowledged ticket re-surfaces.
ALTER TABLE signal_acknowledgments
    ADD COLUMN disposition TEXT NOT NULL DEFAULT 'acknowledged'
        CHECK (disposition IN ('acknowledged', 'not_applicable'));
