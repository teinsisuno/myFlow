/**
 * Helper alur status requirement/user story/acceptance criteria.
 * Aturan transisi sama dengan backend (internal/idea):
 * draft → approved/rejected, approved → superseded, rejected → draft.
 */

export type WorkflowAction = 'approve' | 'reject' | 'supersede' | 'restoreDraft'

export const WORKFLOW_TARGET: Record<WorkflowAction, string> = {
  approve: 'approved',
  reject: 'rejected',
  supersede: 'superseded',
  restoreDraft: 'draft',
}

export const WORKFLOW_ACTION_LABEL_KEYS: Record<WorkflowAction, string> = {
  approve: 'idea.actions.approve',
  reject: 'idea.actions.reject',
  supersede: 'idea.actions.supersede',
  restoreDraft: 'idea.actions.restoreDraft',
}

/** Aksi status yang tersedia untuk status saat ini. */
export function workflowActions(status: string): WorkflowAction[] {
  switch (status) {
    case 'draft':
      return ['approve', 'reject']
    case 'approved':
      return ['supersede']
    case 'rejected':
      return ['restoreDraft']
    default:
      return []
  }
}

export const WORKFLOW_STATUSES = ['draft', 'approved', 'rejected', 'superseded'] as const

export const REQUIREMENT_KINDS = [
  'functional',
  'nonfunctional',
  'constraint',
  'assumption',
  'risk',
  'scope',
] as const

export const PRIORITIES = ['low', 'medium', 'high', 'critical'] as const
