<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: fitur The Idea diisi pada sesi_06. -->
  <section class="p-6">
    <PageHeader :title="t('pages.idea.title')" :description="t('pages.idea.description')" />
    <EmptyState icon="bx-bulb" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
