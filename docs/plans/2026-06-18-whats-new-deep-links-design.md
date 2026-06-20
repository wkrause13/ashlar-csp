# What's New Exact Interaction Deep Links

## Problem

Homepage digest churn signals contain an interaction ID and evidence quote, but
the frontend currently discards the interaction's source metadata and navigates
to the generic account Sentiment tab. The user must then find the referenced
email or transcript manually.

## Design

The digest API will preserve the source metadata already returned by
`GetPortfolioChurnRiskInteractions`: source type, source record ID, and the
representative transcript chunk's start timestamp. These fields are navigation
metadata; the existing signal ID remains the interaction ID used for
acknowledgment and false-positive actions.

`AccountSignalGroup` will build the same modal deep links already used by the
account Sentiment and Overview tabs:

- Gong calls open the call modal by interaction ID and pass `highlightTimeMs`.
- Gmail messages open the email modal by interaction ID and pass the evidence
  quote as `highlightText`.
- Activity-log interactions open the logged-activity modal by source record ID
  and pass the evidence quote as `highlightText`.
- Calendar events open the meeting modal by interaction ID.
- Support ticket external links and generic escalation navigation remain
  unchanged.

The transcript activity-log modal will accept `highlightText`, automatically
expand the transcript, identify the segment containing the quote, and scroll
that segment into view. The Overview and Sentiment tabs will pass their existing
deep-link `highlightText` parameter into that modal.

## Error and Fallback Behavior

Missing optional metadata must not make a signal unusable. Unknown churn source
types fall back to the account Sentiment tab. An activity-log signal without a
source record ID also uses that generic fallback because the logged-activity
endpoint cannot resolve an interaction ID. If evidence text cannot be found in
a transcript, the modal still opens and shows the transcript without a
highlighted segment.

## Testing

- Backend handler coverage verifies churn digest responses include source type,
  source record ID, and timestamp metadata.
- Homepage component coverage verifies each known source produces the expected
  encoded deep link.
- Transcript modal coverage verifies a quoted segment expands, highlights, and
  receives a scroll request.
- Existing frontend and backend test, lint, and build suites remain the final
  verification gate.
