/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface UxSuggestion {
  page_id: string;
  states?: {
    node_key: string;
    state:
      | "default"
      | "hover"
      | "focus"
      | "active"
      | "disabled"
      | "loading"
      | "empty"
      | "success"
      | "error";
    spec?: {};
    notes?: string;
  }[];
  interactions?: {
    node_key: string;
    event: string;
    effect_type: string;
    target?: string;
    spec?: {};
    notes?: string;
  }[];
  flow?: {
    from_node: string;
    event: string;
    to_page: string;
  }[];
  notes?: string;
}
