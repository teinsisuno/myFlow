/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface BindingDraft {
  node_key: string;
  endpoint_id?: string;
  endpoint?: {
    method: "GET" | "POST" | "PUT" | "PATCH" | "DELETE";
    route: string;
    summary?: string;
    description?: string;
  };
  binding: {
    request_schema?: {};
    response_schema?: {};
    db_mapping?: {};
    validation?: {
      field: string;
      rule: string;
      value?: string;
      message?: string;
    }[];
    error_handling?: {};
  };
}
