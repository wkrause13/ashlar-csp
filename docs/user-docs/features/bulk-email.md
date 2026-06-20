---
title: "Bulk Email Campaigns"
slug: "bulk-email"
category: "features"
order: 6
description: "Send personalized bulk emails to contacts directly from Customer360"
---

# Bulk Email Campaigns

Bulk email lets you send personalized emails to multiple contacts at once, directly from Customer360. Whether you're announcing a new feature, following up on renewals, or reaching out to at-risk accounts—bulk email makes it easy to communicate at scale while keeping messages personal.

## What Is Bulk Email?

Bulk email is a **personalized mass communication tool** that sends individual emails through your connected Gmail account. Each recipient receives their own email with personalized content based on their profile information.

**Key things to know:**

- Emails are sent from **your personal Gmail account**—recipients see your email address as the sender
- Messages can be **personalized** with merge fields like first name, company name, and title
- Works seamlessly with **Saved Views**—email everyone in a filtered list with one click
- All sent emails are tracked in the campaign history for reference

> **Example:** After creating a saved view for "Accounts Renewing in Q1," you can select all contacts and send a personalized renewal check-in email to each one.

---

## Prerequisites

Before you can send bulk emails, you need to connect your Google account:

1. Go to **Settings** (click your profile in the top right)
2. Find the **Google Account** section
3. Click **Connect Google Account**
4. Authorize Customer360 to send emails on your behalf

**Important:** If you connected your Google account before the bulk email feature was added, you'll need to disconnect and reconnect to grant the additional sending permission.

### Reconnecting Your Google Account

If you see errors like "Gmail permissions expired" when sending:

1. Go to **Settings** → **Google Account**
2. Click **Disconnect**
3. Click **Connect Google Account** again
4. Complete the authorization flow

This grants the updated permissions needed for sending emails.

---

## Sending a Bulk Email Campaign

### Step 1: Select Recipients

You can start a bulk email from two places:

**From the Accounts Table:**
1. Navigate to the **Accounts** page
2. Apply filters or select a saved view to narrow down your list
3. Select the contacts you want to email using the checkboxes
4. Click the **Send Email** button in the toolbar

**From an Account Detail Page:**
1. Open any account's detail page
2. Select contacts from the contacts list
3. Click **Send Email**

### Step 2: Review and Add Recipients

The bulk email dialog shows your selected recipients in the left sidebar:

- Each recipient displays their name, email, and company
- A yellow dot indicates contacts without a linked profile (manual email addresses)
- Click the **X** button next to any recipient to remove them
- Use **Add Recipients** to include additional email addresses manually

**Adding Recipients Manually:**
1. Click **Add Recipients** to expand the input section
2. Enter a single email address and click **+** to add
3. Or paste multiple email addresses (comma or newline separated) and click **Add from Paste**

### Step 3: Compose Your Message

Write your email in the compose area:

**Subject Line:**
- Enter a compelling subject that will grab attention
- You can use merge fields in the subject (e.g., "{{first_name}}, quick update on your renewal")

**Message Body:**
- Write your message using the rich text editor
- Format text with bold, italic, lists, and links
- Insert merge fields using the **Insert Field** dropdown

### Step 4: Use Merge Fields for Personalization

Merge fields automatically insert recipient-specific information into your emails. Click **Insert Field** to add:

| Field | Inserts | Example |
|-------|---------|---------|
| `{{first_name}}` | Recipient's first name | "Hi Sarah" |
| `{{last_name}}` | Recipient's last name | "Dear Johnson" |
| `{{full_name}}` | Full name | "Dear Sarah Johnson" |
| `{{email}}` | Email address | "Confirming your email: sarah@acme.com" |
| `{{title}}` | Job title | "As VP of Engineering..." |
| `{{company_name}}` | Company name | "Great working with Acme Corp" |

**Tips for merge fields:**
- Fields without data will be replaced with empty text
- Preview your email to see how merge fields render for each recipient
- Use fallback phrasing that works even if a field is empty

### Step 5: Preview Your Email

Before sending, preview how each email will look:

1. Click the **Preview** tab at the top of the compose area
2. See the rendered email for the current recipient
3. Use the **left/right arrows** to preview emails for other recipients
4. Merge fields that couldn't be filled are highlighted in yellow
5. Switch back to **Edit** to make changes

### Step 6: Send the Campaign

When you're ready:

1. Click **Send Campaign**
2. Review the confirmation dialog showing recipient count and subject
3. Click **Send Now** to send all emails

Emails are sent immediately through your Gmail account. The status dialog shows results.

---

## Understanding Campaign Results

After sending, you'll see a results dialog showing:

- **Delivery Rate** — Percentage of emails sent successfully
- **Total** — Number of recipients in the campaign
- **Delivered** — Successfully sent emails
- **Failed** — Emails that couldn't be sent

### Handling Failed Emails

If some emails fail, the dialog lists each failed recipient with an error message:

| Error Message | What It Means | What to Do |
|---------------|---------------|------------|
| "Gmail permissions expired" | Your Google authorization needs renewal | Reconnect your Google account in Settings |
| "Invalid email address format" | The email address is malformed | Check the email address for typos |
| "Gmail rate limit exceeded" | Too many emails sent recently | Wait and try again later |
| "Gmail authorization expired" | Your token has expired | Reconnect your Google account in Settings |

### Retrying Failed Emails

Admin users can retry failed emails:

1. In the results dialog, click **Retry Failed Recipients**
2. Only failed emails will be re-sent
3. View updated results

---

## Daily Send Limits

To prevent abuse and stay within Gmail's limits, Customer360 enforces a daily send quota:

- The current quota is shown in the compose dialog header
- You'll see a warning if your campaign would exceed the limit
- The limit resets daily at midnight UTC

**If you hit the limit:**
- Wait until the next day when the quota resets
- Contact an admin if you need a higher limit

---

## Best Practices

### Write Personalized, Relevant Content

- Use merge fields to address recipients by name
- Reference their company or role when relevant
- Keep messages concise and actionable

### Use Saved Views for Targeting

Combine bulk email with saved views for effective campaigns:

1. Create a saved view for your target audience (e.g., "At-Risk Accounts")
2. Select contacts from that view
3. Send a message relevant to their situation

### Preview Before Sending

Always preview your email for a few different recipients to:

- Verify merge fields are working correctly
- Catch any awkward phrasing when fields are empty
- Ensure formatting looks correct

### Start Small

For your first campaigns:

- Start with a small test group (5-10 recipients)
- Verify emails are received and formatted correctly
- Then scale up to larger lists

### Monitor Your Campaigns

After sending, check:

- Campaign results in the status dialog
- Your Gmail "Sent" folder for confirmation
- Any bounce-back emails in your inbox

---

## Frequently Asked Questions

### Can recipients see that this is a bulk email?

No. Each recipient receives an individual email from your Gmail account. There's no indication it was sent as part of a bulk campaign.

### Will these emails show up in Customer360's activity timeline?

Yes. Bulk email campaigns are recorded as interactions and appear in the account's activity timeline.

### Can I schedule emails to send later?

Not currently. Emails are sent immediately when you click "Send Campaign."

### What happens if a recipient's email bounces?

Failed deliveries are recorded with error messages. You can view bounced emails in the Admin section under **Bulk Email Bounces**.

### Can I use HTML formatting in my emails?

Yes. The rich text editor supports formatting like bold, italic, links, and lists. Your formatting is preserved in the sent email.

### Who can send bulk emails?

Any user with a connected Google account can send bulk emails. Admin users have additional capabilities like retrying failed emails and adjusting send limits.

### Can I attach files to bulk emails?

Not currently. Bulk emails support text and rich formatting only. For attachments, send individual emails through Gmail.

---

## Admin Features

Administrators have additional bulk email capabilities:

### Adjusting Send Limits

1. Go to **Admin** → **Settings**
2. Find **Bulk Email Settings**
3. Adjust the **Daily Send Limit** as needed
4. Click **Save**

### Viewing Bounced Emails

1. Go to **Admin** → **Bulk Email Bounces**
2. View all failed deliveries across campaigns
3. Click **Dismiss** to clear reviewed bounces

### Retrying Failed Campaigns

Only admins can retry failed email deliveries:

1. Open a campaign with failures
2. Click **Retry Failed Recipients**
3. Failed emails are re-sent with updated status

---

## Related Topics

- [Saved Views](/docs/saved-views) — Filter accounts for targeted campaigns
- [Activity Timeline](/docs/activity-timeline) — View email campaigns in account history
- [Getting Started](/docs/getting-started) — Initial setup including Google account connection
