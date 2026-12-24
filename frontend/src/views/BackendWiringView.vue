<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: fitur Backend Wiring diisi pada sesi_11. -->
  <section class="p-6">
    <PageHeader :title="t('pages.backendWiring.title')" :description="t('pages.backendWiring.description')" />
    <EmptyState icon="bx-plug" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
