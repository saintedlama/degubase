// Installable PWA lifecycle (service worker registration, install prompt, offline status).
import { ref, readonly } from 'vue'
import { registerSW } from 'virtual:pwa-register'
import { useNotifications } from './useNotifications.js'

const canInstall = ref(false)
const isStandalone = ref(false)
const needRefresh = ref(false)
const isOffline = ref(typeof navigator !== 'undefined' ? !navigator.onLine : false)

let initialized = false
let deferredPrompt = null
let updateSW = null

function checkStandalone() {
  if (typeof window === 'undefined') return false
  return (
    window.matchMedia?.('(display-mode: standalone)')?.matches === true ||
    window.navigator?.standalone === true
  )
}

export function initPwa() {
  if (initialized || typeof window === 'undefined') return
  initialized = true

  isStandalone.value = checkStandalone()

  const mq = window.matchMedia?.('(display-mode: standalone)')
  mq?.addEventListener?.('change', (e) => {
    isStandalone.value = e.matches
    if (e.matches) {
      canInstall.value = false
      deferredPrompt = null
    }
  })

  window.addEventListener('beforeinstallprompt', (e) => {
    e.preventDefault()
    deferredPrompt = e
    canInstall.value = !isStandalone.value
  })

  window.addEventListener('appinstalled', () => {
    deferredPrompt = null
    canInstall.value = false
    isStandalone.value = true
  })

  window.addEventListener('online', () => {
    isOffline.value = false
  })

  window.addEventListener('offline', () => {
    isOffline.value = true
  })

  const { notify } = useNotifications()

  updateSW = registerSW({
    immediate: true,
    onNeedRefresh() {
      needRefresh.value = true
      notify('A new version of DeguBase is available.', 'info', 0, {
        label: 'Reload',
        onClick: () => applyUpdate(),
      })
    },
  })
}

export async function promptInstall() {
  if (!deferredPrompt) return false
  const promptEvent = deferredPrompt
  deferredPrompt = null
  canInstall.value = false
  await promptEvent.prompt()
  const result = await promptEvent.userChoice
  return result?.outcome === 'accepted'
}

export function applyUpdate() {
  needRefresh.value = false
  return updateSW?.(true)
}

export function usePwa() {
  return {
    canInstall: readonly(canInstall),
    isStandalone: readonly(isStandalone),
    needRefresh: readonly(needRefresh),
    isOffline: readonly(isOffline),
    promptInstall,
    applyUpdate,
  }
}
