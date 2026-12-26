/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ArchitectureDBDiagramRevision {
  reply: string;
  document: DbDiagramDoc;
}
/**
 * This interface was referenced by `ArchitectureDBDiagramRevision`'s JSON-Schema
 * via the `definition` "db_diagram_doc".
 */
export interface DbDiagramDoc {
  title: string;
  source: string;
  notes: string;
}
