<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: fitur Design System diisi pada sesi_08. -->
  <section class="p-6">
    <PageHeader :title="t('pages.designSystem.title')" :description="t('pages.designSystem.description')" />
    <EmptyState icon="bx-palette" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
