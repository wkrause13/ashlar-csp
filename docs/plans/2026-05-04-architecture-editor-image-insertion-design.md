# Architecture editor — natural image insertion

**Date:** 2026-05-04
**Scope:** `web/src/components/ui/markdown-textarea.tsx`
**Status:** design accepted, awaiting implementation

## Problem

Adding an image to the architecture document (`/accounts/<id>/architecture`) is awkward today. The editor is a plain markdown textarea with a toolbar that supports headings, lists, links, and inline code, but has no image affordance. To add an image, a user must:

1. Host the image somewhere themselves, OR hand-construct a `data:image/...;base64,...` URI, AND
2. Type `![alt](url)` markdown by hand.

The rendering and storage pipeline already supports inline base64 — `MarkdownRenderer` is invoked with `allowHtml` and styles `<img>` tags, and `architecture_chunker.go` strips base64 blobs before tsvector indexing — so the gap is purely in the editor UX.

## Solution

Add three convergent gestures to `MarkdownTextarea`, all producing the same result: a markdown image embedded inline as a base64 data URI at the cursor.

1. **Paste.** Intercept paste events; when `clipboardData.items` contains an image, embed it. Plain-text paste falls through unchanged.
2. **Drag-and-drop.** Highlight the editor on `dragover`; on `drop`, embed each image file in order.
3. **Toolbar button.** A new `ImagePlus` icon, appended after the existing `list` group, opens a hidden `<input type="file" accept="image/*">`.

All three call a shared `insertImageFromFile(file)` that:
- Auto-downscales to **1600px on the longest edge** via `createImageBitmap` + canvas, re-encoded as JPEG (0.85) — or PNG if the source had alpha. Animated GIFs pass through untouched.
- Rejects results > 5 MB with a toast: "Image too large to embed inline."
- Inserts `![<basename>](data:image/...;base64,...)` at the cursor, on its own line (prepending `\n` if mid-line).

The cursor-insertion logic in the existing `insertMarkdown` (lines 105–114) is factored out to a shared `insertAtCursor(text)` helper.

## Out of scope

- No backend changes. `PUT /api/companies/{id}/architecture-doc` already accepts arbitrary content.
- No new endpoint, no GCS bucket, no upload pipeline. (Future option B — server-side hoisting of base64 to object storage — remains open and additive.)

## Side effect (intended)

`MarkdownTextarea` is a generic primitive used in other places (e.g., `CreateGoalModal`). Image insertion will work everywhere it's mounted. This is desirable — the same gesture should work in any markdown field.

## Edge cases

| Case | Behavior |
|---|---|
| Multiple files dropped | Insert each on its own line, in order. |
| Non-image drop (PDF, etc.) | Silent ignore. |
| Clipboard with both `text/plain` and `image/png` | Prefer image. |
| Cursor mid-word | Prepend `\n` so the image starts on a new line. |
| Encoded image > 5 MB after downscale | Toast, no insertion. |
| Animated GIF | Pass through; skip canvas resize. |
