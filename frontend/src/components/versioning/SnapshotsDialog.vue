<script setup lang="ts">
import { t } from '../../i18n'
import WideModal from '../common/WideModal.vue'
import SnapshotsPanel from './SnapshotsPanel.vue'

defineProps<{ projectId: string }>()
const emit = defineEmits<{
  (e: 'close'): void
  (e: 'changed'): void
}>()
</script>

<template>
  <WideModal :title="t('versioning.dialogTitle')" @close="emit('close')">
    <SnapshotsPanel :project-id="projectId" @changed="emit('changed')" @close="emit('close')" />
  </WideModal>
</template>
