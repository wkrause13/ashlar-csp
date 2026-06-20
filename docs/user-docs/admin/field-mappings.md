---
title: "Configuring Field Mappings"
slug: "field-mappings"
category: "admin"
order: 1
description: "Step-by-step guide for configuring Salesforce field mappings"
---

# Configuring Field Mappings

Field mappings control how data flows between Salesforce and Customer360. This guide explains how to configure sync direction for each field in your Salesforce objects.

## Overview

### What Are Field Mappings?

Field mappings define the relationship between Salesforce fields and their corresponding fields in Customer360. Each mapping specifies:

- **Salesforce Field**: The original field name from Salesforce (e.g., `Churn_Risk_Tier__c`)
- **Local Field**: The mapped column name in the Customer360 database
- **Sync Direction**: Which system's data takes priority during sync
- **Description**: Optional documentation for the field's purpose

### Why Configure Field Mappings?

When you add custom fields in Salesforce or need to control how data syncs between systems, field mappings let you:

- Enable syncing for new Salesforce custom fields
- Control whether Salesforce or Customer360 is the source of truth
- Disable syncing for fields you don't need
- Document field purposes for your team

## Navigating to Field Mappings

### To access Field Mappings:

1. Log in to Customer360
2. Click **Admin** in the main navigation menu
3. Select **Field Mappings** from the dropdown

![Field Mappings navigation showing Admin menu](/docs/screenshots/field-mappings-nav.png)

### Understanding the Landing Page

The Field Mappings page displays:

- **Object Tabs**: Tabs for each Salesforce object (Account, Contact, Opportunity, etc.) with a badge showing the field count
- **Direction Summary Cards**: Four cards showing how many fields use each sync direction
- **Edit Fields Button**: Opens the detailed field configuration for the selected object

![Field Mappings landing page showing object tabs and direction counts](/docs/screenshots/field-mappings-landing.png)

## Understanding Sync Directions

Each field can be configured with one of four sync directions:

### SF → Local (Receive)

**Badge**: Green with arrow icon

Salesforce is the source of truth. During sync:
- Salesforce values overwrite Customer360 values
- Changes made in Customer360 are discarded on the next sync
- Use this for fields managed exclusively in Salesforce

> **Tip:** Most fields should use this direction since Salesforce is typically the primary CRM system.

### Local → SF (Send)

**Badge**: Orange/Warning with arrow icon

Customer360 is the source of truth. During sync:
- Customer360 values overwrite Salesforce values
- Changes made in Salesforce are discarded on the next sync
- Use this for fields calculated or managed in Customer360

> **Warning:** Use this direction carefully. It will overwrite data in Salesforce with Customer360 values. Ensure your team understands which system to use for updates.

### Both Directions (Bidirectional)

**Badge**: Default with double-arrow icon

Both systems can update the field. During sync:
- The most recent change wins (last-write-wins)
- Changes from either system are synced to the other
- Use this for fields updated in both systems

> **Note:** Bidirectional sync can lead to unexpected overwrites if both systems are updated between syncs. Use sparingly and ensure your team has clear processes.

### Not Syncing

**Badge**: Gray/Secondary with X icon

The field is ignored during sync:
- No data flows in either direction
- Useful for deprecated fields or fields not needed in Customer360
- The field still exists in both systems but isn't synchronized

## Step-by-Step: Configuring a Field

This walkthrough demonstrates adding and configuring a new custom field using "Churn Risk Tier" as an example.

### Prerequisites

Before configuring a field mapping:
- The field must exist in Salesforce
- A sync must have run to discover the new field

If your field doesn't appear, see the [Troubleshooting](#troubleshooting) section.

### To configure a new field mapping:

1. **Navigate to Field Mappings**
   - Click **Admin** in the main navigation
   - Select **Field Mappings**

2. **Select the Salesforce Object**
   - Click the tab for the object containing your field (e.g., **Account**)
   - Review the direction summary cards to understand current configuration

3. **Open the Field Editor**
   - Click the **Edit Fields** button on the right side of the card

   ![Edit Fields button location](/docs/screenshots/field-mappings-edit-button.png)

4. **Search for Your Field**
   - Use the search box in the top-right corner
   - Type the field name (e.g., "Churn_Risk_Tier" or "churn risk")
   - The table filters in real-time as you type
   - The count shows "X of Y fields" to indicate filtered results

   ![Search box filtering fields](/docs/screenshots/field-mappings-search.png)

5. **Start Editing the Field**
   - Find your field in the table
   - Click the **Edit** button in the Actions column
   - The Direction dropdown and Description field become editable

6. **Configure the Sync Direction**
   - Click the Direction dropdown
   - Select the appropriate direction:
     - **SF → Local (Receive)** - Salesforce is source of truth
     - **Local → SF (Send)** - Customer360 is source of truth
     - **Both Directions** - Sync changes from either system
     - **Not Syncing** - Disable sync for this field

7. **Add a Description (Optional)**
   - Enter a description to document the field's purpose
   - Example: "Customer churn risk tier calculated by data science team"
   - Descriptions help your team understand each field's meaning

8. **Save Your Changes**
   - Click the **Save** button (checkmark icon)
   - Or click **X** to cancel without saving

   ![Editing a field with Save and Cancel buttons](/docs/screenshots/field-mappings-editing.png)

> **Note:** Changes take effect on the next sync cycle. Fields are not immediately synchronized after saving.

## Common Use Cases

### Adding a New Custom Field from Salesforce

When your Salesforce admin adds a new custom field (e.g., `Customer_Segment__c`):

1. Wait for the next scheduled sync, or manually trigger a sync
2. Navigate to **Admin > Field Mappings**
3. Select the object tab (e.g., Account)
4. Click **Edit Fields**
5. Search for the new field name
6. Click **Edit**, set direction to **SF → Local (Receive)**
7. Add a description explaining the field
8. Click **Save**

### Enabling Bidirectional Sync for Shared Fields

For fields like `Customer_Satisfaction_Score` that both systems may update:

1. Navigate to the field in Field Mappings
2. Click **Edit**
3. Set direction to **Both Directions**
4. Add a description noting bidirectional sync is enabled
5. Click **Save**
6. Communicate to your team that both systems can update this field

### Disabling Sync for Deprecated Fields

To stop syncing fields that are no longer needed:

1. Navigate to the field in Field Mappings
2. Click **Edit**
3. Set direction to **Not Syncing**
4. Update the description to note why sync was disabled
5. Click **Save**

### Sending Customer360 Data Back to Salesforce

For fields calculated in Customer360 (e.g., `Health_Score`):

1. Navigate to the field in Field Mappings
2. Click **Edit**
3. Set direction to **Local → SF (Send)**
4. Add a description: "Calculated in Customer360, pushed to Salesforce"
5. Click **Save**

> **Warning:** Verify the field exists in Salesforce and your integration has write permissions before enabling Local → SF sync.

## Troubleshooting

### Field Not Appearing in the List

**Symptoms:** You added a new field in Salesforce but it doesn't appear in Field Mappings.

**Causes and Solutions:**

1. **Sync hasn't run yet**
   - New fields are discovered during sync
   - Wait for the next scheduled sync or contact your administrator to trigger a manual sync

2. **Field doesn't exist in Salesforce**
   - Verify the field was created and saved in Salesforce Setup
   - Check that the field is on the correct object (Account vs Contact vs Opportunity)

3. **Wrong object selected**
   - Ensure you're looking at the correct object tab
   - Custom fields on Account won't appear under Contact

### Changes Not Saving

**Symptoms:** You click Save but the changes don't persist, or you see an error.

**Causes and Solutions:**

1. **Network connectivity issue**
   - Check your internet connection
   - Refresh the page and try again

2. **Session expired**
   - Your login session may have expired
   - Log out and log back in, then retry

3. **API authentication issue**
   - The Salesforce connection may need to be re-authenticated
   - Contact your administrator to verify OAuth credentials

4. **Browser issue**
   - Try clearing your browser cache
   - Check the browser console (F12) for error messages

### Sync Not Working After Configuration

**Symptoms:** You configured a field but data isn't syncing as expected.

**Causes and Solutions:**

1. **Sync service not running**
   - Field mapping changes are applied on the next sync cycle
   - Verify the sync service is running and scheduled

2. **Waiting for next sync cycle**
   - Changes don't take effect immediately
   - Wait for the next scheduled sync to complete

3. **Direction configured incorrectly**
   - Double-check the sync direction matches your intent
   - Remember: "Receive" means Salesforce → Customer360

### Data Not Updating as Expected

**Symptoms:** Sync runs but field values aren't what you expected.

**Causes and Solutions:**

1. **Wrong direction selected**
   - If you want Salesforce data in Customer360, use **SF → Local (Receive)**
   - If you want Customer360 data in Salesforce, use **Local → SF (Send)**

2. **Bidirectional conflict**
   - With "Both Directions", the last write wins
   - If both systems were updated, the more recent change is kept

3. **Field was set to "Not Syncing"**
   - Verify the field's direction isn't set to "Not Syncing"

### When to Contact Support

Contact your developer or system administrator if:

- Fields consistently fail to sync after multiple attempts
- You see persistent error messages in the UI
- You need to sync a field type that isn't supported
- You need to modify the underlying database schema

## Related Documentation

- [User Management](user-management) - Managing user access and permissions
