<template>
  <div class="flex flex-col h-dvh overflow-hidden">
    <div
      v-if="isOffline"
      role="status"
      class="flex items-center justify-center gap-2 px-3 py-1.5 text-xs font-medium bg-amber-100 dark:bg-amber-950/70 text-amber-900 dark:text-amber-200 border-b border-amber-300 dark:border-amber-800/60 shrink-0"
    >
      <RiWifiOffLine size="14" />
      <span>You are offline — server connection unavailable.</span>
    </div>
    <div v-if="activeWorkspaceCode" class="flex flex-1 min-h-0 overflow-hidden">
      <div
        v-if="sidebarOpen"
        class="fixed inset-0 bg-black/50 z-40 md:hidden"
        @click="sidebarOpen = false"
      />
      <AppSidebar
        ref="sidebar"
        :workspace-code="activeWorkspaceCode"
        :active-table-code="activeTableCode"
        :open="sidebarOpen"
        @close="sidebarOpen = false"
      />
      <div class="flex-1 min-w-0 flex flex-col overflow-hidden">
        <AppTopNav :show-burger="true" :show-brand="false" @burger="sidebarOpen = true" />
        <main class="flex-1 min-w-0 overflow-y-auto bg-zinc-100 dark:bg-[#1e1e1e] flex flex-col">
          <RouterView />
        </main>
      </div>
    </div>
    <div v-else class="flex-1 min-h-0 overflow-y-auto">
      <RouterView />
    </div>
  </div>
  <AppNotifications />
  <ProgressBar />
  <ConfirmDialog />
  <ReferencesBlockDialog />
</template>

<script setup>
import { ref, computed, watch, provide } from 'vue'
import { useRoute } from 'vue-router'
import { RiWifiOffLine } from '@remixicon/vue'
import AppSidebar from './foundation/AppSidebar.vue'
import AppTopNav from './foundation/AppTopNav.vue'
import AppNotifications from './foundation/AppNotifications.vue'
import ProgressBar from './foundation/ProgressBar.vue'
import ConfirmDialog from './foundation/ConfirmDialog.vue'
import ReferencesBlockDialog from './foundation/ReferencesBlockDialog.vue'
import { useTheme } from './foundation/useTheme.js'
import { usePwa } from './foundation/usePwa.js'

useTheme()
const { isOffline } = usePwa()

const route = useRoute()
const sidebar = ref(null)
const sidebarOpen = ref(false)

const activeWorkspaceCode = computed(() => route.params.workspaceCode || null)
const activeTableCode = computed(() => route.params.tableCode || null)

watch(() => route.path, () => { sidebarOpen.value = false })

watch(activeTableCode, (newCode, oldCode) => {
  if (oldCode && !newCode) sidebar.value?.reload()
})

provide('reloadSidebar', () => sidebar.value?.reload())
</script>
