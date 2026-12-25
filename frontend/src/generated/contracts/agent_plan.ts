/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface AgentPlan {
  goal: string;
  /**
   * @minItems 1
   * @maxItems 40
   */
  steps: [
    {
      id: string;
      title: string;
      tool:
        | "fs.read"
        | "fs.list"
        | "fs.search"
        | "fs.write"
        | "fs.delete"
        | "terminal.exec"
        | "test.run"
        | "git.status"
        | "git.diff"
        | "git.commit";
      args?: {};
      rationale: string;
      expected_result?: string;
      risk?: "low" | "medium" | "high";
    },
    ...{
      id: string;
      title: string;
      tool:
        | "fs.read"
        | "fs.list"
        | "fs.search"
        | "fs.write"
        | "fs.delete"
        | "terminal.exec"
        | "test.run"
        | "git.status"
        | "git.diff"
        | "git.commit";
      args?: {};
      rationale: string;
      expected_result?: string;
      risk?: "low" | "medium" | "high";
    }[]
  ];
}
