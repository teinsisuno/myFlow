/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface AgentPlan {
  goal: string;
  /**
   * @minItems 1
   */
  steps: [
    {
      title: string;
      action: string;
      tool?: string;
      target?: string;
      risk?: "low" | "medium" | "high";
    },
    ...{
      title: string;
      action: string;
      tool?: string;
      target?: string;
      risk?: "low" | "medium" | "high";
    }[]
  ];
}
