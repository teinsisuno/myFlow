/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface DesignTokensPatch {
  /**
   * @minItems 1
   */
  patches: [
    {
      action: "create" | "update" | "delete";
      token_key: string;
      category?: "color" | "typography" | "spacing" | "radius" | "shadow" | "breakpoint" | "layout";
      value?: string;
      notes?: string;
    },
    ...{
      action: "create" | "update" | "delete";
      token_key: string;
      category?: "color" | "typography" | "spacing" | "radius" | "shadow" | "breakpoint" | "layout";
      value?: string;
      notes?: string;
    }[]
  ];
}
