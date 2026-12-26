/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ConvertArchStructure {
  summary: string;
  /**
   * @maxItems 500
   */
  entries: {
    path: string;
    type: "folder" | "file";
    description: string;
  }[];
  /**
   * @maxItems 100
   */
  modules: {
    key: string;
    name: string;
    folder: string;
    responsibility: string;
    description: string;
    /**
     * @maxItems 50
     */
    dependsOn: string[];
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
  }[];
}
