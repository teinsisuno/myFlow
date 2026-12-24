<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: fitur UI/UX Design diisi pada sesi_09. -->
  <section class="p-6">
    <PageHeader :title="t('pages.uiUx.title')" :description="t('pages.uiUx.description')" />
    <EmptyState icon="bx-layout" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
