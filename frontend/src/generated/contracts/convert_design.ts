/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ConvertDesign {
  /**
   * @maxItems 200
   */
  tokens: {
    category: "color" | "typography" | "spacing" | "radius" | "shadow" | "breakpoint" | "layout";
    tokenKey: string;
    value: string;
    notes: string;
  }[];
  /**
   * @maxItems 100
   */
  components: {
    name: string;
    category:
      | "button"
      | "input"
      | "card"
      | "table"
      | "modal"
      | "dropdown"
      | "navigation"
      | "form"
      | "feedback"
      | "other";
    variant: string;
    description: string;
    htmlTemplate: string;
    css: string;
  }[];
  /**
   * @maxItems 200
   */
  pointers: {
    path: string;
    lineStart?: number;
    lineEnd?: number;
    symbol?: string;
    note?: string;
    entityKey?: string;
  }[];
}
