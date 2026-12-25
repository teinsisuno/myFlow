/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface DecisionExtraction {
  decisions?: {
    title: string;
    description: string;
    rationale: string;
    alternatives?: string[];
    action?: "create" | "update" | "supersede";
    target_decision_id?: string;
    status?: "draft";
  }[];
  diagrams?: {
    title: string;
    kind?: "mermaid" | "json";
    source: string;
  }[];
}
