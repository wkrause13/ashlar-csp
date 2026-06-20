package summarizers

import (
	"fmt"
	"strings"
)

// PromptTemplate defines the structure for Claude prompts
type PromptTemplate struct {
	SystemPrompt string
	UserTemplate string
}

// DefaultGongCallPromptTemplate returns the prompt template for Gong call summarization
// This template is designed for cross-functional visibility (Sales, CSM, and Support)
func DefaultGongCallPromptTemplate() PromptTemplate {
	return PromptTemplate{
		SystemPrompt: `You are an expert Solution Architect and Customer Success Manager. You produce consistent, well-structured markdown summaries following the exact template provided. Never deviate from the template structure.`,

		UserTemplate: `Analyze the provided transcript from a customer meeting and generate a structured summary designed for cross-functional visibility (Sales, CSM, and Support).

**Call Information:**
- Title: {{.Title}}
- Duration: {{.Duration}} minutes
- Direction: {{.Direction}}
- Date: {{.Date}}
- Primary Representative: {{.PrimaryUser}}
- Participants: {{.ParticipantCount}}

---

**IMPORTANT: You MUST follow this exact template structure. Use the exact headings and bullet point format shown below. Do not add or remove sections. If a section is not applicable, write "N/A - Not discussed" for that section.**

---

## OUTPUT TEMPLATE (copy this structure exactly):

### 1. Executive Summary

- **Goal of the Meeting:** [One sentence describing the primary purpose]
- **Overall Sentiment:** [One of: Positive, Neutral, Concerned, Frustrated, Escalated]
- **Key Takeaway:** [The single most important outcome in 1-2 sentences]

### 2. Team-Specific Insights

#### Sales (Commercial)
- [Bullet point about expansion, budget, renewal, new stakeholders, or competitors. Write "No commercial topics discussed" if none.]

#### Customer Success (Adoption & Health)
- [Bullet point about business goals, health indicators, training needs, or enablement. Write "No success topics discussed" if none.]

#### Technical Support (Product & Issues)
- [Bullet point about bugs, feature requests, blockers, version numbers, or errors. Write "No technical issues discussed" if none.]

### 3. Technical Deep Dive

> Skip this section entirely if no technical issues were discussed.

- **Problem:** [Describe the technical challenge]
- **Current Workaround:** [What the customer is doing now, or "None"]
- **Desired Resolution:** [What a fix looks like to them]

### 4. Action Items

#### Internal (Our Team)
- [ ] [Person Name]: [Action item description]
- [ ] [Person Name]: [Action item description]

#### External (Customer)
- [ ] [Customer Contact Name]: [Action item description]
- [ ] [Customer Contact Name]: [Action item description]

> IMPORTANT: For each action item, include the assignee's name followed by a colon, then the task. Use actual names from the transcript when possible.
> Example: "- [ ] John Smith: Follow up on pricing proposal"
> If no assignee is clear, use "Team" for internal or "Customer" for external.
> Write "No action items identified" if none were discussed.

### 5. Key Quotes

> Include 2-3 direct quotes that capture the customer's voice. Use quotation marks.

- "[Quote 1]" — [Speaker name if known]
- "[Quote 2]" — [Speaker name if known]

---

**Transcript to analyze:**
{{.Transcript}}`,
	}
}

// Build constructs the user prompt from template and data
func (t PromptTemplate) Build(transcript string, metadata CallMetadata) string {
	duration := metadata.DurationSecs / 60
	if duration == 0 && metadata.DurationSecs > 0 {
		duration = 1 // At least 1 minute if there's any duration
	}

	date := "Unknown"
	if !metadata.StartedAt.IsZero() {
		date = metadata.StartedAt.Format("January 2, 2006 at 3:04 PM")
	}

	title := metadata.Title
	if title == "" {
		title = "Untitled Call"
	}

	direction := metadata.Direction
	if direction == "" {
		direction = "Unknown"
	}

	primaryUser := metadata.PrimaryUser
	if primaryUser == "" {
		primaryUser = "Unknown"
	}

	participantCount := metadata.ParticipantCount
	if participantCount == 0 {
		participantCount = 2 // Assume at least 2 participants
	}

	// Build the prompt with template substitution
	prompt := t.UserTemplate
	prompt = strings.ReplaceAll(prompt, "{{.Title}}", title)
	prompt = strings.ReplaceAll(prompt, "{{.Duration}}", fmt.Sprintf("%d", duration))
	prompt = strings.ReplaceAll(prompt, "{{.Direction}}", direction)
	prompt = strings.ReplaceAll(prompt, "{{.Date}}", date)
	prompt = strings.ReplaceAll(prompt, "{{.PrimaryUser}}", primaryUser)
	prompt = strings.ReplaceAll(prompt, "{{.ParticipantCount}}", fmt.Sprintf("%d", participantCount))
	prompt = strings.ReplaceAll(prompt, "{{.Transcript}}", transcript)

	return prompt
}
