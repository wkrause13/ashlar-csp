---
title: "Activity Timeline"
slug: "activity-timeline"
category: "features"
order: 2
description: "Understanding the activity timeline and using filters to find specific interactions"
---

# Activity Timeline

The Activity Timeline shows every interaction with your customer in one place. You can see support tickets, calls, meetings, emails, and more—all organized by date so you can quickly understand your customer's history.

## Where to Find the Timeline

1. Go to any account from the [Dashboard](dashboard)
2. Click on the account name to open the Account 360 view
3. The Activity Timeline appears in the Overview tab

![Activity Timeline location in Account 360 view](/docs/screenshots/activity-timeline-location.png)

## What You'll See

The timeline displays activities as cards along a vertical line. Each card shows:

- **Activity type icon** (color-coded by type)
- **Title** of the activity
- **Date and time** when it occurred
- **Source** where the activity came from
- **Brief summary** of the content

Activities are grouped by time period:
- **Today** — Activities from the current day
- **This Week** — Activities from the past 7 days
- **Older** — Activities grouped by month

---

## Data Sources

The Activity Timeline pulls information from five different systems to give you a complete picture of customer interactions.

| Source | What It Shows | Examples |
|--------|---------------|----------|
| **Zendesk** | Support tickets and conversations | Open tickets, resolved issues, customer questions |
| **Gong** | Recorded calls and meetings | Sales calls, check-in calls, demo recordings |
| **Asana** | Tasks and project activities | Implementation tasks, feature requests, action items |
| **Google Calendar** | Scheduled meetings and events | QBRs, training sessions, sync meetings |
| **Salesforce** | Sales activities and opportunities | Opportunity updates, deal progress, account changes |

> **Tip:** If you don't see activities from a particular source, check with your administrator to ensure the integration is connected.

---

## Using Filters

Filters help you find specific activities quickly. Click the **Filters** button above the timeline to open the filter panel.

![Filter panel with multiple filter options](/docs/screenshots/activity-timeline-filters.png)

### Date Range Filters

Narrow down activities to a specific time period:

| Preset | What It Shows |
|--------|---------------|
| **Today** | Only activities from today |
| **This Week** | Activities from the past 7 days |
| **This Month** | Activities from the current calendar month |
| **Last 30 Days** | Activities from the past 30 days |
| **Last 90 Days** | Activities from the past 90 days |
| **Custom** | Pick your own start and end dates |

### Activity Type Filters

Show only certain types of activities:

- **Calls** — Phone calls and Gong recordings
- **Emails** — Email communications
- **Meetings** — Calendar events and scheduled meetings
- **Tickets** — Zendesk support tickets
- **Notes** — Internal notes and comments
- **Slack** — Slack messages (if connected)
- **Deploys** — Deployment activities

You can select multiple types at once. For example, select both "Calls" and "Meetings" to see all voice interactions.

### Contact Filter

Filter activities by a specific person at the customer's company. This is helpful when you want to see all interactions with a particular stakeholder.

### User Filter

Filter activities by a specific team member on your side. Use this to see what a particular CSM or sales rep has done with the account.

### Removing Filters

- **Remove one filter:** Click the X on any active filter chip
- **Clear all filters:** Click the "Clear All" button

---

## Sorting Options

Change how activities are ordered using the sort dropdown above the timeline.

| Sort Option | How It Works |
|-------------|--------------|
| **Newest First** | Most recent activities at the top (default) |
| **Oldest First** | Oldest activities at the top |
| **Most Relevant** | Pinned activities first, then by importance |
| **By Contact** | Groups all activities by the person involved |

> **Best Practice:** Use "Most Relevant" when preparing for a customer meeting. Pinned items and high-priority activities appear first.

---

## Activity Type Icons

Each activity type has a unique icon and color to help you scan the timeline quickly.

| Type | Icon | Color | Description |
|------|------|-------|-------------|
| **Call** | Phone | Green | Phone calls and recorded conversations |
| **Email** | Envelope | Blue | Email communications |
| **Meeting** | Calendar | Purple | Scheduled meetings and calendar events |
| **Ticket** | Ticket | Red | Support tickets from Zendesk |
| **Note** | Document | Yellow | Internal notes and comments |
| **Slack** | Message bubble | Pink | Slack messages and threads |
| **Deploy** | Rocket | Gray | Deployment and release activities |

### Pinned Activities

Important activities can be pinned for easy access. Pinned activities display:
- A **pin icon** next to the activity
- An **amber/gold color** background
- Appear **first** when using "Most Relevant" sort

---

## Viewing Activity Details

Click on any activity card to see the full details.

![Activity detail modal showing full information](/docs/screenshots/activity-detail-modal.png)

The detail view shows:

- **Full content** of the activity (email body, call transcript, ticket description)
- **Participants** involved in the activity
- **Attachments** if any are available
- **Related activities** connected to this one
- **Sentiment score** showing the tone of the interaction (see [Sentiment Analysis](sentiment-analysis))

To close the detail view, click the X button or click outside the modal.

---

## Common Use Cases

### Find All Support Tickets for This Account

1. Click the **Filters** button
2. Under Activity Type, select only **Tickets**
3. Set the date range to the period you want to review
4. Click **Apply Filters**

The timeline now shows only support tickets, making it easy to review the customer's support history.

### See All Meetings with a Specific Contact

1. Click the **Filters** button
2. Under Activity Type, select **Meetings**
3. Under Contact, select the person's name
4. Click **Apply Filters**

You'll see every meeting that included that contact.

### Review Recent Sentiment-Related Activities

1. Sort by **Most Relevant** to see high-priority activities first
2. Look for activities with sentiment indicators
3. Click on activities with negative sentiment to understand the issues

For more on sentiment, see [Understanding Sentiment Analysis](sentiment-analysis).

### Check Upcoming Renewal-Related Activities

1. Click the **Filters** button
2. Set a **Custom** date range covering the renewal period
3. Select **Meetings** and **Calls** under Activity Type
4. Review scheduled touchpoints leading up to renewal

---

## Visual Examples

### Unfiltered Timeline

The default view shows all activity types from all sources:

![Unfiltered timeline showing all activity types](/docs/screenshots/activity-timeline-unfiltered.png)

### Filtered Timeline

With filters applied, you see only matching activities. Active filters appear as chips above the timeline:

![Filtered timeline showing only support tickets](/docs/screenshots/activity-timeline-filtered.png)

### Most Relevant Sort View

When sorted by "Most Relevant," pinned activities appear at the top with amber highlighting:

![Most Relevant sort showing pinned activities first](/docs/screenshots/activity-timeline-most-relevant.png)

### Active Filter Chips

Active filters display as removable chips. Click X to remove any filter:

![Active filter chips showing applied filters](/docs/screenshots/activity-timeline-filter-chips.png)

---

## Tips and Best Practices

> **Tip:** Use date filters to focus on specific time periods when preparing for customer meetings or quarterly reviews.

> **Tip:** Combine type and date filters for precise results. For example, "Tickets from Last 30 Days" quickly shows recent support issues.

> **Tip:** Sort by "Most Relevant" before customer calls to see the most important recent activities first.

> **Tip:** Pin important activities (like escalations or key decisions) so they're always easy to find.

---

## Troubleshooting

### I don't see any activities

- Check that the date range filter isn't set too narrow
- Clear all filters and try again
- Ask your administrator to verify the integrations are connected

### Activities are missing from a specific source

- The integration may need to be reconnected
- There may be a sync delay—check back in a few minutes
- Contact your administrator to check the integration status

### I can't find a specific activity

- Try using the search feature instead of filters
- Check if the activity falls outside your current date range
- The activity may be associated with a different account

---

## Related Documentation

- [Dashboard and 360 View](dashboard) — Learn about the account overview
- [Sentiment Analysis](sentiment-analysis) — Understand sentiment scores on activities
- [Risk Scoring](risk-scoring) — See how activities affect account risk
