<template>
  <!-- ── Cell variant: inline table cell editing ─────────────── -->
  <template v-if="variant === 'cell'">
    <input
      v-if="isNumber"
      v-model.number="localVal"
      type="number"
      class="cell-editor"
      @keyup.enter="emit('commit')"
      @keydown.tab.prevent="emit('tab', $event)"
      @keyup.escape="emit('cancel')"
      @blur="emit('commit')"
    />
    <input
      v-else-if="col.type === 'date'"
      v-model="localVal"
      type="date"
      class="cell-editor"
      @keyup.enter="emit('commit')"
      @keydown.tab.prevent="emit('tab', $event)"
      @keyup.escape="emit('cancel')"
      @blur="emit('commit')"
    />
    <input
      v-else-if="col.type === 'datetime'"
      v-model="localVal"
      type="datetime-local"
      class="cell-editor"
      @keyup.enter="emit('commit')"
      @keydown.tab.prevent="emit('tab', $event)"
      @keyup.escape="emit('cancel')"
      @blur="emit('commit')"
    />
    <SelectPicker
      v-else-if="col.type === 'single-select'"
      :model-value="localVal"
      :choices="choices"
      :col="col"
      variant="cell"
      :workspace-code="workspaceCode"
      :table-code="tableCode"
      @update:model-value="val => emit('update:modelValue', val)"
      @commit="emit('commit')"
      @cancel="emit('cancel')"
      @tab="emit('tab', $event)"
      @column-updated="emit('column-updated', $event)"
    />
    <EmojiPicker
      v-else-if="col.type === 'symbol' || col.type === 'emoji'"
      :model-value="localVal"
      variant="cell"
      @update:model-value="val => emit('update:modelValue', val)"
      @commit="emit('commit')"
      @cancel="emit('cancel')"
      @tab="emit('tab', $event)"
    />
    <input
      v-else
      v-model="localVal"
      class="cell-editor"
      @keyup.enter="emit('commit')"
      @keydown.tab.prevent="emit('tab', $event)"
      @keyup.escape="emit('cancel')"
      @blur="emit('commit')"
    />
  </template>

  <!-- ── Read variant: non-editable record reading posture ─────── -->
  <template v-else-if="variant === 'read'">
    <p v-if="col.type === 'created-at'" class="text-sm text-text-2">{{ formatDate(row.created_at) }}</p>
    <p v-else-if="col.type === 'updated-at'" class="text-sm text-text-2">{{ formatDate(row.updated_at) }}</p>

    <template v-else-if="col.type === 'markdown'">
      <MarkdownViewer v-if="localVal" :content="String(localVal)" reading class="text-text-1" />
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'mermaid'">
      <MarkdownViewer v-if="localVal" :content="'```mermaid\n' + localVal + '\n```'" reading />
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'long-text'">
      <div v-if="localVal" class="text-[15px] leading-relaxed text-text-1 whitespace-pre-wrap break-words">
        <template v-for="(seg, idx) in linkifySegments(localVal)" :key="idx">
          <a
            v-if="seg.href"
            :href="seg.href"
            target="_blank"
            rel="noopener noreferrer"
            class="text-brand-600 dark:text-brand-400 underline break-all"
          >{{ seg.text }}</a>
          <template v-else>{{ seg.text }}</template>
        </template>
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'url'">
      <a
        v-if="localVal"
        :href="safeHref(localVal)"
        target="_blank"
        rel="noopener noreferrer"
        class="text-sm text-brand-600 dark:text-brand-400 underline break-all"
      >{{ localVal }}</a>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'email'">
      <a
        v-if="localVal"
        :href="'mailto:' + localVal"
        class="text-sm text-brand-600 dark:text-brand-400 underline"
      >{{ localVal }}</a>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <span v-else-if="col.type === 'checkbox'" class="text-sm text-text-1">{{ localVal ? 'Yes' : 'No' }}</span>

    <template v-else-if="col.type === 'single-select'">
      <PillBadge v-if="localVal" :col="col" :value="localVal" />
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'multi-select'">
      <div v-if="localVal?.length" class="flex flex-wrap gap-1.5">
        <PillBadge v-for="v in [localVal].flat()" :key="v" :col="col" :value="v" />
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'symbol' || col.type === 'emoji'">
      <span v-if="localVal" class="text-xl leading-none" :title="getEmoji(localVal)?.label">{{ resolveEmoji(localVal) }}</span>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <div v-else-if="col.type === 'rating'" class="flex items-center gap-0.5">
      <span
        v-for="star in 5"
        :key="star"
        class="text-xl leading-none"
        :class="star <= (localVal || 0) ? 'text-amber-400' : 'text-zinc-200 dark:text-[#3c3c3c]'"
      >★</span>
      <span class="ml-1.5 text-sm text-text-2">{{ localVal || 0 }} / 5</span>
    </div>

    <template v-else-if="col.type === 'date'">
      <span v-if="localVal" class="text-sm text-text-1">{{ formatDateOnly(localVal) }}</span>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'datetime'">
      <span v-if="localVal" class="text-sm text-text-1">{{ formatDate(localVal) }}</span>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'percent'">
      <div v-if="localVal !== '' && localVal != null" class="flex items-center gap-3 max-w-xs">
        <div class="flex-1 h-2 bg-border-1 rounded-full overflow-hidden">
          <div
            class="h-full bg-brand-500 rounded-full transition-all"
            :style="{ width: Math.max(0, Math.min(100, Number(localVal) || 0)) + '%' }"
          />
        </div>
        <span class="text-sm font-medium text-text-1 tabular-nums">{{ formatNumber(localVal) }}%</span>
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="isNumber">
      <span v-if="localVal !== '' && localVal != null" class="text-sm text-text-1 tabular-nums">
        {{ col.type === 'currency' ? formatCurrency(localVal) : formatNumber(localVal) }}
      </span>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'file' || col.type === 'image'">
      <div v-if="fileMeta" class="flex items-start gap-3">
        <img
          v-if="col.type === 'image' && isImageMime(fileMeta.mimeType)"
          :src="fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId)"
          class="max-h-96 max-w-full w-auto object-contain rounded-lg border border-border-1 cursor-zoom-in bg-surface-2"
          :alt="fileMeta.filename"
          @click.stop="emit('lightbox', { src: fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId), alt: fileMeta.filename })"
        />
        <div v-else class="flex items-center gap-3 p-3 bg-surface-2 rounded-lg border border-border-1">
          <span class="text-xl">📄</span>
          <div class="min-w-0">
            <div class="text-sm font-medium text-text-1 truncate max-w-80">{{ fileMeta.filename }}</div>
            <div class="text-xs text-text-2">{{ formatFileSize(fileMeta.size) }}</div>
          </div>
        </div>
        <a
          :href="fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId)"
          :download="fileMeta.filename"
          class="flex items-center justify-center w-7 h-7 bg-transparent border border-border-1 text-text-2 cursor-pointer rounded-md hover:text-brand-600 hover:border-brand-400 transition-colors shrink-0"
          title="Download"
        >
          <RiDownloadLine size="14" />
        </a>
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'checklist'">
      <div v-if="localVal?.length" class="flex flex-col gap-2">
        <div class="flex items-center gap-2.5 max-w-xs">
          <span class="text-xs font-medium text-text-2 tabular-nums">
            {{ localVal.filter(i => i.checked).length }} / {{ localVal.length }}
          </span>
          <div class="flex-1 h-1.5 bg-border-1 rounded-full overflow-hidden">
            <div
              class="h-full bg-brand-500 rounded-full transition-all"
              :style="{ width: (localVal.filter(i => i.checked).length / localVal.length * 100) + '%' }"
            />
          </div>
        </div>
        <div class="flex flex-col gap-1.5">
          <div v-for="(item, idx) in localVal" :key="idx" class="flex items-center gap-2 text-sm">
            <span :class="item.checked ? 'text-brand-600 dark:text-brand-400' : 'text-text-3'">{{ item.checked ? '✓' : '○' }}</span>
            <span :class="item.checked ? 'line-through text-text-3' : 'text-text-1'">{{ item.text }}</span>
          </div>
        </div>
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else-if="col.type === 'row-link'">
      <div v-if="localVal" class="inline-flex items-center gap-2 px-3 py-1.5 rounded-lg border border-border-1 bg-surface-2 text-sm text-text-1">
        <RiNodeTree size="13" class="text-text-3 shrink-0" />
        <span>{{ localVal.label }}</span>
        <router-link
          :to="`/workspaces/${workspaceCode}/tables/${rowLinkTargetCode}/rows/${localVal.id}?mode=read&returnTo=${encodeURIComponent(route.fullPath)}`"
          class="text-text-3 hover:text-brand-600 transition-colors"
          title="Open linked record"
        >
          <RiArrowRightUpLine size="14" />
        </router-link>
      </div>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>

    <template v-else>
      <span v-if="localVal !== '' && localVal != null" class="text-sm text-text-1 break-words">{{ localVal }}</span>
      <span v-else class="text-sm text-text-3 italic">Empty</span>
    </template>
  </template>

  <!-- ── Form variant: record detail form fields ─────────────── -->
  <template v-else>
    <!-- Read-only system timestamps -->
    <p v-if="col.type === 'created-at'" class="text-sm text-text-2">{{ formatDate(row.created_at) }}</p>
    <p v-else-if="col.type === 'updated-at'" class="text-sm text-text-2">{{ formatDate(row.updated_at) }}</p>

    <!-- Markdown WYSIWYG -->
    <MarkdownEditor
      v-else-if="col.type === 'markdown'"
      :model-value="localVal"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
    />

    <!-- Mermaid diagram editor -->
    <MermaidEditor
      v-else-if="col.type === 'mermaid'"
      :model-value="localVal"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
    />

    <!-- Long text -->
    <textarea
      v-else-if="col.type === 'long-text'"
      v-model="localVal"
      rows="5"
      class="form-input resize-y font-[inherit] leading-relaxed"
      @change="emit('commit')"
    />

    <!-- Checkbox -->
    <label v-else-if="col.type === 'checkbox'" class="inline-flex items-center gap-2 cursor-pointer">
      <input
        type="checkbox"
        :checked="!!localVal"
        class="w-4 h-4 rounded accent-brand-600 cursor-pointer"
        @change="e => { emit('update:modelValue', e.target.checked); emit('commit') }"
      />
      <span class="text-sm text-text-1">{{ localVal ? 'Yes' : 'No' }}</span>
    </label>

    <!-- Single-select -->
    <SelectPicker
      v-else-if="col.type === 'single-select'"
      :model-value="localVal"
      :choices="choices"
      :col="col"
      variant="form"
      :workspace-code="workspaceCode"
      :table-code="tableCode"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
      @column-updated="emit('column-updated', $event)"
    />

    <!-- Emoji / Symbol -->
    <EmojiPicker
      v-else-if="col.type === 'symbol' || col.type === 'emoji'"
      :model-value="localVal"
      variant="form"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
    />

    <!-- Multi-select -->
    <MultiSelectEditor
      v-else-if="col.type === 'multi-select'"
      :model-value="localVal"
      :choices="choices"
      :column="col"
      :workspace-code="workspaceCode"
      :table-code="tableCode"
      class="border border-(--input-border) rounded-lg overflow-hidden"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
      @column-updated="emit('column-updated', $event)"
    />

    <!-- Date -->
    <input
      v-else-if="col.type === 'date'"
      v-model="localVal"
      type="date"
      class="form-input w-48"
      @change="emit('commit')"
    />

    <!-- Datetime -->
    <input
      v-else-if="col.type === 'datetime'"
      v-model="localVal"
      type="datetime-local"
      class="form-input w-64"
      @change="emit('commit')"
    />

    <!-- Rating -->
    <div v-else-if="col.type === 'rating'" class="flex items-center gap-0.5">
      <button
        v-for="star in 5"
        :key="star"
        class="text-2xl leading-none bg-transparent border-none p-1 cursor-pointer transition-colors"
        :class="star <= (localVal || 0) ? 'text-amber-400' : 'text-zinc-200 dark:text-[#3c3c3c] hover:text-amber-200'"
        @click="setRating(star)"
      >★</button>
      <span class="ml-1 text-sm text-text-2">{{ localVal || 0 }} / 5</span>
    </div>

    <!-- Number types (currency/percent with prefix/suffix) -->
    <div v-else-if="isNumber" class="flex items-center gap-1.5">
      <span v-if="col.type === 'currency'" class="text-sm text-text-2">$</span>
      <input
        v-model.number="localVal"
        type="number"
        class="form-input w-40"
        @change="emit('commit')"
      />
      <span v-if="col.type === 'percent'" class="text-sm text-text-2">%</span>
    </div>

    <!-- File / Image -->
    <template v-else-if="col.type === 'file' || col.type === 'image'">
      <!-- Single hidden input used for both initial upload and replace -->
      <input
        ref="fileInputEl"
        type="file"
        class="hidden"
        :accept="col.type === 'image' ? 'image/*' : undefined"
        @change="emit('file-upload', $event)"
      />

      <!-- File exists: preview + actions -->
      <div v-if="fileMeta" class="flex items-center gap-3">
        <img
          v-if="col.type === 'image' && isImageMime(fileMeta.mimeType)"
          :src="thumbnailUrl(workspaceCode, tableCode, rowId, fileMeta.fileId)"
          class="w-24 h-24 object-cover rounded-lg border border-border-1 cursor-zoom-in"
          :alt="fileMeta.filename"
          @click.stop="emit('lightbox', { src: fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId), alt: fileMeta.filename })"
        />
        <div v-else class="flex items-center gap-3 p-3 bg-surface-2 rounded-lg border border-border-1">
          <span class="text-xl">📄</span>
          <div class="min-w-0">
            <div class="text-sm font-medium text-text-1 truncate max-w-80">{{ fileMeta.filename }}</div>
            <div class="text-xs text-text-2">{{ formatFileSize(fileMeta.size) }}</div>
          </div>
        </div>
        <div class="flex items-center gap-1">
          <IconButton
            v-if="col.type === 'image' && isImageMime(fileMeta.mimeType)"
            class="w-7 h-7"
            title="View full size"
            @click.stop="emit('lightbox', { src: fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId), alt: fileMeta.filename })"
          >
            <RiFullscreenLine size="14" />
          </IconButton>
          <a
            :href="fileUrl(workspaceCode, tableCode, rowId, fileMeta.fileId)"
            :download="fileMeta.filename"
            class="flex items-center justify-center w-7 h-7 bg-transparent border border-border-1 text-text-2 cursor-pointer rounded-md hover:text-brand-600 hover:border-brand-400 transition-colors"
            title="Download"
          >
            <RiDownloadLine size="14" />
          </a>
          <IconButton
            class="w-7 h-7"
            title="Replace"
            @click="fileInputEl?.click()"
          >
            <RiUploadLine size="14" />
          </IconButton>
          <IconButton
            class="w-7 h-7"
            title="Remove"
            danger
            @click="emit('file-remove')"
          >
            <RiCloseLine size="14" />
          </IconButton>
        </div>
      </div>

      <!-- No file: upload prompt -->
      <label
        v-else
        class="inline-flex items-center gap-2 px-4 py-2 text-sm font-medium text-text-2 bg-surface-2 border border-dashed border-zinc-300 dark:border-[#4a4a4a] rounded-lg cursor-pointer hover:border-brand-400 hover:text-brand-600 transition-colors"
        @click.prevent="fileInputEl?.click()"
      >
        <RiUploadLine size="16" />
        {{ col.type === 'image' ? 'Upload Image' : 'Upload File' }}
      </label>
    </template>

    <!-- Checklist -->
    <ChecklistEditor
      v-else-if="col.type === 'checklist'"
      :model-value="localVal ?? []"
      class="border border-(--input-border) rounded-lg overflow-hidden"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
    />

    <!-- Row link -->
    <RowLinkPicker
      v-else-if="col.type === 'row-link'"
      :model-value="localVal"
      :workspace-code="workspaceCode"
      :target-table-code="rowLinkTargetCode"
      class="border border-(--input-border) rounded-lg overflow-hidden"
      @update:model-value="val => { emit('update:modelValue', val); emit('commit') }"
    />

    <!-- Text, email, url -->
    <input
      v-else
      v-model="localVal"
      :type="col.type === 'email' ? 'email' : col.type === 'url' ? 'url' : 'text'"
      class="form-input"
      @change="emit('commit')"
    />
  </template>
</template>

<script setup>
import { computed, ref } from 'vue'
import { useRoute } from 'vue-router'
import { fileUrl, thumbnailUrl } from '../../api/client.js'
import MarkdownEditor from '../../foundation/MarkdownEditor.vue'
import MarkdownViewer from '../../foundation/MarkdownViewer.vue'
import MermaidEditor from '../../foundation/MermaidEditor.vue'
import MultiSelectEditor from '../views/MultiSelectEditor.vue'
import SelectPicker from '../views/SelectPicker.vue'
import EmojiPicker from '../views/EmojiPicker.vue'
import PillBadge from '../../foundation/PillBadge.vue'
import ChecklistEditor from './ChecklistEditor.vue'
import RowLinkPicker from './RowLinkPicker.vue'
import { getEmoji, resolveEmoji } from '../views/emojis.js'
import { RiUploadLine, RiDownloadLine, RiCloseLine, RiFullscreenLine, RiNodeTree, RiArrowRightUpLine } from '@remixicon/vue'
import IconButton from '../../foundation/IconButton.vue'

const props = defineProps({
  modelValue: { default: null },
  col: { type: Object, required: true },
  variant: { type: String, default: 'cell' },
  row: { type: Object, default: null },
  workspaceCode: { type: String, default: '' },
  tableCode: { type: String, default: '' },
  rowId: { type: [Number, String], default: null },
})

const emit = defineEmits(['update:modelValue', 'commit', 'cancel', 'tab', 'file-upload', 'file-remove', 'lightbox', 'column-updated'])

const route = useRoute()
const fileInputEl = ref(null)

const localVal = computed({
  get: () => props.modelValue,
  set: val => emit('update:modelValue', val),
})

const isNumber = computed(() =>
  ['number', 'currency', 'percent'].includes(props.col.type)
)

const rowLinkTargetCode = computed(() => {
  if (props.col.type !== 'row-link') return ''
  const opts = typeof props.col.options === 'string' ? JSON.parse(props.col.options) : props.col.options
  return opts?.targetTableCode || props.tableCode
})

const choices = computed(() => {
  const opts = typeof props.col.options === 'string' ? JSON.parse(props.col.options) : props.col.options
  return opts?.choices ?? []
})

const fileMeta = computed(() => {
  const v = props.modelValue
  if (!v || typeof v !== 'object') return null
  return v
})

function isImageMime(mime) { return mime && mime.startsWith('image/') }

function formatDate(iso) {
  if (!iso) return ''
  return new Date(iso).toLocaleString(undefined, { dateStyle: 'medium', timeStyle: 'short' })
}

function formatFileSize(bytes) {
  if (bytes == null) return ''
  if (bytes < 1024) return bytes + ' B'
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB'
  return (bytes / (1024 * 1024)).toFixed(1) + ' MB'
}

function setRating(star) {
  const next = star === (props.modelValue || 0) ? 0 : star
  emit('update:modelValue', next)
  emit('commit')
}

function safeHref(raw) {
  const s = String(raw ?? '').trim()
  if (/^(https?:|mailto:|\/)/i.test(s)) return s
  return `https://${s}`
}

function formatDateOnly(val) {
  const s = String(val ?? '').trim()
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s)
  if (!m) return formatDate(s)
  return new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3])).toLocaleDateString(undefined, { dateStyle: 'medium' })
}

function formatNumber(val) {
  const n = Number(val)
  if (Number.isNaN(n)) return String(val)
  return new Intl.NumberFormat().format(n)
}

function formatCurrency(val) {
  const n = Number(val)
  if (Number.isNaN(n)) return `$${val}`
  return new Intl.NumberFormat(undefined, { style: 'currency', currency: 'USD' }).format(n)
}

function linkifySegments(raw) {
  const text = String(raw ?? '')
  const urlRe = /https?:\/\/[^\s<>"'`)\]]+/g
  const segments = []
  let last = 0
  for (const match of text.matchAll(urlRe)) {
    const idx = match.index ?? 0
    if (idx > last) segments.push({ text: text.slice(last, idx), href: null })
    segments.push({ text: match[0], href: match[0] })
    last = idx + match[0].length
  }
  if (last < text.length) segments.push({ text: text.slice(last), href: null })
  return segments
}
</script>

<style scoped>
.cell-editor {
  display: block;
  width: 100%;
  height: 34px;
  min-height: 34px;
  background: transparent;
  border: none;
  outline: none;
  color: var(--cell-text);
  font-size: 13px;
  font-family: inherit;
  padding: 0 10px;
  box-sizing: border-box;
  line-height: 34px;
  resize: none;
}
.cell-editor option { background: var(--cell-option-bg); }

.form-input {
  width: 100%;
  background: var(--input-bg);
  border: 1px solid var(--input-border);
  border-radius: 8px;
  color: var(--text-1);
  font-size: 14px;
  font-family: inherit;
  padding: 8px 12px;
  outline: none;
  transition: border-color 0.15s, box-shadow 0.15s;
  box-sizing: border-box;
}
.form-input:focus {
  border-color: var(--color-brand-600);
  box-shadow: 0 0 0 3px rgba(210, 105, 30, 0.12);
  background: var(--input-bg-focus);
}
</style>
