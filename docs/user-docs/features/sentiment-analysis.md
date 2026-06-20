---
title: "Understanding Sentiment Analysis"
slug: "sentiment-analysis"
category: "features"
order: 3
description: "Learn how Customer360 analyzes customer sentiment from communications"
---

# Understanding Sentiment Analysis

Sentiment analysis helps you understand how your customers are feeling based on their communications. Customer360 analyzes messages from Zendesk tickets, Gong calls, and emails to give you insight into customer satisfaction—so you can spot issues early and celebrate wins.

## What Sentiment Measures

Sentiment analysis looks at the **tone and attitude** of the customer in their communications. It helps you answer questions like:

- Is this customer frustrated or satisfied?
- Has the customer's mood improved or declined over time?
- Which accounts need immediate attention?

The system uses artificial intelligence to read through customer messages and identify emotional patterns—both positive (appreciation, satisfaction) and negative (frustration, anger).

---

## How Sentiment Scores Appear

In Customer360, sentiment is shown as colored indicators that make it easy to spot problems or opportunities at a glance:

| Color | Label | What It Means |
|-------|-------|---------------|
| <span style="color: #dc2627;">**Deep Red**</span> | Critical | Customer is very frustrated or angry |
| <span style="color: #f97316;">**Orange**</span> | At Risk | Customer is unhappy and may escalate |
| <span style="color: #d97706;">**Yellow/Amber**</span> | Neutral | Matter-of-fact, businesslike communication |
| <span style="color: #84cc16;">**Light Green**</span> | Positive | Customer is satisfied, friendly |
| <span style="color: #10b981;">**Green**</span> | Healthy | Customer is very happy, appreciative |

> **Note:** These colors appear on accounts, interactions, and in the sentiment trend chart to help you quickly identify which customers need attention.

---

## How Scores Are Calculated

### Communication Types Analyzed

Customer360 looks at sentiment across three main communication channels:

| Source | What's Analyzed | Notes |
|--------|-----------------|-------|
| **Zendesk** | Support tickets and customer comments | Uses speaker-aware analysis to focus on the customer's words only |
| **Gong** | Sales and customer success calls | Transcripts are analyzed for customer sentiment |
| **Email** | Email communications | Analyzes tone and emotional content |

Each interaction contributes to the overall sentiment picture for an account.

### How Recency Affects Scores

Recent interactions carry more weight than older ones. This means:

- A single negative message last week will impact current sentiment more than a positive message from three months ago
- When a customer's sentiment improves, you'll see it reflected quickly in the score
- The sentiment score represents the **current state** of the relationship, not a lifetime average

**Important:** When new comments are added to an existing support ticket, the previous sentiment scores are preserved. Each message's sentiment reflects how the customer felt at that moment in time. This gives you an accurate historical view of the conversation.

### Thread Context Matters

The system considers the full conversation context. For example, if a customer says "That's not what I meant" after a series of exchanges, the AI understands the context of that frustration within the broader conversation.

---

## Sentiment, Severity & Affect: What's the Difference?

Customer360 tracks two related but different metrics. Understanding both helps you take the right action.

### Sentiment (Customer Tone)

**What it measures:** How the customer *feels* and expresses themselves

**Examples:**
- "Thanks so much for your help!" → Positive sentiment
- "This is really frustrating" → Negative sentiment
- "Please send over the invoice" → Neutral sentiment

### Severity (Business Impact)

**What it measures:** How serious the issue is for the business

**Examples:**
- "Our entire system is down and we're losing money" → High severity (even if said calmly)
- "When you have a chance, could you update our logo?" → Low severity

| Severity | Color | Business Impact |
|----------|-------|-----------------|
| Critical | Red | Immediate escalation needed, business at risk |
| High | Orange | Blocking issue, needs prompt attention |
| Medium | Yellow | Significant but not blocking |
| Low | Gray | Minor issue, workaround exists |

> **Why Both Matter:** A customer could be polite (neutral/positive sentiment) while reporting a critical system failure (high severity). Understanding both helps you prioritize effectively.

### Affect (Emotional Intensity)

**What it measures:** How strong the emotion is, regardless of whether it is positive or negative

**Examples:**
- "This is absolutely amazing, we love it!" → High affect (strong positive)
- "I'm furious this is still broken" → High affect (strong negative)
- "Thanks, that helps" → Low affect (calm tone)

> **How to use it:** Affect adds urgency context. High affect signals emotionally charged moments that may need extra care, even when sentiment or severity alone looks moderate.

---

## Examples in Action

### Positive Sentiment Examples

**Zendesk Ticket:**
> "Just wanted to say thanks for the quick turnaround on the API integration. Our team is really happy with how smoothly everything went!"
>
> → **Positive** (appreciation, satisfaction)

**Email:**
> "Great call earlier. Really appreciate you walking through those features with us."
>
> → **Positive** (gratitude, friendly tone)

### Negative Sentiment Examples

**Zendesk Ticket:**
> "I've been waiting three days for a response and still nothing. This is unacceptable and we're losing customers because of this issue."
>
> → **Critical** (frustrated, angry, mentions business impact)

**Gong Call:**
> "Look, we've gone over this five times now. Nothing gets fixed and I'm tired of hearing the same excuses."
>
> → **Critical** (frustration, repeated issues)

### Neutral Sentiment Examples

**Zendesk Ticket:**
> "Please update the billing contact on our account to jane@company.com. Let me know when it's done."
>
> → **Neutral** (matter-of-fact, businesslike)

**Email:**
> "Hi, can you confirm the renewal date for our contract? Need to update our internal records."
>
> → **Neutral** (informational request, no emotion)

---

## Frequently Asked Questions

### Why did sentiment drop suddenly?

A sudden drop usually means a recent negative interaction. Check the latest support tickets, calls, or emails from that customer to understand what happened. Common causes:

- Unresolved support issues
- Product bugs or outages
- Billing problems
- Perceived lack of response

### How long does negative sentiment last?

Sentiment is based on recent communications, so it can improve quickly once issues are resolved. A successful support interaction or a positive email can shift sentiment back toward neutral or positive.

### What is "affect strength"?

You may see a small icon next to sentiment indicators:

- **Lightning bolt** (⚡) — Intense emotion (very angry or very happy)
- **Wave** (〰) — Moderate emotion present
- **Dash** (—) — Calm, measured communication

Affect strength tells you how emotionally intense the communication was, regardless of whether it was positive or negative.

### Can sentiment be wrong?

The AI analysis is highly accurate but not perfect. Sarcasm, humor, or industry-specific language can sometimes be misinterpreted. Use sentiment as a guide, not a definitive judgment. If sentiment seems off, read the actual messages to understand the full context.

### Why do some tickets show different sentiment than the account?

An individual ticket might show a different sentiment than the overall account. For example, a customer could have one very negative ticket but overall positive sentiment from other interactions. This is normal—the account score considers all communications over time.

---

## Tips for Using Sentiment Effectively

1. **Act on Critical and At-Risk sentiment** — These customers need attention quickly. A simple proactive outreach can turn things around.

2. **Look for trends, not just single data points** — Is sentiment improving or declining over time? The trend tells you more than any single score.

3. **Celebrate Healthy and Positive sentiment** — These are opportunities. Ask for referrals, testimonials, or expansion opportunities.

4. **Consider severity alongside sentiment** — A polite customer reporting a critical issue needs fast action, even if their sentiment is neutral.

5. **Check the actual communications** — Sentiment scores are a starting point. Reading the messages yourself gives you the full picture.

---

## Related Topics

- [Risk Scoring Methodology](/docs/features/risk-scoring) — Understanding how risk is assessed
- [Activity Timeline](/docs/features/activity-timeline) — Viewing all customer interactions
- [AI Chat & Search](/docs/features/ai-chat-search) — Getting help from the AI assistant
