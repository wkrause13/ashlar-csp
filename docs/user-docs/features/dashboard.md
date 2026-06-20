---
title: "Dashboard and 360 View"
slug: "dashboard"
category: "features"
order: 1
description: "Understanding your portfolio dashboard and account 360 views"
---

# Dashboard and 360 View

The Customer360 dashboard gives you a complete picture of your portfolio's health at a glance. From here, you can quickly identify accounts that need attention and dive deep into any account's details.

## Dashboard Overview

When you first log in to Customer360, you'll see the main dashboard. This is your command center for managing all your customer relationships.

### Portfolio Health Banner

At the top of the dashboard, the Portfolio Health Banner shows you the big picture of your account portfolio:

- **My Portfolio** - Shows the total number of accounts you manage
- **Total ARR** - Displays your combined Annual Recurring Revenue across all accounts
- **Health Distribution** - A visual breakdown showing how many accounts are At Risk, Need Attention, or Healthy

![Annotated dashboard layout with numbered callouts for key widgets](/docs/screenshots/dashboard-annotated.svg)

**Callouts in the screenshot:**
1. Portfolio Health Banner
2. Upcoming / Action Required
3. Renewals Pipeline
4. High-Impact Alerts
5. Assessment Discrepancies
6. At-Risk Accounts Table

> **Tip**: The health distribution bar gives you an instant snapshot. If you see a lot of red, you know where to focus your attention today.

### Understanding Account Health

Accounts are grouped by their health status to help you prioritize:

| Health Status | Color | Meaning |
|--------------|-------|---------|
| **At Risk** | Red | These accounts need immediate attention. They may have declining sentiment, upcoming renewals, or other risk factors. |
| **Needs Attention** | Yellow | These accounts are showing warning signs. Proactive outreach can prevent them from becoming at-risk. |
| **Healthy** | Green | These accounts are doing well. Keep up the good work and maintain regular contact. |

### Health Distribution Bar

The colored bar below the portfolio banner visually shows the percentage breakdown:

- **Red portion** - Percentage of at-risk accounts
- **Yellow portion** - Percentage of accounts needing attention
- **Green portion** - Percentage of healthy accounts

A healthy portfolio should show mostly green, with minimal red.

## Dashboard Widgets

Below the portfolio banner, you'll find several widgets that surface important information and action items.

### Required Dashboard Widgets (Plain-English Guide)

These are the widget names you may hear referenced in training materials:

- **CSM Health Score** - The health score appears on the dashboard in the At-Risk Accounts table (1-5 scale) and in the portfolio health distribution. Click any account to see the full score details in the 360 view.
- **At Risk Accounts** - The At-Risk Accounts Table lists the accounts that need the most attention, with owners and health context.
- **Recent Activity** - The Upcoming / Action Required widget is your recent activity surface for tasks, renewals, and meetings tied to accounts.
- **Sentiment Trends** - Sentiment signals appear in High-Impact Alerts and in the Renewals Pipeline overlay. For a full trend line, open the Sentiment tab in an account's 360 view.

### Action Required / Upcoming Items

This widget shows you tasks that need your attention soon:

- **Action Required** - Items that need immediate follow-up (overdue tasks, critical alerts, etc.)
- **Upcoming Items** - Tasks and events coming up in the next few days

Click any item to jump directly to the relevant account or task.

### Renewals Pipeline

The Renewals Pipeline widget displays upcoming account renewals:

- Renewals are shown chronologically
- Each renewal shows the account name, renewal date, and ARR amount
- Sentiment overlay indicates the account's current health status

> **Why it matters**: Use this widget to plan renewal outreach. Accounts with poor sentiment may need extra attention before renewal conversations.

### High-Impact Alerts

This widget highlights accounts with severe negative sentiment:

- These accounts have recently received very negative feedback
- They may be at risk of churn
- Prioritize outreach to these accounts immediately

> **Callout**: High-impact alerts are based on sentiment analysis from customer interactions. A single negative support ticket or meeting can trigger an alert.

### Assessment Discrepancies

This widget shows where your CSM health assessment differs from what sentiment analysis detects:

- **CSM Health > Sentiment** - You rated the account healthier than sentiment suggests. Consider reviewing recent interactions.
- **Sentiment > CSM Health** - Sentiment is more positive than your assessment. The account might be healthier than you thought.

These discrepancies help you catch accounts that may need reassessment.

### At-Risk Accounts Table

The At-Risk Accounts table provides a detailed, filterable view of all at-risk accounts:

| Column | Description |
|--------|-------------|
| Account Name | Click to view the account's 360 view |
| CSM Owner | The CSM responsible for the account |
| Health Score | The current CSM health score (1-5) |
| Sentiment | Recent sentiment trend (positive/negative/neutral) |
| ARR | Annual Recurring Revenue |
| Actions | Quick actions like Log Activity or Create Task |

Use the filters to find specific at-risk accounts by owner, health score, or other criteria.

## Accessing Account 360 View

The Account 360 view is where you'll find detailed information about a single account. There are two ways to access it:

### From the Dashboard

1. On the dashboard, find the account you want to view
2. Click on the account name or card
3. The Account 360 view will open

### From the Accounts Page

1. Click "Accounts" in the navigation sidebar
2. Search or browse to find the account
3. Click the account name to open the 360 view

![Annotated Account 360 view showing header, tabs, main content, and summary rail](/docs/screenshots/account-360-annotated.svg)

## Account 360 View Layout

The Account 360 view is organized into three main sections:

1. **Account Header** - Key account information and actions
2. **Summary Rail** - Collapsible sidebar with essential metrics
3. **Account Tabs** - Detailed information organized by topic

### Account Header

The header appears at the top of every Account 360 page:

- **Account Name** - The name of the company
- **Salesforce Link** - Opens the account in Salesforce (if connected)
- **Status Chips** - Quick status indicators:
  - Lifecycle Phase (e.g., Onboarding, Active, Renewal)
  - Production Status (e.g., Live, Pilot, Churned)
  - CS Top 30 (indicates if this is a top priority account)
- **Action Buttons**:
  - **Log Activity** - Record an interaction with the account
  - **Create Task** - Create a follow-up task
  - **Edit Account** - Modify account details

### Summary Rail (Key Metrics)

The Summary Rail is a collapsible sidebar on the right side of the Account 360 view. It contains the most important information about the account at a glance.

> **Tip**: Click the collapse button (chevron) to hide or show the Summary Rail. This gives you more screen space for the tab content.

#### Ownership

The Summary Rail shows who owns different aspects of the account:

| Field | Description |
|-------|-------------|
| **Account Owner** | Primary owner from your CRM |
| **CSM Owner** | Customer Success Manager responsible |
| **CSA Owner** | Customer Success Analyst (if assigned) |
| **CSE Owner** | Customer Success Engineer (if assigned) |

#### Financial Information

- **ARR** - Annual Recurring Revenue from this account
  - Shows the total contract value
  - Important for prioritizing accounts and renewal planning

#### Health Score

The CSM Health Score is your assessment of the account's overall health:

| Score | Label | Color |
|-------|-------|-------|
| 1 | Very Bad | Red |
| 2 | Bad | Orange |
| 3 | Neutral | Yellow |
| 4 | Good | Green |
| 5 | Very Good | Emerald |

> **How to use**: The health score should reflect your holistic view of the account, including product adoption, relationship strength, and renewal likelihood.

#### Products and Assets

- **Assets / Products** - Lists the products or solutions this account has purchased
  - Shows each product with its status and quantity
  - Click to view more details about each asset

#### Renewals

- **Upcoming Renewals** - Shows any upcoming renewal dates
  - Displays the renewal date and contract value
  - Use this to plan renewal outreach and ensure smooth renewal conversations

#### Additional Details

- **Region** - Geographic region for the account
- **Production Status** - Current production status (Live, Pilot, Implementing, etc.)
- **Success Plan** - Link to the account's success plan (if one exists)
- **Last Touch** - Date of your most recent interaction with the account
- **Next Touch** - Date of your next scheduled activity

> **Why Last/Next Touch matters**: These dates help you maintain regular contact. If "Last Touch" was long ago, consider reaching out. If "Next Touch" is coming up, make sure you're prepared.

### Account Tabs Navigation

The main area of the Account 360 view is organized into tabs. Each tab focuses on a specific aspect of the account.

![Annotated Account 360 tabs showing the primary navigation options](/docs/screenshots/account-tabs-annotated.svg)

#### Overview Tab

The Overview tab provides a summary of key account information:

- Account details and status
- Recent highlights and concerns
- Quick access to important information

Think of this as the "executive summary" for the account.

### Activity Timeline (Overview Tab)

The Overview tab includes an **Activity Timeline** panel that shows recent interactions and events in time order. It helps you see what happened most recently without switching tabs.

#### Contacts Tab

The Contacts tab shows all people associated with this account:

- **Contact Name** and **Title**
- **Email** - Click to compose an email
- **Relationship** - Primary champion, economic buyer, technical contact, etc.
- **Last Activity** - When you last interacted with this contact

> **Best Practice**: Keep contact information current. Knowing the right people to contact is key to account success.

#### Assets Tab

The Assets tab lists all products and services the account has purchased:

- **Product Name** - What they bought
- **Quantity** - How many seats, licenses, or units
- **Status** - Active, Trial, Expired, etc.
- **Start Date** - When they started using the product
- **End Date** - When the contract or term ends

Use this tab to understand the account's investment in your products.

#### Opportunities Tab

The Opportunities tab shows sales opportunities for this account:

- **Opportunity Name** - Description of the opportunity
- **Stage** - Where it is in the sales process
- **Value** - Potential revenue
- **Close Date** - Expected closing date
- **Owner** - Who owns this opportunity

This helps you see upsell and cross-sell potential.

#### Sentiment Tab

The Sentiment tab shows sentiment analysis from customer interactions:

- **Sentiment Timeline** - Visual chart showing sentiment over time (trend line)
- **Recent Sentiment** - Color-coded by positive (green), neutral (gray), or negative (red)
- **Sentiment Sources** - Where the sentiment comes from (support tickets, meetings, emails, etc.)

> **Learn more**: For a deeper understanding of sentiment analysis, see [Understanding Sentiment Analysis](sentiment-analysis).

#### Support Tab

The Support tab shows customer support activity:

- **Recent Tickets** - Latest support tickets and their status
- **Ticket Status** - Open, In Progress, Resolved, Closed
- **Priority** - How urgent the ticket is
- **Age** - How long the ticket has been open

Monitor this tab for support issues that may affect account health.

#### GitHub Issues Tab

For technical accounts, the GitHub Issues tab shows:

- **Open Issues** - Active GitHub issues linked to this account
- **Issue Labels** - Categories and priorities
- **Assignees** - Who is working on each issue
- **Status** - Open, In Progress, Closed

This helps you stay informed about technical issues affecting the account.

#### Data / Details Tab

The Data/Details tab provides raw account data:

- **Field Mappings** - How data from your CRM maps to Customer360
- **Sync Information** - When data was last updated
- **Technical Details** - IDs, timestamps, and other metadata

This tab is mainly for reference and troubleshooting.

## Navigating Within a Long Page

Most sections are accessible via tabs. Within a tab, you can also scroll to move between sections (for example, the Overview tab includes both summary cards and the activity timeline).

## Navigating Between Accounts

Once you're in an Account 360 view, you can navigate to related accounts:

1. **Search** - Use the search bar to find another account
2. **Back to Dashboard** - Click "Dashboard" in the sidebar to return to the main view
3. **Accounts Page** - Click "Accounts" in the sidebar to browse all accounts

## Quick Reference: Common Tasks

| Task | How to Do It |
|------|--------------|
| **View an account's details** | Click the account name from the dashboard or Accounts page |
| **Log an activity** | Click "Log Activity" in the account header |
| **Create a follow-up task** | Click "Create Task" in the account header |
| **Check account health** | Look at the CSM Health Score in the Summary Rail |
| **Review sentiment** | Click the Sentiment tab to see sentiment over time |
| **See upcoming renewals** | Check the Summary Rail or Renewals Pipeline widget |
| **Find at-risk accounts** | Look at the At Risk Accounts table on the dashboard |

---

**Next Steps**:
- Explore your portfolio with [Global AI Insights](global-ai-insights) to find accounts and discover patterns
- Learn more about the [Activity Timeline](activity-timeline) feature
- Understand how [Sentiment Analysis](sentiment-analysis) helps identify at-risk accounts
- Read about [Risk Scoring](risk-scoring) to see how Customer360 calculates account health
