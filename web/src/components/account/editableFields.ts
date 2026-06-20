import type { FieldMapping, SyncDirection, UpdateCompanyRequest } from "@/api/types";

const OUTBOUND_DIRECTIONS: ReadonlySet<SyncDirection> = new Set([
  "send",
  "bidirectional",
]);

export const ACCOUNT_DETAILS_UPDATE_FIELDS = [
  "cseOwner",
  "csmHealthScore",
  "csComments",
  "syncCadence",
  "csTop30",
  "successPlanUrl",
  "csmRenewalNotes",
  "productionStatus",
  "productionStatusNotes",
  "lifecyclePhase",
  "architectureNotesProfileLink",
  "assetNotes",
  "legalNotes",
  "cloudProviders",
  "featuresUtilized",
  "businessUseCases",
  "observabilitySolutions",
] as const satisfies readonly (keyof UpdateCompanyRequest)[];

export function toLocalFieldName(field: keyof UpdateCompanyRequest): string {
  return String(field)
    .replace(/([a-z0-9])([A-Z])/g, "$1_$2")
    .replace(/([a-zA-Z])([0-9])/g, "$1_$2")
    .replace(/([0-9])([a-zA-Z])/g, "$1_$2")
    .toLowerCase();
}

export function buildEditableAccountFieldSet(
  mappings: FieldMapping[] | undefined
): Set<keyof UpdateCompanyRequest> {
  if (!mappings) {
    // Mapping metadata has not loaded yet; keep fields read-only until known.
    return new Set<keyof UpdateCompanyRequest>();
  }

  const editable = new Set<keyof UpdateCompanyRequest>();
  const directionByLocalName = new Map<string, SyncDirection>();

  for (const mapping of mappings) {
    directionByLocalName.set(mapping.localFieldName, mapping.direction);
  }

  for (const field of ACCOUNT_DETAILS_UPDATE_FIELDS) {
    const localFieldName = toLocalFieldName(field);
    const direction = directionByLocalName.get(localFieldName);

    // No mapping means local-only field; local-only fields remain editable.
    if (!direction || OUTBOUND_DIRECTIONS.has(direction)) {
      editable.add(field);
    }
  }

  return editable;
}
