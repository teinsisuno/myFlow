<script setup lang="ts">
import { computed, ref } from 'vue'
import {
  AcceptanceCriteriaUpdate,
  RequirementsSetStatus,
  UserStoriesUpdate,
} from '../../../wailsjs/go/main/App'
import type { features, idea } from '../../../wailsjs/go/models'
import { call, toApiError } from '../../lib/api'
import { t } from '../../i18n'
import AiProposalPanel from '../ai/AiProposalPanel.vue'

const props = defineProps<{
  projectId: string
  requirements: idea.Requirement[]
  stories: idea.UserStory[]
  criteria: idea.AcceptanceCriterion[]
  proposals: features.Proposal[]
  proposalsLoading: boolean
  proposalsError: string | null
}>()

const emit = defineEmits<{ (e: 'changed'): void }>()

const busyKey = ref<string | null>(null)
const actionError = ref<string | null>(null)
const actionDone = ref<string | null>(null)

const aiRequirements = computed(() =>
  props.requirements.filter((r) => r.source === 'ai' && r.status === 'draft'),
)
const aiStories = computed(() =>
  props.stories.filter((s) => s.source === 'ai' && s.status === 'draft'),
)
const aiCriteria = computed(() =>
  props.criteria.filter((c) => c.source === 'ai' && c.status === 'draft'),
)
const hasDrafts = computed(
  () => aiRequirements.value.length > 0 || aiStories.value.length > 0 || aiCriteria.value.length > 0,
)

function key(kind: string, id: string): string {
  return kind + ':' + id
}

async function runAction(kind: string, id: string, fn: () => Promise<void>): Promise<void> {
  if (busyKey.value) return
  busyKey.value = key(kind, id)
  actionError.value = null
  actionDone.value = null
  try {
    await fn()
    actionDone.value = t(kind === 'reject' ? 'ai.idea.itemRejected' : 'ai.idea.itemApproved')
    emit('changed')
  } catch (e) {
    actionError.value = t('ai.idea.actionError', { message: toApiError(e).message })
  } finally {
    if (busyKey.value === key(kind, id)) busyKey.value = null
  }
}

function approveRequirement(item: idea.Requirement): Promise<void> {
  return runAction('approve', 'req:' + item.id, async () => {
    await call(RequirementsSetStatus, props.projectId, item.id, 'approved')
  })
}

function rejectRequirement(item: idea.Requirement): Promise<void> {
  return runAction('reject', 'req:' + item.id, async () => {
    await call(RequirementsSetStatus, props.projectId, item.id, 'rejected')
  })
}

function approveStory(item: idea.UserStory): Promise<void> {
  return runAction('approve', 'story:' + item.id, async () => {
    await call(UserStoriesUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      title: item.title,
      asA: item.asA,
      iWant: item.iWant,
      soThat: item.soThat,
      priority: item.priority,
      status: 'approved',
    } as unknown as idea.UserStoryUpdateInput)
  })
}

function rejectStory(item: idea.UserStory): Promise<void> {
  return runAction('reject', 'story:' + item.id, async () => {
    await call(UserStoriesUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      title: item.title,
      asA: item.asA,
      iWant: item.iWant,
      soThat: item.soThat,
      priority: item.priority,
      status: 'rejected',
    } as unknown as idea.UserStoryUpdateInput)
  })
}

function approveCriterion(item: idea.AcceptanceCriterion): Promise<void> {
  return runAction('approve', 'ac:' + item.id, async () => {
    await call(AcceptanceCriteriaUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      storyId: item.storyId,
      given: item.given,
      when: item.when,
      then: item.then,
      status: 'approved',
    } as unknown as idea.AcceptanceCriterionUpdateInput)
  })
}

function rejectCriterion(item: idea.AcceptanceCriterion): Promise<void> {
  return runAction('reject', 'ac:' + item.id, async () => {
    await call(AcceptanceCriteriaUpdate, props.projectId, item.id, {
      requirementId: item.requirementId,
      storyId: item.storyId,
      given: item.given,
      when: item.when,
      then: item.then,
      status: 'rejected',
    } as unknown as idea.AcceptanceCriterionUpdateInput)
  })
}

function decided(): void {
  emit('changed')
}
</script>

<template>
  <div data-idea-ai-panel class="flex min-w-0 flex-col gap-4">
    <h3 class="text-[15px] font-semibold text-mf-text">{{ t('ai.idea.usulanTitle') }}</h3>
    <p class="text-[12px] text-mf-muted">{{ t('ai.idea.note') }}</p>

    <p
      v-if="actionError"
      role="alert"
      data-idea-ai-error
      class="break-words rounded-md border border-mf-danger/40 bg-mf-danger/10 px-3 py-2 text-[12px] text-mf-danger"
    >
      {{ actionError }}
    </p>
    <p
      v-if="actionDone"
      role="status"
      data-idea-ai-done
      class="rounded-md border border-mf-success/40 bg-mf-success/10 px-3 py-2 text-[12px] text-mf-text"
    >
      {{ actionDone }}
    </p>

    <p
      v-if="!hasDrafts"
      data-idea-ai-drafts-empty
      class="rounded-md border border-dashed border-mf-border px-3 py-3 text-center text-[12px] text-mf-muted"
    >
      {{ t('ai.idea.draftsEmpty') }}
    </p>

    <section v-if="aiRequirements.length > 0" data-ai-drafts-requirements class="flex flex-col gap-2">
      <h4 class="text-[13px] font-semibold text-mf-text">
        {{ t('ai.idea.draftsRequirements') }}
        <span class="font-mono text-[11px] text-mf-muted">{{ aiRequirements.length }}</span>
      </h4>
      <ul class="flex flex-col gap-1.5">
        <li
          v-for="item in aiRequirements"
          :key="item.id"
          :data-ai-item-id="item.id"
          data-ai-item-kind="requirement"
          class="flex flex-wrap items-start justify-between gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
        >
          <div class="min-w-0 flex-1">
            <p class="break-words text-[13px] font-medium text-mf-text">{{ item.title }}</p>
            <p class="text-[11px] text-mf-muted">{{ item.kind }} · {{ item.description || '—' }}</p>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              data-action="idea-ai-approve"
              :aria-label="t('ai.idea.approveItemAria', { title: item.title })"
              :disabled="busyKey === 'req:' + item.id"
              class="rounded-md border border-mf-success/50 px-2 py-0.5 text-[11px] font-medium text-mf-success hover:bg-mf-success/10 disabled:opacity-60"
              @click="approveRequirement(item)"
            >
              {{ t('ai.idea.approveItem') }}
            </button>
            <button
              type="button"
              data-action="idea-ai-reject"
              :aria-label="t('ai.idea.rejectItemAria', { title: item.title })"
              :disabled="busyKey === 'req:' + item.id"
              class="rounded-md border border-mf-danger/50 px-2 py-0.5 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
              @click="rejectRequirement(item)"
            >
              {{ t('ai.idea.rejectItem') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="aiStories.length > 0" data-ai-drafts-stories class="flex flex-col gap-2">
      <h4 class="text-[13px] font-semibold text-mf-text">
        {{ t('ai.idea.draftsStories') }}
        <span class="font-mono text-[11px] text-mf-muted">{{ aiStories.length }}</span>
      </h4>
      <ul class="flex flex-col gap-1.5">
        <li
          v-for="item in aiStories"
          :key="item.id"
          :data-ai-item-id="item.id"
          data-ai-item-kind="story"
          class="flex flex-wrap items-start justify-between gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
        >
          <div class="min-w-0 flex-1">
            <p v-if="item.title" class="break-words text-[13px] font-medium text-mf-text">{{ item.title }}</p>
            <p class="break-words text-[12px] text-mf-text">
              Sebagai {{ item.asA }}, saya ingin {{ item.iWant }} agar {{ item.soThat }}.
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              data-action="idea-ai-approve"
              :aria-label="t('ai.idea.approveItemAria', { title: item.title || item.asA })"
              :disabled="busyKey === 'story:' + item.id"
              class="rounded-md border border-mf-success/50 px-2 py-0.5 text-[11px] font-medium text-mf-success hover:bg-mf-success/10 disabled:opacity-60"
              @click="approveStory(item)"
            >
              {{ t('ai.idea.approveItem') }}
            </button>
            <button
              type="button"
              data-action="idea-ai-reject"
              :aria-label="t('ai.idea.rejectItemAria', { title: item.title || item.asA })"
              :disabled="busyKey === 'story:' + item.id"
              class="rounded-md border border-mf-danger/50 px-2 py-0.5 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
              @click="rejectStory(item)"
            >
              {{ t('ai.idea.rejectItem') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <section v-if="aiCriteria.length > 0" data-ai-drafts-criteria class="flex flex-col gap-2">
      <h4 class="text-[13px] font-semibold text-mf-text">
        {{ t('ai.idea.draftsCriteria') }}
        <span class="font-mono text-[11px] text-mf-muted">{{ aiCriteria.length }}</span>
      </h4>
      <ul class="flex flex-col gap-1.5">
        <li
          v-for="item in aiCriteria"
          :key="item.id"
          :data-ai-item-id="item.id"
          data-ai-item-kind="criteria"
          class="flex flex-wrap items-start justify-between gap-2 rounded-md border border-mf-border bg-mf-app p-2.5"
        >
          <div class="min-w-0 flex-1">
            <p class="break-words text-[12px] text-mf-text">
              <strong>Given</strong> {{ item.given }} <strong>When</strong> {{ item.when }}
              <strong>Then</strong> {{ item.then }}
            </p>
          </div>
          <div class="flex shrink-0 items-center gap-1.5">
            <button
              type="button"
              data-action="idea-ai-approve"
              :aria-label="t('ai.idea.approveItemAria', { title: item.given })"
              :disabled="busyKey === 'ac:' + item.id"
              class="rounded-md border border-mf-success/50 px-2 py-0.5 text-[11px] font-medium text-mf-success hover:bg-mf-success/10 disabled:opacity-60"
              @click="approveCriterion(item)"
            >
              {{ t('ai.idea.approveItem') }}
            </button>
            <button
              type="button"
              data-action="idea-ai-reject"
              :aria-label="t('ai.idea.rejectItemAria', { title: item.given })"
              :disabled="busyKey === 'ac:' + item.id"
              class="rounded-md border border-mf-danger/50 px-2 py-0.5 text-[11px] font-medium text-mf-danger hover:bg-mf-danger/10 disabled:opacity-60"
              @click="rejectCriterion(item)"
            >
              {{ t('ai.idea.rejectItem') }}
            </button>
          </div>
        </li>
      </ul>
    </section>

    <section class="flex flex-col gap-2 border-t border-mf-border pt-3">
      <h4 class="text-[13px] font-semibold text-mf-text">{{ t('ai.proposal.title') }}</h4>
      <AiProposalPanel
        :project-id="projectId"
        :proposals="proposals"
        :loading="proposalsLoading"
        :error="proposalsError"
        @decided="decided"
      />
    </section>
  </div>
</template>
