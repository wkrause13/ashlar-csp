---
title: "Saved Views and Data Tables"
slug: "saved-views"
category: "features"
order: 5
description: "Learn how to create and manage saved views for quick access to filtered account lists"
---

# Saved Views and Data Tables

Saved views let you quickly access filtered account lists without having to reapply filters every time. Whether you want to see your at-risk accounts, accounts assigned to a specific CSM, or accounts with a particular health score—saved views make it one click away.

## What Are Saved Views?

A saved view is a **personal filter preset** that remembers your filter settings. Instead of selecting the same filters repeatedly, you can save them once and access your custom list instantly from the sidebar.

**Key things to know:**

- Saved views are **personal to you**—each user has their own set of views
- Views are based on the filters you apply: CSM, health score, risk level, and custom fields
- You can create as many views as you need for different workflows
- Views can be edited or deleted anytime as your needs change

> **Example:** A CSM might create views like "My At-Risk Accounts," "Enterprise Accounts > $1M ARR," or "Renewing This Quarter" to quickly access these lists throughout the day.

---

## How to Apply Filters

Before saving a view, you need to apply the filters that define your list. Here are the filter options available:

### Filter Options

| Filter | What It Does | Example Use |
|--------|--------------|-------------|
| **CSM** | Shows accounts assigned to a specific customer success manager | "Show only Sarah's accounts" |
| **Health Score** | Filters by overall account health status | "Show only 'At Risk' accounts" |
| **Risk Level** | Filters by churn risk assessment | "Show 'Critical' or 'Warning' risk accounts" |
| **Custom Fields** | Filters by any mapped Salesforce field | "Show accounts with 'Enterprise' segment" |

### Applying Filters

1. Start from the main Accounts page
2. Click the **Filters** button to open the filter panel
3. Select each filter you want to apply:
   - Choose a CSM from the dropdown, or
   - Select health score options (Healthy, At Risk, Critical), or
   - Pick a risk level (Critical, Warning, Healthy), or
   - Enter values for custom fields
4. The account table updates automatically as you apply filters

> **Tip:** You can combine multiple filters. For example, show "At Risk" health score AND "Critical" risk level to find accounts that need immediate attention.

---

## How to Save a View

Once you've applied your filters, save them as a view for quick access:

1. Apply your desired filters using the steps above
2. Click the **Save View** button (appears when filters are active)
3. Enter a **name** for your view—choose something descriptive you'll recognize later
4. Click **Save**

Your view is now saved and appears in the sidebar under "Saved Views."

### Naming Your Views

Choose clear, descriptive names so you can quickly find the right view:

| Good Names | Less Helpful Names |
|------------|-------------------|
| "At-Risk Enterprise Accounts" | "View 1" |
| "Renewing in Q1" | "My Stuff" |
| "Sarah's High Priority" | "Test" |
| "West Region - Health Score Warning" | "Accounts" |

---

## Accessing Saved Views

After saving views, you can access them instantly from the sidebar:

1. Look for the **Saved Views** section in the left sidebar
2. Click on any saved view name
3. The account table updates to show only accounts matching your saved filters

**That's it!** No need to reapply filters—just click and go.

### Sidebar Organization

Saved views appear in the order you create them. The most recent views are at the top of the list, making it easy to access your current priorities.

---

## Editing a Saved View

Need to update a view? Maybe you want to add an additional filter or adjust the criteria:

1. Click on the saved view you want to edit from the sidebar
2. Modify the filters as needed (add, remove, or change)
3. Click the **Save View** button again
4. You'll see an option to **Update** the existing view or **Save as New**
5. Choose **Update** to overwrite the existing view with your new filters

The view is updated with your new criteria. The name stays the same, but the filters are now different.

> **Note:** Updating a view doesn't affect what other users see—remember, views are personal to you.

---

## Deleting a Saved View

When a view is no longer useful, delete it to keep your sidebar clean:

1. Find the saved view in the sidebar
2. **Right-click** (or Ctrl+click on Mac) on the view name
3. Select **Delete View** from the menu
4. Confirm the deletion

The view is removed from your sidebar immediately. This action can't be undone, so make sure you really want to delete it.

---

## Tutorial: Create a View for At-Risk Accounts

Follow this step-by-step tutorial to create a useful view showing all your accounts that need attention:

### Step 1: Open the Accounts Page

Navigate to the **Accounts** page from the main navigation. You'll see a table of all accounts you have access to.

### Step 2: Apply Health Score Filter

1. Click the **Filters** button to open the filter panel
2. Find the **Health Score** filter
3. Select **At Risk** and **Critical** (you can select multiple options)
4. The table now shows only accounts with concerning health scores

### Step 3: (Optional) Add Risk Level Filter

To focus on the most urgent accounts, add a risk filter:

1. In the same filter panel, find **Risk Level**
2. Select **Warning** and **Critical**
3. The table is now narrowed down to accounts with both poor health scores and elevated risk

### Step 4: Save the View

1. Click the **Save View** button
2. Name it something like **"At-Risk Accounts Needing Attention"**
3. Click **Save**

### Step 5: Access Your View Anytime

Look in the sidebar under **Saved Views**—you'll see your new "At-Risk Accounts Needing Attention" view. Click it anytime to instantly see accounts that need your focus.

### What This View Helps You Do

With this view saved, you can:

- Start each day by checking your at-risk accounts
- Prioritize outreach to the most urgent customers
- Track whether at-risk accounts are improving over time
- Quickly prepare for customer meetings by reviewing at-risk status

---

## Best Practices for Saved Views

### Create Views for Your Regular Workflows

Think about the questions you ask yourself regularly and create views for those:

- "Which accounts am I renewing this quarter?"
- "Who are my newest accounts that need onboarding?"
- "Which enterprise accounts have declining sentiment?"
- "What accounts are in a specific geographic region?"

### Keep Your View List Manageable

If you have too many saved views, it becomes hard to find what you need. Consider deleting views you haven't used in a while or combining similar views.

### Update Views as Your Portfolio Changes

As accounts change status, your views might need updating. For example, after renewals complete, update your "Renewing This Quarter" view to reflect the next quarter.

### Share View Ideas (Not the Views Themselves)

Since views are personal, you can't share them directly—but you can share the filter criteria with teammates so they can create similar views for their portfolios.

---

## Frequently Asked Questions

### Can I share a saved view with another CSM?

No, saved views are personal to each user. However, you can tell your teammate which filters you used, and they can create their own view with the same criteria.

### What happens if I apply additional filters to a saved view?

You can apply extra filters on top of a saved view. The table will show accounts that match **both** the saved view criteria AND your new filters. This doesn't change the saved view itself.

### How many saved views can I create?

There's no limit! Create as many as you need to organize your workflow effectively.

### Do saved views update automatically?

Yes—saved views are dynamic. When you click a saved view, it applies the filter criteria to the **current** account data. If accounts have changed since you created the view, you'll see the updated results.

### What if I delete a saved view by accident?

Unfortunately, deleted views can't be recovered. You'll need to recreate the view by applying the same filters and saving again.

---

## Related Topics

- [Risk Scoring Methodology](/docs/risk-scoring) — Understanding risk levels
- [Understanding Sentiment Analysis](/docs/sentiment-analysis) — How sentiment affects account health
- [Dashboard and 360 View](/docs/dashboard) — Navigating account details
