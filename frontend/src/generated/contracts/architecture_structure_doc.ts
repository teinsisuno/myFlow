/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ArchitectureStructureDoc {
  summary: string;
  entries: {
    path: string;
    type: "folder" | "file";
    description: string;
  }[];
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
}
