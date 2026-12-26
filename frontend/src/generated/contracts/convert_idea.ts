/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ConvertIdea {
  whatToBuild: string;
  problem: string;
  solution: string;
  expectedOutcome: string;
  description: string;
  targetUsers: string;
  businessObjectives: string;
  scope: string;
  outOfScope: string;
  constraints: string;
  assumptions: string;
  risks: string;
  /**
   * @maxItems 100
   */
  pointers: {
    path: string;
    lineStart?: number;
    lineEnd?: number;
    symbol?: string;
    note?: string;
  }[];
}
