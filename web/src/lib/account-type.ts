/**
 * Returns true when the Salesforce Account Type indicates an Ex-Customer.
 * Comparison is case-insensitive so callers don't need to normalize.
 */
export function isExCustomer(sfAccountType?: string | null): boolean {
  return (sfAccountType ?? "").toLowerCase() === "ex-customer";
}

// Sourced from the Salesforce custom field GTM_Strategic_Account__c, which
// is mapped into custom_fields under this key by the field-mapping config.
const STRATEGIC_ACCOUNT_CUSTOM_FIELD = "g_t_m__strategic__account";

export function isStrategicAccount(
  customFields?: Record<string, unknown> | null,
): boolean {
  const raw = customFields?.[STRATEGIC_ACCOUNT_CUSTOM_FIELD];
  if (typeof raw === "boolean") return raw;
  if (typeof raw === "string") return raw.toLowerCase() === "true";
  return false;
}
