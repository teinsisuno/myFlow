/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface RequirementDraft {
  title: string;
  description: string;
  kind: "functional" | "nonfunctional" | "constraint" | "assumption" | "risk" | "scope";
  priority?: "low" | "medium" | "high" | "critical";
  requirement_id?: string;
  acceptance_criteria?: {
    given: string;
    when: string;
    then: string;
  }[];
}
