/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ArchitectureDiscussionSync {
  reply: string;
  documents: {
    decisions: DecisionsDoc;
    structure: StructureDoc;
    db_diagram: DbDiagramDoc;
  };
}
/**
 * This interface was referenced by `ArchitectureDiscussionSync`'s JSON-Schema
 * via the `definition` "decisions_doc".
 */
export interface DecisionsDoc {
  decisions: {
    key: string;
    code?: string;
    title: string;
    description: string;
    rationale: string;
    /**
     * @maxItems 20
     */
    alternatives:
      | []
      | [string]
      | [string, string]
      | [string, string, string]
      | [string, string, string, string]
      | [string, string, string, string, string]
      | [string, string, string, string, string, string]
      | [string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string, string, string]
      | [string, string, string, string, string, string, string, string, string, string, string]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ]
      | [
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string,
          string
        ];
  }[];
}
/**
 * This interface was referenced by `ArchitectureDiscussionSync`'s JSON-Schema
 * via the `definition` "structure_doc".
 */
export interface StructureDoc {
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
/**
 * This interface was referenced by `ArchitectureDiscussionSync`'s JSON-Schema
 * via the `definition` "db_diagram_doc".
 */
export interface DbDiagramDoc {
  title: string;
  source: string;
  notes: string;
}
