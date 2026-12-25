/* eslint-disable */
/**
 * AUTO-GENERATED dari internal/ai/schemas/*.schema.json oleh scripts/gen-contracts.mjs.
 * Jangan edit manual. Jalankan: cd frontend && npm run gen:contracts
 */

export interface ContextContract {
  context_version: "1.0";
  context_hash: string;
  language: string;
  project: {
    id: string;
    name: string;
    description?: string;
    progress?: {
      overall: number;
    };
  };
  task: {
    id?: string;
    type: string;
    instruction?: string;
  };
  selection?: {
    node_id?: string;
    node_key?: string;
    page_id?: string;
    node?: SelectedNode;
  };
  idea?: Idea;
  requirements?: Requirement[];
  architecture?: {
    locked: boolean;
    decisions: Decision[];
  };
  design_system?: {
    tokens: Token[];
  };
  ui_specifications?: UiSpecification[];
  backend_bindings?: Binding[];
  validation_rules?: ValidationRule[];
  source_context?: {
    files?: SourceFile[];
    git_status?: string;
  };
  constraints?: string[];
  acceptance_criteria?: AcceptanceCriterion[];
  history?: {
    chat_messages?: ChatMessage[];
    open_errors?: ErrorRef[];
    recent_tasks?: TaskRef[];
  };
  unknowns: string[];
  budget: {
    max_tokens: number;
    used_tokens: number;
    packs: number;
    omitted: OmittedItem[];
  };
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "selectedNode".
 */
export interface SelectedNode {
  id: string;
  page_id?: string;
  node_key: string;
  tag?: string;
  label?: string;
  parent_id?: string;
  classes?: string;
  tailwind_classes?: string;
  spec?: {};
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "idea".
 */
export interface Idea {
  what_to_build?: string;
  problem?: string;
  solution?: string;
  expected_outcome?: string;
  target_users?: string;
  scope?: string;
  out_of_scope?: string;
  constraints?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "requirement".
 */
export interface Requirement {
  id: string;
  title: string;
  description?: string;
  kind: "functional" | "nonfunctional" | "constraint" | "assumption" | "risk" | "scope";
  version?: number;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "decision".
 */
export interface Decision {
  id: string;
  code: string;
  title: string;
  description?: string;
  rationale?: string;
  alternatives?: string[];
  status: "draft" | "approved" | "locked" | "superseded";
  locked: boolean;
  version?: number;
  approved_at?: string;
  locked_at?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "token".
 */
export interface Token {
  id: string;
  category: "color" | "typography" | "spacing" | "radius" | "shadow" | "breakpoint" | "layout";
  key: string;
  value: string;
  notes?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "uiSpecification".
 */
export interface UiSpecification {
  kind: "page" | "node" | "relationship" | "interaction" | "state";
  id?: string;
  page_id?: string;
  node_id?: string;
  node_key?: string;
  name?: string;
  route?: string;
  description?: string;
  layout?: {};
  tag?: string;
  label?: string;
  parent_id?: string;
  classes?: string;
  tailwind_classes?: string;
  spec?: {};
  from_node_id?: string;
  to_node_id?: string;
  relation?: string;
  event?: string;
  effect_type?: string;
  target?: string;
  state?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "binding".
 */
export interface Binding {
  id: string;
  node_id: string;
  node_key?: string;
  endpoint_id?: string;
  method?: string;
  route?: string;
  status: string;
  locked: boolean;
  request_schema?: {};
  response_schema?: {};
  db_mapping?: {};
  validation?: unknown[];
  error_handling?: {};
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "validationRule".
 */
export interface ValidationRule {
  id: string;
  binding_id?: string;
  endpoint_id?: string;
  field: string;
  rule: string;
  value?: string;
  message?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "sourceFile".
 */
export interface SourceFile {
  path: string;
  sha256: string;
  content: string;
  truncated?: boolean;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "acceptanceCriterion".
 */
export interface AcceptanceCriterion {
  id?: string;
  requirement_id?: string;
  story_id?: string;
  given: string;
  when: string;
  then: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "chatMessage".
 */
export interface ChatMessage {
  role: string;
  content: string;
  created_at?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "errorRef".
 */
export interface ErrorRef {
  id?: string;
  severity?: string;
  source?: string;
  node_key?: string;
  message: string;
  created_at?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "taskRef".
 */
export interface TaskRef {
  id?: string;
  task_type?: string;
  status: string;
  instruction?: string;
  created_at?: string;
}
/**
 * This interface was referenced by `ContextContract`'s JSON-Schema
 * via the `definition` "omittedItem".
 */
export interface OmittedItem {
  section: string;
  reason: string;
  item?: string;
}
