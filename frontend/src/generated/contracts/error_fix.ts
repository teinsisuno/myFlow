/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ErrorFix {
  error_id?: string;
  page_id?: string;
  node_key?: string;
  summary: string;
  patch: {
    html?: string;
    css?: string;
    js?: string;
  };
}
