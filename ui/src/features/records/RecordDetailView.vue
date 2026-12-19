<template>
  <div class="flex flex-col flex-1 min-h-0 overflow-hidden">
    <div v-if="loading" class="flex-1 flex items-center justify-center text-sm text-zinc-400">Loading…</div>
    <div v-else-if="!currentRow || !table" class="flex-1 flex items-center justify-center text-sm text-zinc-400">Row not found.</div>
    <RecordView
      v-else
      :workspace-code="route.params.workspaceCode"
      :table-code="route.params.tableCode"
      :table="table"
      :row="currentRow"
      :row-index="navIndex"
      :nav-total="navTotal"
      :prev-row-id="prevRowId"
      :next-row-id="nextRowId"
      :auto-focus="route.query.new === '1'"
      :mode="viewMode"
      :focused-col-code="focusedColCode"
      @update:mode="onModeChange"
      @update:focused-col-code="onFocusChange"
      @close="goBack"
      @navigate="navigateTo"
      @row-updated="onRowUpdated"
      @row-deleted="onRowDeleted"
      @row-created="onRowCreated"
      @column-updated="onColumnUpdated"
    />
  </div>
</template>

<script setup>
import { ref, computed, watch } from 'vue'
import { useRoute, useRouter } from 'vue-router'
import { api } from '../../api/client.js'
import RecordView from './RecordView.vue'
import { useTableEvents } from './useTableEvents.js'

const NAV_PAGE_SIZE = 200

const route = useRoute()
const router = useRouter()

const table = ref(null)
const currentRow = ref(null)  // the displayed record — always fetched directly by ID
const navRows = ref([])       // ordered row IDs matching the originating view
const navTotal = ref(0)
const navPage = ref(0)
const navQueryParams = ref({})
const loading = ref(true)

// Session state across row navigation (Edit remains default per design decision)
const viewMode = ref(route.query.mode === 'read' && route.query.new !== '1' ? 'read' : 'edit')
const focusedColCode = ref(route.query.focus ? String(route.query.focus) : null)

const rowId = computed(() => Number(route.params.rowId))
const navIndex = computed(() => navRows.value.findIndex(r => r.id === rowId.value))
const prevRowId = computed(() => navIndex.value > 0 ? navRows.value[navIndex.value - 1].id : null)
const nextRowId = computed(() => (
  navIndex.value >= 0 && navIndex.value < navRows.value.length - 1
    ? navRows.value[navIndex.value + 1].id
    : null
))

function resolveNavParams(tbl) {
  const viewCode = route.query.view || tbl?.views?.[0]?.code
  const view = tbl?.views?.find(v => v.code === viewCode)
  const rawCfg = view?.config
  let cfg = {}
  if (typeof rawCfg === 'string') {
    try { cfg = JSON.parse(rawCfg) } catch { cfg = {} }
  } else if (rawCfg && typeof rawCfg === 'object') {
    cfg = rawCfg
  }

  let filters = cfg.filters ?? []
  let sort = cfg.sort ?? []
  if (sort && !Array.isArray(sort)) sort = [sort]

  if (route.query.filters) {
    try { filters = JSON.parse(String(route.query.filters)) } catch {}
  }
  if (route.query.sort) {
    try {
      const parsed = JSON.parse(String(route.query.sort))
      sort = Array.isArray(parsed) ? parsed : [parsed]
    } catch {}
  }

  const params = { pageSize: NAV_PAGE_SIZE, select: '_id' }
  if (filters?.length) params.filters = JSON.stringify(filters)
  if (sort?.length) params.sort = JSON.stringify(sort)
  if (route.query.q) params.q = String(route.query.q)
  return params
}

let navFetchPromise = null

async function fetchNavPage(page) {
  if (navFetchPromise) return navFetchPromise
  navFetchPromise = (async () => {
    const r = await api.listRows(
      route.params.workspaceCode,
      route.params.tableCode,
      { ...navQueryParams.value, page },
    )
    const incoming = r?.data ?? []
    const seen = new Set(navRows.value.map(item => item.id))
    for (const item of incoming) {
      if (!seen.has(item.id)) {
        navRows.value.push(item)
        seen.add(item.id)
      }
    }
    navTotal.value = r?.total ?? navRows.value.length
    navPage.value = page
    return incoming.length
  })()
  try {
    return await navFetchPromise
  } finally {
    navFetchPromise = null
  }
}

async function ensureNavCoversCurrent() {
  // Ensure current row and at least one subsequent row (when available) are loaded,
  // lifting the 200-row cap for views with >200 rows.
  while (
    navRows.value.length < navTotal.value &&
    (navIndex.value === -1 || navIndex.value >= navRows.value.length - 1)
  ) {
    const added = await fetchNavPage(navPage.value + 1)
    if (added === 0) break
  }
}

async function loadCurrentRow() {
  currentRow.value = await api.getRow(
    route.params.workspaceCode,
    route.params.tableCode,
    rowId.value,
  )
}

async function load() {
  loading.value = true
  navRows.value = []
  navTotal.value = 0
  navPage.value = 0
  viewMode.value = route.query.mode === 'read' && route.query.new !== '1' ? 'read' : 'edit'
  focusedColCode.value = route.query.focus ? String(route.query.focus) : null
  try {
    // Fetch table metadata and current record in parallel first so nav list uses active view's filters/sort.
    const [t, row] = await Promise.all([
      api.getTable(route.params.workspaceCode, route.params.tableCode),
      api.getRow(route.params.workspaceCode, route.params.tableCode, rowId.value),
    ])
    table.value = t
    currentRow.value = row
    navQueryParams.value = resolveNavParams(t)
    await fetchNavPage(1)
    await ensureNavCoversCurrent()
  } finally {
    loading.value = false
  }
}

// Reload table + nav list when the workspace/table changes
watch(() => `${route.params.workspaceCode}/${route.params.tableCode}`, load, { immediate: true })

// When navigating between records in the same table, refetch the record and advance nav pagination if needed
watch(rowId, async (id, oldId) => {
  if (id && oldId && id !== oldId) {
    await loadCurrentRow()
    await ensureNavCoversCurrent()
  }
})

watch(() => route.query.new, (val) => {
  if (val === '1') {
    viewMode.value = 'edit'
    focusedColCode.value = null
  }
})

function onModeChange(nextMode) {
  viewMode.value = nextMode
}

function onFocusChange(colCode) {
  focusedColCode.value = colCode
}

useTableEvents(
  () => route.params.workspaceCode,
  () => route.params.tableCode,
  {
    onUpdated(updatedRow) {
      if (updatedRow.id === rowId.value) currentRow.value = updatedRow
      const idx = navRows.value.findIndex(r => r.id === updatedRow.id)
      if (idx >= 0) navRows.value[idx] = updatedRow
    },
    onCreated(newRow) {
      if (!navRows.value.find(r => r.id === newRow.id)) {
        navRows.value.push(newRow)
        navTotal.value++
      }
    },
    onDeleted(id) {
      const idx = navRows.value.findIndex(r => r.id === id)
      if (idx >= 0) {
        navRows.value.splice(idx, 1)
        navTotal.value = Math.max(0, navTotal.value - 1)
      }
      if (id === rowId.value) {
        const nextId = navRows.value[idx]?.id ?? navRows.value[idx - 1]?.id ?? null
        if (nextId) navigateTo(nextId)
        else goBack()
      }
    },
  }
)

function goBack() {
  if (route.query.returnTo) {
    router.push(decodeURIComponent(String(route.query.returnTo)))
    return
  }
  const viewCode = route.query.view || table.value?.views?.[0]?.code
  if (viewCode) {
    const query = {}
    if (route.query.filters) query.filters = route.query.filters
    if (route.query.sort) query.sort = route.query.sort
    router.push({
      path: `/workspaces/${route.params.workspaceCode}/tables/${route.params.tableCode}/views/${viewCode}`,
      query,
    })
  } else {
    router.back()
  }
}

function navigateTo(targetRowId) {
  const query = { ...route.query }
  delete query.new
  if (viewMode.value === 'read') query.mode = 'read'
  else delete query.mode
  if (focusedColCode.value) query.focus = focusedColCode.value
  else delete query.focus

  router.push({
    path: `/workspaces/${route.params.workspaceCode}/tables/${route.params.tableCode}/rows/${targetRowId}`,
    query,
  })
}

function onRowUpdated(updatedRow) {
  currentRow.value = { ...(currentRow.value ?? {}), ...updatedRow }
  const idx = navRows.value.findIndex(r => r.id === updatedRow.id)
  if (idx >= 0) navRows.value[idx] = { ...navRows.value[idx], ...updatedRow }
}

function onRowDeleted(deletedRow) {
  const idx = navRows.value.findIndex(r => r.id === deletedRow.id)
  if (idx >= 0) {
    navRows.value.splice(idx, 1)
    navTotal.value = Math.max(0, navTotal.value - 1)
  }
  const nextId = navRows.value[idx]?.id ?? navRows.value[idx - 1]?.id ?? null
  if (nextId) navigateTo(nextId)
  else goBack()
}

function onRowCreated(newRow) {
  navRows.value.push(newRow)
  navTotal.value++
  navigateTo(newRow.id)
}

function onColumnUpdated(updatedCol) {
  if (!table.value) return
  table.value = {
    ...table.value,
    columns: table.value.columns.map(c => c.id === updatedCol.id ? updatedCol : c),
  }
}
</script>
