<script setup lang="ts">
import { t } from '../i18n'
import PageHeader from '../components/common/PageHeader.vue'
import EmptyState from '../components/common/EmptyState.vue'
</script>

<template>
  <!-- Placeholder sesi_04: diganti dashboard nyata pada sesi_05. -->
  <section class="p-6">
    <PageHeader :title="t('pages.dashboard.title')" :description="t('pages.dashboard.description')" />
    <EmptyState icon="bx-home-alt-2" :title="t('placeholder.title')" :description="t('placeholder.description')" />
  </section>
</template>
