<script setup lang="ts">
import { t } from '../../i18n'
import WideModal from '../common/WideModal.vue'
import GitPanel from './GitPanel.vue'

defineProps<{ projectId: string }>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'changed'): void
}>()
</script>

<template>
  <WideModal :title="t('git.dialogTitle')" @close="emit('close')">
    <GitPanel :project-id="projectId" @changed="emit('changed')" @close="emit('close')" />
  </WideModal>
</template>
