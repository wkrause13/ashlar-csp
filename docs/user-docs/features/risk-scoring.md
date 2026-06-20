---
title: "Risk Scoring Methodology"
slug: "risk-scoring"
category: "features"
order: 4
description: "Understand risk levels and what actions to take"
---

# Risk Scoring Methodology

Risk scoring helps you identify which accounts are most likely to churn or need attention before renewal. Customer360 combines sentiment analysis and engagement patterns to give each account a risk level—so you can prioritize your time effectively.

## What is Risk Scoring?

Risk scoring measures **the likelihood that an account will churn or need intervention**. It answers questions like:

- Which accounts are most at risk of leaving?
- Which customers are healthy and might be expansion opportunities?
- Where should I focus my time today?

The system calculates risk by analyzing:

1. **Customer sentiment** — How customers feel based on their communications
2. **Sentiment trend** — Whether sentiment is improving or declining over time
3. **Engagement levels** — How recently and how often customers interact

A single risk score is generated for each account, with more weight given to recent interactions and the current sentiment trend.

---

## Understanding Risk Levels

Every account in Customer360 is assigned one of four risk categories. These appear as colored indicators throughout the UI—on account cards, in the dashboard, and on account detail views.

### 🔴 Critical

**Immediate attention required.**

Accounts marked as Critical are showing severe signs of distress. These accounts may be:

- Very negative sentiment (frustrated or angry customer communications)
- Rapidly declining sentiment trend
- At high risk of churn in the near term

**Critical accounts need escalation and immediate action.**

| Trigger | Example |
|---------|---------|
| Sentiment below -0.3 | Customer has multiple very negative support tickets |
| Negative sentiment + rapid decline | Customer sentiment dropped from neutral to very negative in a short time |

### 🟡 Warning

**Concerning—monitor closely and take proactive action.**

Warning level accounts are showing signs of trouble but may still be recoverable with timely intervention. These accounts may have:

- Moderately negative sentiment, OR
- A declining sentiment trend (even with neutral or positive current sentiment)
- Low engagement or infrequent interactions

**Warning accounts need proactive outreach to prevent further decline.**

| Trigger | Example |
|---------|---------|
| Sentiment between -0.3 and -0.1 | Customer has some negative tickets but overall mood is mixed |
| Declining trend (any sentiment) | Account sentiment is neutral today but has been trending downward week-over-week |

### ⚪ Neutral

**Neither healthy nor at-risk—standard monitoring.**

Neutral accounts have sentiment that is neither positive nor negative. These customers are:

- Businesslike in their communications
- Not showing strong positive or negative signals
- Stable with no significant changes in sentiment

**Neutral accounts should be monitored for changes.**

### 🟢 Healthy

**Positive relationship—maintain and nurture.**

Healthy accounts have positive sentiment and are doing well. These customers are:

- Satisfied with the product/service
- Positive, friendly communications
- Stable or improving sentiment trend

**Healthy accounts are opportunities for referrals, testimonials, and expansion.**

---

## What Factors Affect Risk?

Risk scoring considers three main factors. Understanding these helps you interpret why an account is flagged and what you can do about it.

### 1. Customer Sentiment

The biggest factor in risk scoring is **how the customer feels**. Sentiment analysis reads customer communications (support tickets, emails, calls) and detects emotional tone.

- **Negative sentiment** → Increases risk score
- **Positive sentiment** → Decreases risk score

> **Learn more:** See [Understanding Sentiment Analysis](/docs/features/sentiment-analysis) for details on how sentiment is calculated.

### 2. Sentiment Trend (The "Direction")

Risk isn't just about how customers feel *now*—it's also about **which way things are heading**. The system tracks whether sentiment is improving or declining over time.

- **Declining trend** → Increases risk (even if current sentiment is neutral)
- **Improving trend** → Decreases risk (shows recovery in progress)

The trend is calculated by measuring the slope of sentiment changes over time. A steep decline amplifies risk more than a gradual one.

### 3. Engagement Levels

Low engagement can be an early warning sign. If a customer suddenly stops interacting, something may have changed.

- **No recent interactions** → Risk increases
- **Regular positive contact** → Risk decreases

> **Note:** Engagement is considered alongside sentiment. A customer with low engagement but positive sentiment is different from one with low engagement and negative sentiment.

### How the Risk Score is Calculated

The risk score combines sentiment and trend using a weighted formula:

```
Risk Score = (Current Sentiment × 67%) + (Trend Penalty × 33%)
```

- **Current sentiment** (67% weight) — How the customer feels right now
- **Trend penalty** (33% weight) — Whether sentiment is declining, and how quickly

A higher risk score means the account is more at risk. The score is then mapped to one of the four risk categories (Critical, Warning, Neutral, Healthy).

---

## How to View Risk Factors

Seeing an account flagged as at-risk is only the first step. Here's how to dig into the details.

### From the Dashboard

1. Look at the **At-Risk Accounts** table on the dashboard
2. Click on any account name to open the Account 360 view

### From the Account 360 View

1. Open any account
2. Look at the **Summary Rail** on the left side
3. The risk indicator appears near the CSM Health Score

### Viewing Sentiment Details

To understand *why* an account has a particular risk level:

1. Click the **Sentiment** tab in the Account 360 view
2. Review the **Sentiment Timeline** chart — this shows sentiment over time
3. Look for patterns:
   - Sudden drops (may indicate a specific incident)
   - Gradual decline (may indicate ongoing issues)
   - Recent improvements (may indicate recovery)

### Filtering for At-Risk Accounts

To find all accounts at a specific risk level:

1. Go to the **Accounts** page
2. Use the **Health Status** or **Risk Level** filter
3. Select the risk level you want to view (Critical, Warning, etc.)
4. The table updates to show only matching accounts

> **Tip:** Create a [Saved View](/docs/features/saved-views) for at-risk accounts to quickly access them anytime.

---

## What to Do for Each Risk Level

Risk levels are actionable. Here's what to do for each category.

### 🔴 Critical: Immediate Action Required

When an account is Critical, time matters. Take these steps:

**Immediate Actions (Today)**
- [ ] Escalate to account owner or manager
- [ ] Review recent negative communications to understand the issue
- [ ] Reach out to the customer directly—acknowledge their frustration
- [ ] Check for open support tickets and ensure they're being handled

**Short-Term Actions (This Week)**
- [ ] Schedule a meeting with the customer to discuss concerns
- [ ] Involve product or engineering if a technical issue is causing problems
- [ ] Create a recovery plan with clear next steps and timelines
- [ ] Document all actions in the account timeline

**Longer-Term Actions**
- [ ] Conduct a post-mortem to understand how the account reached Critical status
- [ ] Review with the team to prevent similar situations with other accounts

> **Remember:** Critical accounts can often be saved with prompt, genuine attention. The key is acting quickly and showing the customer you care.

### 🟡 Warning: Proactive Engagement

Warning accounts haven't reached a crisis point, but they're heading in the wrong direction. Proactive action can prevent them from becoming Critical.

**Recommended Actions**
- [ ] Schedule a check-in call or meeting
- [ ] Review recent support tickets for issues
- [ ] Ask open-ended questions: "How are things going?" "Is there anything we can do better?"
- [ ] Consider scheduling a QBR (Quarterly Business Review) to align on goals
- [ ] Look for opportunities to add value—training, resources, or best practices

**Monitoring**
- [ ] Check sentiment weekly to see if it's improving or declining
- [ ] Note any changes in engagement patterns
- [ ] Follow up on any commitments made to the customer

> **Tip:** Warning accounts often respond well to proactive outreach. Reaching out before things get worse shows you're paying attention.

### ⚪ Neutral: Standard Monitoring

Neutral accounts are stable but not necessarily thriving. Keep them on your radar.

**Recommended Actions**
- [ ] Maintain regular contact according to your cadence
- [ ] Watch for changes in sentiment or engagement
- [ ] Look for opportunities to move the account to Healthy

> **Opportunity:** Neutral accounts with positive sentiment trends are good candidates for expansion conversations or referral requests.

### 🟢 Healthy: Nurture and Grow

Healthy accounts are doing well. Don't ignore them—nurture the relationship.

**Recommended Actions**
- [ ] Continue regular check-ins
- [ ] Ask for referrals or testimonials
- [ ] Explore expansion or upsell opportunities
- [ ] Invite them to provide feedback, beta test new features, or participate in user groups
- [ ] Share their success stories internally

> **Celebrate wins:** When an account moves from Warning or Critical to Healthy, note what worked. Those insights can help other accounts.

---

## Examples: How Risk Changes Over Time

Understanding how accounts move between risk levels helps you spot patterns and take action early.

### Example 1: Gradual Decline (Healthy → Warning → Critical)

**Timeline:**

| Phase | Sentiment | Trend | Risk Level | What Happened |
|-------|-----------|-------|------------|---------------|
| Month 1 | Positive (0.3) | Stable | 🟢 Healthy | Customer happy, regular contact |
| Month 2 | Neutral (0.0) | Declining | ⚪ Neutral | Sentiment drops slowly, unnoticed |
| Month 3 | Negative (-0.2) | Declining | 🟡 Warning | Customer has multiple unresolved tickets |
| Month 4 | Very Negative (-0.4) | Rapid decline | 🔴 Critical | Frustrated customer considers canceling |

**What could have helped:**
- Noticing the decline in Month 2 and reaching out proactively
- Addressing the unresolved tickets in Month 3 before sentiment worsened
- Regular sentiment monitoring to catch trends early

### Example 2: Single Incident vs. Persistent Decline

**Scenario A: Single Negative Incident**
- Customer has one very negative support ticket
- Sentiment drops temporarily but returns to neutral
- **Result:** Risk may spike briefly, but if the issue is resolved quickly, risk returns to Neutral or Healthy

**Scenario B: Persistent Decline**
- Customer has multiple negative tickets over several weeks
- Each interaction is slightly worse than the last
- **Result:** Risk increases steadily and may reach Critical if not addressed

> **Key Insight:** The trend matters as much as the current sentiment. A single bad ticket is different from a pattern of negativity.

### Example 3: Recovery (Critical → Warning → Healthy)

**Timeline:**

| Phase | Sentiment | Trend | Risk Level | Action Taken |
|-------|-----------|-------|------------|--------------|
| Week 1 | Very Negative (-0.4) | Declining | 🔴 Critical | Account flagged, CSM reaches out immediately |
| Week 2 | Negative (-0.2) | Improving | 🟡 Warning | Issue resolved, customer feels heard |
| Week 3 | Neutral (0.0) | Improving | ⚪ Neutral | Regular check-in, customer satisfied |
| Week 4 | Positive (0.2) | Stable | 🟢 Healthy | Relationship recovered |

**What worked:**
- Immediate escalation and outreach
- Resolving the underlying issue quickly
- Follow-through to ensure customer satisfaction

---

## Frequently Asked Questions

### Why did an account's risk level change suddenly?

A sudden change usually means a recent significant interaction—either very positive or very negative. Check the Sentiment tab to see what happened.

### An account is Critical but the customer hasn't complained. Is this wrong?

Not necessarily. The customer may be frustrated but not saying so directly. Sentiment analysis picks up on tone, not just explicit complaints. Reach out proactively—you might catch an issue before it escalates.

### How often are risk scores updated?

Risk scores are updated when new sentiment data is available—typically after new support tickets, calls, or emails are processed. This means scores reflect the most recent data.

### Can I override the risk level?

The risk level is calculated automatically based on sentiment and trend data. However, your CSM Health Score (1-5) is your independent assessment. Use both to get a complete picture.

### What's the difference between CSM Health Score and Risk Level?

- **CSM Health Score** — Your holistic assessment based on product adoption, relationship strength, renewal likelihood, and other factors you know about.
- **Risk Level** — An automated calculation based primarily on sentiment analysis and trend.

Use both together. For example, an account might have a good CSM Health Score but a Warning risk level if sentiment has recently declined.

---

## Tips for Using Risk Scoring Effectively

1. **Don't ignore Critical accounts** — These need immediate attention. Every day matters.

2. **Look at trends, not just the current level** — An account at Warning that's improving is different from one at Warning that's declining.

3. **Use risk levels to prioritize your time** — Focus on Critical and Warning accounts first, then maintain Neutral and Healthy accounts.

4. **Understand the "why"** — Always check the Sentiment tab to understand why an account has a particular risk level.

5. **Act on Warning accounts before they become Critical** — Proactive outreach is much easier than crisis recovery.

6. **Document your actions** — When you take steps to help an at-risk account, log the activity. This helps you see what worked over time.

---

## Related Topics

- [Understanding Sentiment Analysis](/docs/features/sentiment-analysis) — How Customer360 analyzes customer sentiment
- [Activity Timeline](/docs/features/activity-timeline) — Viewing all customer interactions in one place
- [Saved Views and Tables](/docs/features/saved-views) — Creating custom views for at-risk accounts
- [Dashboard and 360 View](/docs/features/dashboard) — Navigating accounts and understanding the dashboard
