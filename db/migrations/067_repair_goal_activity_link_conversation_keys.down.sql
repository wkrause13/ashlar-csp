-- No-op. The repair is a one-way translation from a bad state to a correct
-- one; there is no safe automatic revert. Deleted rows are not recoverable.
SELECT 1;
