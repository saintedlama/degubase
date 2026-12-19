<template>
  <div :class="['annotation-md', reading && 'reading']" ref="containerEl" v-html="rendered" />
</template>

<script setup>
import { computed, ref, watch, nextTick } from 'vue'
import MarkdownIt from 'markdown-it'
import mermaid from 'mermaid'
import { useTheme } from './useTheme.js'

const md = new MarkdownIt({ breaks: true, linkify: true })
const defaultLinkOpen = md.renderer.rules.link_open || ((tokens, idx, options, _env, self) => self.renderToken(tokens, idx, options))
md.renderer.rules.link_open = (tokens, idx, options, env, self) => {
  tokens[idx].attrSet('target', '_blank')
  tokens[idx].attrSet('rel', 'noopener noreferrer')
  return defaultLinkOpen(tokens, idx, options, env, self)
}

const containerEl = ref(null)
const { isDark } = useTheme()

const props = defineProps({
  content: { type: String, default: '' },
  reading: { type: Boolean, default: false },
})

const rendered = computed(() => props.content ? md.render(props.content) : '')

let diagramCounter = 0
let renderEpoch = 0

async function renderMermaidBlocks() {
  if (!containerEl.value) return
  const epoch = ++renderEpoch
  mermaid.initialize({
    startOnLoad: false,
    theme: isDark.value ? 'dark' : 'neutral',
    securityLevel: 'loose',
  })
  const blocks = containerEl.value.querySelectorAll('code.language-mermaid')
  for (const block of blocks) {
    if (epoch !== renderEpoch) return
    const source = block.textContent ?? ''
    if (!source.trim()) continue
    const id = `mermaid-md-${++diagramCounter}`
    const wrapper = block.closest('pre') ?? block
    try {
      const result = await mermaid.render(id, source)
      if (epoch !== renderEpoch) return
      const div = document.createElement('div')
      div.className = 'mermaid-block'
      div.innerHTML = result.svg
      wrapper.replaceWith(div)
    } catch (e) {
      if (epoch !== renderEpoch) return
      const errDiv = document.createElement('div')
      errDiv.className = 'mermaid-error'
      errDiv.textContent = e?.message ?? String(e)
      wrapper.replaceWith(errDiv)
    }
  }
}

watch(rendered, () => nextTick(renderMermaidBlocks), { immediate: true })
watch(isDark, () => {
  if (!containerEl.value || !rendered.value) return
  if (!props.content.includes('mermaid')) return
  containerEl.value.innerHTML = rendered.value
  nextTick(renderMermaidBlocks)
})
</script>

<style>
.annotation-md p { margin: 0 0 0.25em; }
.annotation-md p:last-child { margin-bottom: 0; }
.annotation-md strong { font-weight: 600; }
.annotation-md em { font-style: italic; }
.annotation-md code { font-family: ui-monospace, monospace; font-size: 0.9em; background: var(--code-bg, rgba(0,0,0,.06)); border-radius: 3px; padding: 0.05em 0.25em; }
.annotation-md pre { background: var(--codeblock-bg, #1e1e2e); color: var(--codeblock-text, #cdd6f4); border-radius: 8px; padding: 0.9em 1.1em; overflow-x: auto; font-family: ui-monospace, monospace; font-size: 0.875em; line-height: 1.6; margin: 0.6em 0; }
.annotation-md pre code { background: none; padding: 0; color: inherit; font-size: inherit; }
.annotation-md ul { list-style: disc; padding-left: 1.2em; margin: 0.2em 0; }
.annotation-md ol { list-style: decimal; padding-left: 1.2em; margin: 0.2em 0; }
.annotation-md li { margin: 0.1em 0; }
.annotation-md blockquote { border-left: 3px solid var(--blockquote-border, #d4d4d8); padding-left: 1em; color: var(--blockquote-text, #71717a); font-style: italic; margin: 0.5em 0; }
.annotation-md hr { border: none; border-top: 1px solid var(--border-1, #e4e4e7); margin: 1em 0; }
.annotation-md h1 { font-size: 1.5em; font-weight: 700; line-height: 1.3; margin: 0.8em 0 0.35em; }
.annotation-md h2 { font-size: 1.25em; font-weight: 650; line-height: 1.35; margin: 0.7em 0 0.3em; }
.annotation-md h3 { font-size: 1.1em; font-weight: 600; line-height: 1.4; margin: 0.6em 0 0.25em; }
.annotation-md h1:first-child, .annotation-md h2:first-child, .annotation-md h3:first-child { margin-top: 0; }
.annotation-md a { color: var(--color-brand-600, #D2691E); text-decoration: underline; }
.dark .annotation-md a { color: var(--color-brand-400, #E9967A); }
.annotation-md.reading { font-size: 15px; line-height: 1.75; }
.annotation-md.reading p { margin: 0 0 0.75em; }
.annotation-md.reading p:last-child { margin-bottom: 0; }
.annotation-md.reading ul, .annotation-md.reading ol { padding-left: 1.5em; margin: 0.5em 0; }
.annotation-md .mermaid-block svg { max-width: 100%; height: auto; }
.annotation-md .mermaid-error { font-family: ui-monospace, monospace; font-size: 0.85em; color: #dc2626; white-space: pre-wrap; }
</style>
