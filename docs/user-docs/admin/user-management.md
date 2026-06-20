---
title: "User Management"
slug: "user-management"
category: "admin"
order: 2
description: "Manage users, invitations, and permissions for your Customer360 team"
---

# User Management

## Overview

User Management allows administrators to control who has access to Customer360 and what they can do within the application. As an admin, you can approve new users, assign roles, and manage user permissions.

**Who can access User Management?**

Only users with the **Admin** role can access the User Management page. If you don't see the **Admin > Users** option in your navigation, contact your current Customer360 administrator.

## What Can You Do in User Management?

| Task | Description |
|------|-------------|
| **Approve Pending Users** | Review users who have signed in but await approval |
| **Assign Roles** | Promote users to Admin or demote to Regular User |
| **Remove Users** | Delete users who no longer need access |
| **View User Activity** | See last login dates and when users joined |

## Accessing User Management

1. Log in to Customer360 with your admin account
2. Click **Admin** in the main navigation sidebar
3. Click **Users** from the Admin menu

![User Management navigation path: Admin > Users](/docs/screenshots/user-management-nav.png)

The Users page displays:
- **Summary cards** showing total users, pending approvals, admins, and regular users
- **Pending Approval section** for users awaiting access
- **All Users table** with search and role management

![Users page overview with stats cards and user tables](/docs/screenshots/users-page-overview.png)

## Understanding User Roles

Customer360 has three user roles with different permission levels:

| Role | Description | Permissions |
|------|-------------|-------------|
| **Admin** | Full system access | Access all settings, manage users, view sync cursors, access audit logs, manage all Google integrations |
| **User** | Standard CSM access | View assigned accounts, use AI features, manage personal Google integrations |
| **Pending** | Awaiting approval | Cannot access the application until approved by an admin |

> **Note:** Users are automatically created with "Pending" status when they first sign in with Google SSO. An admin must approve them before they can access Customer360.

## Approving New Users

New users are created automatically when they sign in with Google SSO for the first time. They appear in the **Pending Approval** section and cannot access Customer360 until an admin approves them.

### To approve a new user:

1. Navigate to **Admin > Users**
2. Find the user in the **Pending Approval** section (highlighted in orange)
3. Click the **Approve** button next to their name

![Pending user approval flow](/docs/screenshots/pending-user-approval.png)

The user will receive access immediately and can sign in to Customer360.

### To approve a user as an Admin:

If the new user should have administrator privileges:

1. Navigate to **Admin > Users**
2. Find the pending user
3. Click **Make Admin** instead of **Approve**

> **Warning:** Only grant Admin role to trusted team members. Admins have full system access including user management and sensitive settings.

### To deny a user request:

If someone signed in who shouldn't have access:

1. Navigate to **Admin > Users**
2. Find the pending user
3. Click the trash icon to delete their account

## Managing Existing Users

### Changing a User's Role

You can promote or demote users at any time:

1. Navigate to **Admin > Users**
2. Find the user in the **All Users** table
3. Use the **Change Role** dropdown to select a new role:
   - **Admin** - Full system access
   - **User** - Standard CSM access
   - **Pending** - Revokes access (user must be re-approved)

![Role change dropdown in user table](/docs/screenshots/change-role-dropdown.png)

Changes take effect immediately. The user will see their updated permissions on their next page load.

### Removing a User

When a team member leaves or no longer needs access:

1. Navigate to **Admin > Users**
2. Find the user in the **All Users** table
3. Click the trash icon in the Actions column
4. Confirm the deletion

> **Warning:** Deleting a user is permanent. Their account and all associated data will be removed. This action cannot be undone.

You cannot delete yourself—admins are protected from self-deletion.

### Searching for Users

To quickly find a specific user:

1. Use the **Search users** box at the top of the All Users table
2. Type the user's name or email address
3. The table filters in real-time as you type

## New CSM Onboarding Checklist

Use this checklist when onboarding a new Customer Success Manager to Customer360:

### 1. Before They Start

- [ ] Confirm the new CSM's Google Workspace email address
- [ ] Identify which accounts they should be assigned to (if applicable)
- [ ] Prepare any saved views or configurations they'll need

### 2. Day 1: First Access

1. **Share the Login URL**
   - Provide your Customer360 URL (e.g., `https://yourcompany.customer360.com`)
   - Let them know they'll sign in with Google SSO

2. **Have Them Sign In**
   - They should click "Sign in with Google"
   - Use their work email address
   - They'll see a "pending approval" message after signing in

3. **Approve Their Account**
   - Navigate to **Admin > Users**
   - Find them in **Pending Approval**
   - Click **Approve** (or **Make Admin** if applicable)
   - Let them know they can refresh and access Customer360

### 3. First Week: Orientation

- [ ] Walk them through the Dashboard and 360 View
- [ ] Show them how to use the Activity Timeline
- [ ] Demonstrate Saved Views and help them create their first view
- [ ] Explain AI features (AI Summary, Sentiment, Risk Scoring)
- [ ] Share relevant documentation links from the Help section

### 4. Ongoing Support

- [ ] Schedule a follow-up after 1 week to answer questions
- [ ] Check in after 1 month to ensure they're using Customer360 effectively
- [ ] Share new feature announcements as they're released

## User Roles and Permissions

### Admin Capabilities

Admins have full access to Customer360:

| Feature | Admin Access |
|---------|--------------|
| All accounts and data | ✅ Full access |
| Admin > Users page | ✅ Can manage all users |
| Admin > Field Mappings | ✅ Can configure sync mappings |
| Sync Status page | ✅ Can view and manage syncs |
| Audit Logs | ✅ Full visibility |
| All Google Integrations | ✅ Can manage any user's integrations |
| AI Features | ✅ Full access |
| Saved Views | ✅ Full access |

### Regular User Capabilities

Regular users have standard CSM access:

| Feature | User Access |
|---------|-------------|
| Assigned accounts | ✅ View only assigned |
| Admin > Users page | ❌ No access |
| Admin > Field Mappings | ❌ No access |
| Sync Status page | ❌ No access |
| Audit Logs | ❌ No access |
| Personal Google Integrations | ✅ Manage own integrations |
| AI Features | ✅ Full access |
| Saved Views | ✅ Create and manage own views |

### When to Assign Each Role

| Scenario | Recommended Role |
|----------|------------------|
| Head of Customer Success | Admin |
| Customer Operations Manager | Admin |
| Full-time CSM | User |
| Part-time CSM | User |
| Contractors/Consultants | User (or limited access) |
| IT/Admin Support | Admin |

> **Tip:** Keep the number of admins small. Most team members should be Regular Users with appropriate account access.

## Troubleshooting

### Invitation Email Not Received

**Issue:** New user says they never received an invitation email.

**Solution:** Customer360 uses Google SSO, not email invitations. Users simply:

1. Navigate to your Customer360 URL
2. Click "Sign in with Google"
3. Use their work email address

If they don't see the "Sign in with Google" option, check that:
- They're using a supported Google Workspace account
- The `ALLOWED_EMAIL_DOMAIN` environment variable includes their domain

### User Can't Access Certain Accounts

**Issue:** User can see some accounts but not others.

**Possible Causes:**

1. **Account Assignment Not Configured**
   - Currently, all users can see all accounts
   - If you need account-level restrictions, contact your development team

2. **User Has Wrong Role**
   - Check their role in **Admin > Users**
   - Ensure they're not set to "Pending"

### User Shows as "Pending" After Approval

**Issue:** User was approved but still can't access Customer360.

**Solutions:**

1. **User needs to refresh**
   - Ask the user to refresh their browser page
   - If that doesn't work, have them sign out and sign back in

2. **Browser cache issue**
   - Have the user clear their browser cache
   - Or try an incognito/private window

3. **Approval didn't save**
   - Check the user's role in **Admin > Users**
   - Verify it shows "User" or "Admin", not "Pending"

### User Not Listed in Users Table

**Issue:** A user says they signed in, but you don't see them in the Users table.

**Solutions:**

1. **Check search filter**
   - Clear the search box to show all users
   - Look in the **Pending Approval** section

2. **User signed in with wrong email**
   - Confirm which email address they used
   - They must use their work email (matching `ALLOWED_EMAIL_DOMAIN`)

3. **Database sync issue**
   - If the issue persists, contact technical support

### Need to Reassign Accounts When CSM Leaves

**Issue:** A CSM is leaving and their accounts/data need to be reassigned.

**Current Limitation:**
- Customer360 doesn't currently support account reassignment
- All users can currently see all accounts

**Workaround:**
- Remove the departing user's access (delete their account)
- Other CSMs will continue to have access to all accounts
- If account-level restrictions are needed, contact your development team

## Related Documentation

- [Field Mappings](field-mappings) - Configure Salesforce field sync
- [Getting Started](../onboarding/getting-started) - Basic user documentation
- [Admin Overview](admin-overview) - Other admin features
