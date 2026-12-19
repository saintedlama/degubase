import { watch } from 'vue'
import { useDark, useToggle } from '@vueuse/core'

const isDark = useDark()
const toggle = useToggle(isDark)

// Keep standalone window titlebar theme-color aligned with user theme toggle.
if (typeof document !== 'undefined') {
  watch(
    isDark,
    (dark) => {
      const color = dark ? '#252526' : '#ffffff'
      document.querySelectorAll('meta[name="theme-color"]').forEach((meta) => {
        meta.setAttribute('content', color)
      })
    },
    { immediate: true },
  )
}

export function useTheme() {
  return { isDark, toggle }
}
