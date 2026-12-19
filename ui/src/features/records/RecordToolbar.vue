<template>
  <div class="flex flex-wrap sm:flex-nowrap items-center gap-1 sm:gap-2 px-3 sm:px-5 min-h-13 py-1.5 sm:py-0 sm:h-13 bg-surface-1 border-b border-border-1 shrink-0">
    <button
      class="inline-flex items-center gap-1 text-xs font-medium text-text-2 hover:text-text-1 transition-colors bg-transparent border-none cursor-pointer px-1.5 sm:px-2 py-1 rounded hover:bg-border-1 shrink-0"
      title="Back"
      aria-label="Back"
      @click="$emit('close')"
    >
      <RiArrowLeftSLine size="16" />
      <span class="hidden sm:inline">Back</span>
    </button>
    <div class="w-px h-4 bg-border-1 shrink-0" />
    <span class="text-xs text-text-2 shrink-0">Record #{{ row.id }}</span>
    <span v-if="rowTitle" class="text-sm font-medium text-text-1 truncate min-w-0 flex-1">{{ rowTitle }}</span>
    <span v-else class="flex-1 min-w-0" />

    <!-- Focus + position indicator -->
    <div v-if="focusedFieldName || (rowIndex >= 0 && navTotal > 0)" class="hidden sm:flex items-center gap-1.5 text-xs text-text-3 shrink-0">
      <template v-if="focusedFieldName">
        <span class="inline-flex items-center gap-1 px-2 py-0.5 rounded-full bg-brand-50 dark:bg-brand-900/30 text-brand-700 dark:text-brand-300 font-medium">
          {{ focusedFieldName }}
          <button
            class="bg-transparent border-none cursor-pointer p-0 text-current opacity-70 hover:opacity-100 leading-none"
            title="Exit field focus (Esc)"
            @click="$emit('clear-focus')"
          >×</button>
        </span>
      </template>
      <span v-if="rowIndex >= 0 && navTotal > 0" data-testid="record-nav-position">
        {{ rowIndex + 1 }} of {{ navTotal }}
      </span>
    </div>

    <!-- Save status -->
    <span v-if="saveStatus" class="shrink-0 text-xs transition-opacity duration-300"
      :class="saveStatus === 'Saved' ? 'text-emerald-500' : 'text-text-2'"
    >{{ saveStatus }}</span>

    <!-- Read / Edit mode toggle -->
    <div class="flex items-center rounded-md border border-border-1 overflow-hidden bg-surface-2 shrink-0" role="group" aria-label="Record mode">
      <button
        type="button"
        data-testid="record-mode-read"
        class="inline-flex items-center gap-1 px-2 sm:px-2.5 py-1 text-xs font-medium border-none cursor-pointer transition-colors"
        :class="mode === 'read' ? 'bg-brand-50 dark:bg-brand-900/30 text-brand-700 dark:text-brand-300' : 'bg-transparent text-text-2 hover:text-text-1'"
        title="Read mode (e)"
        aria-label="Read mode"
        @click="$emit('update:mode', 'read')"
      >
        <RiEyeLine size="13" />
        <span class="hidden sm:inline">Read</span>
      </button>
      <button
        type="button"
        data-testid="record-mode-edit"
        class="inline-flex items-center gap-1 px-2 sm:px-2.5 py-1 text-xs font-medium border-none border-l border-border-1 cursor-pointer transition-colors"
        :class="mode === 'edit' ? 'bg-brand-50 dark:bg-brand-900/30 text-brand-700 dark:text-brand-300' : 'bg-transparent text-text-2 hover:text-text-1'"
        title="Edit mode (e)"
        aria-label="Edit mode"
        @click="$emit('update:mode', 'edit')"
      >
        <RiPencilLine size="13" />
        <span class="hidden sm:inline">Edit</span>
      </button>
    </div>

    <!-- Copy link -->
    <button
      class="shrink-0 inline-flex items-center gap-1 text-xs font-medium text-text-2 hover:text-text-1 bg-transparent border-none cursor-pointer px-1.5 sm:px-2 py-1 rounded hover:bg-border-1 transition-colors"
      :title="linkCopied ? 'Copied!' : 'Copy link to this record'"
      @click="copyLink"
    >
      <RiLink v-if="!linkCopied" size="14" />
      <RiCheckLine v-else size="14" class="text-emerald-500" />
      <span class="hidden md:inline">{{ linkCopied ? 'Copied' : 'Copy link' }}</span>
    </button>

    <div v-if="mode !== 'read' || prevRowId != null || nextRowId != null" class="w-px h-4 bg-border-1 shrink-0 hidden sm:block" />

    <!-- Modifying record actions (hidden in Read mode) -->
    <template v-if="mode !== 'read'">
      <!-- New record -->
      <IconButton
        :border="false"
        title="New record"
        class="shrink-0 w-7 h-7 rounded hover:bg-border-1"
        @click="$emit('create-row')"
      >
        <RiAddLine size="15" />
      </IconButton>

      <!-- Duplicate record -->
      <IconButton
        :border="false"
        title="Duplicate record"
        class="shrink-0 w-7 h-7 rounded hover:bg-border-1"
        @click="$emit('duplicate-row')"
      >
        <RiFileCopyLine size="14" />
      </IconButton>

      <!-- Delete record -->
      <IconButton
        :border="false"
        danger
        title="Delete record"
        class="shrink-0 w-7 h-7 rounded hover:bg-red-50 dark:hover:bg-red-950/40"
        @click="$emit('delete-row')"
      >
        <RiDeleteBin6Line size="14" />
      </IconButton>
    </template>

    <!-- Prev / Next navigation -->
    <div v-if="prevRowId != null || nextRowId != null" class="flex items-center gap-0.5 shrink-0 border border-border-1 rounded-md overflow-hidden">
      <button
        class="flex items-center justify-center w-7 h-7 bg-transparent border-none transition-colors"
        :class="prevRowId != null ? 'text-text-2 hover:text-text-1 hover:bg-border-1 cursor-pointer' : 'text-zinc-200 dark:text-[#4a4a4a] cursor-default'"
        :disabled="prevRowId == null"
        title="Previous record"
        aria-label="Previous record"
        @click="prevRowId != null && $emit('navigate', prevRowId)"
      >
        <RiArrowUpSLine size="16" />
      </button>
      <div class="w-px h-4 bg-border-1" />
      <button
        class="flex items-center justify-center w-7 h-7 bg-transparent border-none transition-colors"
        :class="nextRowId != null ? 'text-text-2 hover:text-text-1 hover:bg-border-1 cursor-pointer' : 'text-zinc-200 dark:text-[#4a4a4a] cursor-default'"
        :disabled="nextRowId == null"
        title="Next record"
        aria-label="Next record"
        @click="nextRowId != null && $emit('navigate', nextRowId)"
      >
        <RiArrowDownSLine size="16" />
      </button>
    </div>
  </div>
</template>

<script setup>
import { ref } from 'vue'
import IconButton from '../../foundation/IconButton.vue'
import {
  RiArrowLeftSLine, RiArrowUpSLine, RiArrowDownSLine, RiLink, RiCheckLine,
  RiAddLine, RiFileCopyLine, RiDeleteBin6Line, RiEyeLine, RiPencilLine,
} from '@remixicon/vue'

const props = defineProps({
  row: { type: Object, required: true },
  rowTitle: { type: String, default: '' },
  saveStatus: { type: String, default: '' },
  workspaceCode: { type: String, required: true },
  tableCode: { type: String, required: true },
  prevRowId: { type: Number, default: null },
  nextRowId: { type: Number, default: null },
  rowIndex: { type: Number, default: -1 },
  navTotal: { type: Number, default: 0 },
  mode: { type: String, default: 'edit' },
  focusedFieldName: { type: String, default: '' },
})
defineEmits(['close', 'create-row', 'duplicate-row', 'delete-row', 'navigate', 'update:mode', 'clear-focus'])

const linkCopied = ref(false)
function copyLink() {
  const url = `${location.origin}/workspaces/${props.workspaceCode}/tables/${props.tableCode}/rows/${props.row.id}`
  navigator.clipboard.writeText(url).then(() => {
    linkCopied.value = true
    setTimeout(() => { linkCopied.value = false }, 2000)
  })
}
</script>
