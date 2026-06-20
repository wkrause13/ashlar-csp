---
title: "Global AI Insights"
slug: "global-ai-insights"
category: "features"
order: 7
description: "Use AI-powered chat to explore your portfolio, find accounts, and discover insights"
---

# Global AI Insights

The Global AI Insights page is your AI-powered command center for exploring your entire customer portfolio. Ask questions in natural language to find accounts, analyze trends, and discover insights across your book of business.

## Accessing Global AI Insights

Click **Insights** in the navigation sidebar to open the Global AI Insights page.

## Page Overview

The Insights page has three main sections:

### Portfolio Summary Header

At the top of the page, you'll see a summary of your current portfolio:

- **Total Accounts** - The number of accounts in your portfolio (click to view the accounts list)
- **Total ARR** - Combined Annual Recurring Revenue across all accounts
- **Health Distribution** - Quick visual showing healthy (green), needs attention (amber), and at-risk (red) account counts

### Filter Bar

The Insights page respects all dashboard filters, including:

- **Saved Views** - Select a saved view to scope the AI to that subset of accounts
- **Date Range** - Filter to a specific time period
- **Custom Filters** - Any filters you've applied carry through to AI responses

> **Tip**: Use saved views to focus the AI on specific segments like "My Accounts" or "EMEA At-Risk".

### AI Chat Panel

The main chat panel is where you interact with the AI assistant. Type questions in natural language and receive intelligent responses with relevant account data.

## What You Can Ask

The AI Insights assistant can answer a wide variety of questions about your portfolio. Here are the main categories:

### Portfolio Overview Questions

Get high-level statistics about your book of business:

- "What's my portfolio health summary?"
- "How many accounts do I have?"
- "What's the total ARR across my accounts?"
- "How many accounts are at risk?"

### Finding Specific Accounts

Filter and find accounts using various criteria:

| Filter Type | Example Questions |
|-------------|-------------------|
| **Health Status** | "Show me at-risk accounts" / "Which accounts need attention?" |
| **ARR** | "Accounts over $100K ARR" / "High ARR at-risk accounts" |
| **Renewals** | "Accounts renewing in 30 days" / "Renewals this quarter" |
| **Ownership** | "Show Sarah's accounts" / "My accounts" / "Unassigned accounts" |
| **Region** | "EMEA accounts" / "APAC at-risk accounts" |
| **Products** | "Accounts using Gloo Gateway" |
| **Activity** | "Silent accounts with no activity in 2 weeks" |
| **Combined** | "Sarah's at-risk accounts over $50K renewing this month" |

### Semantic Search (Topic Search)

Find accounts based on what was discussed in interactions:

- "Which accounts mentioned pricing concerns?"
- "Find accounts discussing competitor products"
- "Who has talked about expansion plans?"
- "Accounts mentioning agentgateway in calls"

This searches across all interaction types: emails, calls, tickets, and meetings. The AI uses semantic understanding to find conceptually related content, not just keyword matches.

### Follow-Up Questions

The AI remembers your conversation context, so you can ask follow-up questions:

- **You:** "Show me at-risk accounts"
- **AI:** *[Shows list of at-risk accounts]*
- **You:** "Which of these are renewing soon?"
- **AI:** *[Filters to at-risk accounts with upcoming renewals]*

## Reading AI Responses

### Account Results

When the AI finds relevant accounts, they appear in a results table showing:

- **Account Name** - Click to open the Account 360 view
- **Health Status** - Current health indicator (green/amber/red)
- **ARR** - Annual Recurring Revenue
- **CSM Owner** - The assigned Customer Success Manager
- **Last Activity** - Most recent interaction date

For semantic searches, you'll also see **snippets** showing the relevant interaction content that matched your query.

### Status Indicators

While the AI is working, you'll see status indicators:

- **Thinking** - The AI is processing your question
- **Searching** - The AI is querying your account data
- **Responding** - The AI is formulating its answer

### New Account Badges

If an account appears in results that wasn't shown before in the conversation, it displays a "New" badge to help you track which accounts are newly surfaced.

## Using Chat Features

### Quick Suggestions

When you first open the chat, you'll see suggestion chips for common queries:

- "At-risk accounts"
- "Accounts renewing this month"
- "Accounts silent 2+ weeks"
- "High ARR accounts"

Click any suggestion to submit that query instantly.

### Full-Screen Mode

Click the expand icon (top right of the chat panel) to enter full-screen mode. This gives you more space for longer conversations. Press the minimize icon or click outside the panel to exit.

### Clear Chat

Click "Clear chat" to reset the conversation and start fresh. Your previous queries are stored in your browser session, so clearing removes them.

### Cancel a Query

If a response is taking too long or you want to ask something else, click the **Cancel** button that appears while streaming.

## Example Conversations

### Example 1: Finding At-Risk Accounts

**You:** Show me at-risk accounts with ARR over $100K

**AI:** I found 8 at-risk accounts with ARR over $100,000. Here are the accounts sorted by ARR:

*[Shows table with accounts, ARR, health status, and owners]*

**You:** Which of these are renewing in the next 60 days?

**AI:** 3 of these high-ARR at-risk accounts have renewals in the next 60 days:

*[Shows filtered table with renewal dates]*

### Example 2: Topic-Based Search

**You:** Which accounts have mentioned pricing concerns recently?

**AI:** I found 5 accounts that discussed pricing-related topics in the last 30 days:

*[Shows table with accounts and relevant snippets from interactions]*

The most common concerns were around seat pricing increases and enterprise tier costs.

### Example 3: Portfolio Health Check

**You:** What's my portfolio health summary?

**AI:** Your portfolio contains 127 accounts with $24.3M total ARR:

- **Healthy:** 98 accounts ($18.2M ARR) - 77%
- **Needs Attention:** 21 accounts ($4.8M ARR) - 17%
- **At Risk:** 8 accounts ($1.3M ARR) - 6%

You have 4 accounts with renewals in the next 30 days worth $890K combined.

## Tips for Better Results

### Be Specific

The more specific your question, the more targeted the results:

- "Accounts at risk" → Good
- "At-risk enterprise accounts over $200K ARR renewing Q1" → Better

### Use Natural Language

Ask questions like you would ask a colleague:

- "Which of Sarah's accounts haven't had any activity lately?"
- "Find accounts that mentioned our competitor in calls"

### Combine with Saved Views

Apply a saved view before asking questions to scope the AI's responses. For example, select "My Accounts" then ask "Which are renewing next quarter?"

### Use Follow-Ups

Build on previous answers rather than repeating context. The AI remembers the conversation.

## Troubleshooting

### "No accounts found"

If your query returns no results:

1. Try broader criteria (remove some filters)
2. Check if a saved view is limiting the scope
3. Rephrase your question

### Degraded Mode

If portfolio data fails to load, you'll see a warning banner but can still use the AI chat. Click "Retry" to attempt reloading the portfolio summary.

### Chat Not Responding

If the AI doesn't respond:

1. Check your internet connection
2. Click "Cancel" and try again
3. Refresh the page and re-enter your question

### Session Persistence

Your chat history is saved in your browser session. It will persist if you navigate away and return, but will be cleared when you close the browser tab or click "Clear chat".

---

**Related Features**:
- [Dashboard and 360 View](dashboard) - Overview of the main dashboard
- [Saved Views](saved-views) - Create filtered views for quick access
- [Sentiment Analysis](sentiment-analysis) - Understand how sentiment is calculated
- [Risk Scoring](risk-scoring) - Learn about account health calculations
