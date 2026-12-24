<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: fitur Architecture Discussion diisi pada sesi_07. -->
  <section class="p-6">
    <PageHeader :title="t('pages.architecture.title')" :description="t('pages.architecture.description')" />
    <EmptyState icon="bx-chat" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
