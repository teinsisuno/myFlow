/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface RequirementDraft {
  requirements?: {
    title: string;
    description: string;
    kind: "functional" | "nonfunctional" | "constraint" | "assumption" | "risk" | "scope";
    priority?: "low" | "medium" | "high" | "critical";
  }[];
  user_stories?: {
    title?: string;
    as_a: string;
    i_want: string;
    so_that: string;
    priority?: "low" | "medium" | "high" | "critical";
  }[];
  acceptance_criteria?: {
    given: string;
    when: string;
    then: string;
  }[];
  missing?: {
    area: string;
    description: string;
    suggestion?: string;
  }[];
  risks?: {
    title: string;
    description: string;
    mitigation?: string;
  }[];
  document?: string;
}
