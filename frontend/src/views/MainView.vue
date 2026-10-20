<script lang="ts" setup>
import { ref, computed, nextTick, onMounted, onUnmounted } from 'vue'
import { App } from '../../bindings/bw-lite/internal/app/index.js'
import { Events } from '@wailsio/runtime'

const props = defineProps<{
  state: any
  error?: string
  notice?: string
}>()

const emit = defineEmits<{
  'update:state': [state: any]
  'update:error': [msg: string]
}>()

const localError = ref('')
const unlocking = ref(false)
const unlockPassword = ref('')
const activeKey = ref<any>(null)
const menuPosition = ref({ top: 0, left: 0 })
const keyMenuRef = ref<HTMLElement | null>(null)
const keyMenuOffset = 8

// 签名确认对话框
const signDialogVisible = ref(false)
const signRequest = ref<any>(null)
const refreshDialogVisible = ref(false)
const refreshError = ref('')
const refreshPassword = ref('')
const refreshToken = ref('')
const refreshSubmitting = ref(false)
const refreshing = ref(false)
const refreshBusy = computed(() => refreshing.value || refreshSubmitting.value)
const refreshChallenge = ref<any>(null)
const refreshProvider = ref<number | null>(null)
const refreshRemember = ref(true)
const refreshEmailSending = ref(false)
const refreshEmailSent = ref(false)

// 事件取消函数
const unsubs: (() => void)[] = []
const isMounted = ref(false)

const statusText = computed(() => {
  if (!props.state?.loggedIn) return '未登录'
  if (props.state?.locked) return '已锁定'
  if (props.state?.offline) return '离线缓存'
  return '运行中'
})

const statusBadge = computed(() => {
  if (props.state?.locked || props.state?.offline) return 'badge-warning'
  return 'badge-success'
})

const lastSyncedText = computed(() => {
  if (!props.state?.lastSyncedAt) return ''
  return new Date(props.state.lastSyncedAt).toLocaleString()
})

async function refresh() {
  if (refreshBusy.value || refreshDialogVisible.value) return
  if (props.state?.offline) {
    openRefreshDialog()
    return
  }
  refreshing.value = true
  localError.value = ''
  try {
    const resp = await App.RefreshKeys({})
    if (!resp.success) {
      localError.value = resp.error || '刷新失败'
      if (resp.error?.includes('主密码') || resp.error?.includes('认证失败')) {
        openRefreshDialog()
      }
      return
    }
    emit('update:state', await App.GetState())
    localError.value = resp.error || ''
  } catch (e: any) {
    localError.value = e.message
  } finally {
    refreshing.value = false
  }
}

function openRefreshDialog() {
  refreshError.value = ''
  refreshDialogVisible.value = true
  refreshChallenge.value = null
  refreshToken.value = ''
  setTimeout(() => document.getElementById('refresh-password')?.focus(), 100)
}

function closeRefreshDialog() {
  if (refreshSubmitting.value) return
  refreshDialogVisible.value = false
  refreshPassword.value = ''
  refreshToken.value = ''
  refreshChallenge.value = null
}

async function sendRefreshEmailCode() {
  if (!refreshPassword.value || !props.state?.serverURL || !props.state?.email) return
  refreshEmailSending.value = true
  refreshError.value = ''
  try {
    await App.SendTwoFactorEmail({
      serverURL: props.state.serverURL,
      email: props.state.email,
      password: refreshPassword.value,
    })
    refreshEmailSent.value = true
  } catch (e: any) {
    refreshError.value = e.message || '发送邮箱验证码失败'
  } finally {
    refreshEmailSending.value = false
  }
}

async function submitRefresh() {
  if (!refreshPassword.value || refreshBusy.value) return
  refreshSubmitting.value = true
  refreshError.value = ''
  try {
    const resp = await App.RefreshKeys({
      password: refreshPassword.value,
      hasTwoFactorRequest: !!refreshChallenge.value,
      twoFactorProvider: refreshProvider.value ?? 0,
      twoFactorToken: refreshToken.value,
      rememberTwoFactor: refreshRemember.value,
    })
    if (resp.needs2FA) {
      refreshChallenge.value = resp
      const providers = resp.twoFactorProviders || []
      refreshProvider.value = resp.defaultTwoFactorProvider
        ?? providers.find((provider: any) => provider.supportsCode)?.id
        ?? providers[0]?.id
      refreshToken.value = ''
      refreshEmailSent.value = false
      return
    }
    if (!resp.success) {
      refreshError.value = resp.error || '刷新失败'
      return
    }
    emit('update:state', await App.GetState())
    localError.value = resp.error || ''
    refreshDialogVisible.value = false
    refreshPassword.value = ''
    refreshToken.value = ''
    refreshChallenge.value = null
  } catch (e: any) {
    refreshError.value = e.message || '刷新失败'
  } finally {
    refreshSubmitting.value = false
  }
}

async function lock() {
  try {
    const s = await App.LockVault()
    emit('update:state', s)
    localError.value = ''
  } catch (e: any) {
    localError.value = e.message
  }
}

async function unlock() {
  if (!unlockPassword.value) return
  unlocking.value = true
  try {
    const s = await App.UnlockVault({ password: unlockPassword.value })
    emit('update:state', s)
    localError.value = ''
    unlockPassword.value = ''
  } catch (e: any) {
    localError.value = e.message
  } finally {
    unlocking.value = false
  }
}

async function logout() {
  try {
    const s = await App.Logout()
    emit('update:state', s)
    localError.value = ''
  } catch (e: any) {
    localError.value = e.message
  }
}

async function toggleRemember() {
  try {
    const s = await App.SetRemember(!props.state?.remember)
    emit('update:state', s)
  } catch (e: any) {
    localError.value = e.message
  }
}

function copyToClipboard(text: string, label: string) {
  navigator.clipboard.writeText(text).then(() => {
    // brief visual feedback could be added here
  })
}

function placeKeyMenu(triggerRect: DOMRect) {
  const viewportPadding = 8
  const menuWidth = keyMenuRef.value?.offsetWidth || 176
  const menuHeight = keyMenuRef.value?.offsetHeight || 132
  let left = triggerRect.right + keyMenuOffset
  let top = triggerRect.top

  if (left + menuWidth + viewportPadding > window.innerWidth) {
    left = triggerRect.left - menuWidth - keyMenuOffset
  }
  if (left < viewportPadding) {
    left = Math.max(viewportPadding, window.innerWidth - menuWidth - viewportPadding)
  }
  if (top + menuHeight + viewportPadding > window.innerHeight) {
    top = window.innerHeight - menuHeight - viewportPadding
  }
  if (top < viewportPadding) {
    top = viewportPadding
  }

  menuPosition.value = { top, left }
}

async function openKeyMenu(event: MouseEvent, key: any) {
  event.preventDefault()
  event.stopPropagation()

  const trigger = event.currentTarget as HTMLElement | null
  if (!trigger) return

  const triggerRect = trigger.getBoundingClientRect()
  activeKey.value = key
  placeKeyMenu(triggerRect)
  await nextTick()
  placeKeyMenu(triggerRect)
}

function closeKeyMenu() {
  activeKey.value = null
}

function copyKeyValue(text: string, label: string) {
  copyToClipboard(text, label)
  closeKeyMenu()
}

function dismissKeyMenu() {
  closeKeyMenu()
}

function copySocketPath() {
  if (props.state?.socketPath) {
    copyToClipboard(`export SSH_AUTH_SOCK=${props.state.socketPath}`, 'Socket')
  }
}

// 签名确认对话框
async function approveSign() {
  try {
    await App.RespondSignRequest(true)
  } catch (e: any) {
    console.error('RespondSignRequest error', e)
  }
  signDialogVisible.value = false
  signRequest.value = null
}

async function denySign() {
  try {
    await App.RespondSignRequest(false)
  } catch (e: any) {
    console.error('RespondSignRequest error', e)
  }
  signDialogVisible.value = false
  signRequest.value = null
}

// 事件监听
function onSignRequest(event: any) {
  if (!isMounted.value) return
  try {
    closeKeyMenu()
    signRequest.value = JSON.parse(event.data)
    signDialogVisible.value = true
  } catch (e) {
    console.error('Parse sign request error', e)
  }
}

function onSignRequestDone() {
  if (!isMounted.value) return
  signDialogVisible.value = false
  signRequest.value = null
}

function onStateChange(event: any) {
  if (!isMounted.value) return
  closeKeyMenu()
  emit('update:state', event.data)
}

function onRequestUnlock() {
  if (!isMounted.value) return
  // 焦点跳转到密码输入框
  setTimeout(() => {
    document.getElementById('unlock-password')?.focus()
  }, 200)
}

function onRequestRefresh() {
  if (!isMounted.value) return
  refresh()
}

function onUnlockError(event: any) {
  if (!isMounted.value) return
  localError.value = event.data
}

onMounted(() => {
  isMounted.value = true
  unsubs.push(Events.On('sign-request', onSignRequest))
  unsubs.push(Events.On('sign-request-done', onSignRequestDone))
  unsubs.push(Events.On('state-changed', onStateChange))
  unsubs.push(Events.On('request-unlock', onRequestUnlock))
  unsubs.push(Events.On('request-refresh', onRequestRefresh))
  unsubs.push(Events.On('unlock-error', onUnlockError))
  document.addEventListener('click', dismissKeyMenu)
  window.addEventListener('scroll', dismissKeyMenu, true)
  window.addEventListener('resize', dismissKeyMenu)
})

onUnmounted(() => {
  isMounted.value = false
  for (const unsub of unsubs) {
    unsub()
  }
  document.removeEventListener('click', dismissKeyMenu)
  window.removeEventListener('scroll', dismissKeyMenu, true)
  window.removeEventListener('resize', dismissKeyMenu)
})

const displayError = computed(() => props.error || localError.value)
</script>

<template>
  <div class="main-view">
    <!-- 顶部状态栏 - Material Design Card -->
    <div class="status-card">
      <div class="status-left">
        <!-- Lock icon -->
        <svg v-if="state?.locked" class="status-icon warning" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <rect x="3" y="11" width="18" height="11" rx="2" ry="2"/>
          <path d="M7 11V7a5 5 0 0 1 10 0v4"/>
        </svg>
        <!-- Check circle icon -->
        <svg v-else class="status-icon success" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <path d="M22 11.08V12a10 10 0 1 1-5.93-9.14"/>
          <polyline points="22 4 12 14.01 9 11.01"/>
        </svg>
        <span class="badge" :class="statusBadge">{{ statusText }}</span>
      </div>
      <div class="status-right">
        <button class="icon-btn refresh-btn" type="button" :title="refreshBusy ? '正在刷新远端密钥' : '刷新远端密钥'" :disabled="refreshBusy" :aria-busy="refreshBusy" @click="refresh">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="icon-svg" :class="{ spinning: refreshBusy }">
            <polyline points="23 4 23 10 17 10"/>
            <path d="M20.49 15a9 9 0 1 1-2.12-9.36L23 10"/>
          </svg>
        </button>
        <span class="key-count">{{ state?.keyCount || 0 }} 个密钥</span>
      </div>
    </div>

    <div v-if="state?.offline && lastSyncedText" class="cache-meta">
      正在使用 {{ state.cacheSource === 'edge' ? 'Edge 导入缓存' : '本地缓存' }}，最近同步：{{ lastSyncedText }}
    </div>

    <!-- 错误提示 - Material Design Banner -->
    <div v-if="displayError" class="error-banner">
      <svg class="banner-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <circle cx="12" cy="12" r="10"/>
        <line x1="12" y1="8" x2="12" y2="12"/>
        <line x1="12" y1="16" x2="12.01" y2="16"/>
      </svg>
      <span class="banner-text">{{ displayError }}</span>
    </div>

    <div v-if="notice" class="success-banner">
      <svg class="banner-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
        <path d="M20 6L9 17l-5-5"/>
      </svg>
      <span class="banner-text">{{ notice }}</span>
    </div>

    <!-- 锁定状态：需要输入主密码解锁 -->
    <div v-if="state?.locked" class="locked-section">
      <svg class="locked-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.5" stroke-linecap="round" stroke-linejoin="round">
        <rect x="3" y="11" width="18" height="11" rx="2" ry="2"/>
        <path d="M7 11V7a5 5 0 0 1 10 0v4"/>
      </svg>
      <h2 class="locked-title">密码库已锁定</h2>
      <p class="locked-desc">输入主密码以解锁密码库并重新加载私钥。</p>

      <form class="unlock-form" @submit.prevent="unlock">
        <div class="md-field">
          <input
            id="unlock-password"
            v-model="unlockPassword"
            class="md-input"
            type="password"
            placeholder=" "
            required
            autocomplete="current-password"
          />
          <label class="md-floating-label" for="unlock-password">主密码</label>
        </div>
        <button type="submit" class="btn btn-primary unlock-btn" :disabled="unlocking || !unlockPassword">
          <span v-if="unlocking" class="btn-spinner"></span>
          {{ unlocking ? '解锁中...' : '解锁密码库' }}
        </button>
      </form>

      <!-- 锁定状态下显示登出按钮 -->
      <div class="locked-actions">
        <button class="btn btn-ghost logout-btn" @click="logout">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="btn-icon">
            <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
            <polyline points="16 17 21 12 16 7"/>
            <line x1="21" y1="12" x2="9" y2="12"/>
          </svg>
          登出
        </button>
      </div>
    </div>

    <!-- 正常运行 -->
    <template v-else>
      <!-- Socket 信息 - Material Design Card -->
      <div class="info-card" v-if="state?.socketPath">
        <div class="info-row">
          <span class="info-label">Socket 路径</span>
          <button class="icon-btn" @click="copySocketPath" title="复制 export 命令">
            <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="icon-svg">
              <rect x="9" y="9" width="13" height="13" rx="2" ry="2"/>
              <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
            </svg>
          </button>
        </div>
        <code class="info-value">{{ state.socketPath }}</code>
      </div>

      <!-- 密钥列表 -->
      <div class="keys-section">
        <h3 class="section-title">SSH Key 列表</h3>
        <div class="keys-list" v-if="state?.keys?.length">
          <div
            v-for="key in state.keys"
            :key="key.fingerprint"
            class="key-item"
            :class="{ active: activeKey?.fingerprint === key.fingerprint }"
            @click="openKeyMenu($event, key)"
            @contextmenu="openKeyMenu($event, key)"
          >
            <div class="key-icon-box" aria-hidden="true">
              <svg class="key-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round">
                <path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.78 7.78 5.5 5.5 0 0 1 7.78-7.78z"/>
                <path d="M12 12l4.5-4.5"/>
                <path d="M17 7l3 3"/>
                <path d="M19 4l2 2"/>
              </svg>
            </div>

            <div class="key-info">
              <div class="key-name-row">
                <span class="key-name">{{ key.name }}</span>
                <svg v-if="key.favorite" class="favorite-icon" viewBox="0 0 24 24" fill="currentColor" stroke="none" aria-label="收藏">
                  <polygon points="12 2 15.09 8.26 22 9.27 17 14.14 18.18 21.02 12 17.77 5.82 21.02 7 14.14 2 9.27 8.91 8.26 12 2"/>
                </svg>
              </div>
              <span class="key-fp">{{ key.fingerprint }}</span>
            </div>

            <div class="key-item-actions">
              <button class="key-menu-trigger" @click="openKeyMenu($event, key)" title="更多操作" type="button">
                <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" class="menu-trigger-icon">
                  <circle cx="12" cy="5" r="1"/>
                  <circle cx="12" cy="12" r="1"/>
                  <circle cx="12" cy="19" r="1"/>
                </svg>
              </button>
            </div>
          </div>
        </div>
        <div v-else class="keys-empty">
          没有加载到 SSH Key
        </div>
      </div>
    </template>

    <Teleport to="body">
      <div
        v-if="activeKey"
        ref="keyMenuRef"
        class="key-actions-menu"
        :style="{ top: `${menuPosition.top}px`, left: `${menuPosition.left}px` }"
        @click.stop
      >
        <button class="menu-item" type="button" @click="copyKeyValue(activeKey.publicKey, '公钥')">
          <svg class="menu-item-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/>
            <polyline points="14 2 14 8 20 8"/>
            <line x1="16" y1="13" x2="8" y2="13"/>
            <line x1="16" y1="17" x2="8" y2="17"/>
          </svg>
          <span>复制公钥</span>
        </button>
        <button class="menu-item" type="button" @click="copyKeyValue(activeKey.fingerprint, '指纹')">
          <svg class="menu-item-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <rect x="9" y="9" width="13" height="13" rx="2" ry="2"/>
            <path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/>
          </svg>
          <span>复制指纹</span>
        </button>
        <button class="menu-item" type="button" @click="copyKeyValue(activeKey.privateKey, '私钥')">
          <svg class="menu-item-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.9" stroke-linecap="round" stroke-linejoin="round">
            <path d="M21 2l-2 2m-7.61 7.61a5.5 5.5 0 1 1-7.78 7.78 5.5 5.5 0 0 1 7.78-7.78z"/>
            <path d="M12 12l4.5-4.5"/>
            <path d="M17 7l3 3"/>
            <path d="M19 4l2 2"/>
          </svg>
          <span>复制私钥</span>
        </button>
      </div>
    </Teleport>

    <!-- 签名确认对话框 - Material Design Dialog -->
    <Teleport to="body">
      <div v-if="refreshDialogVisible" class="dialog-overlay" @click.self="closeRefreshDialog">
        <form class="dialog-card" @submit.prevent="submitRefresh">
          <div class="dialog-header">
            <h3 class="dialog-title">恢复在线同步</h3>
          </div>
          <div class="dialog-body">
            <div v-if="refreshError" class="error-banner" role="alert">{{ refreshError }}</div>
            <div class="md-field">
              <input id="refresh-password" v-model="refreshPassword" class="md-input" type="password" placeholder=" " required autocomplete="current-password" />
              <label class="md-floating-label" for="refresh-password">主密码</label>
            </div>
            <template v-if="refreshChallenge">
              <div v-if="refreshChallenge.twoFactorProviders?.length > 1" class="md-field">
                <select v-model.number="refreshProvider" class="md-input md-select">
                  <option v-for="provider in refreshChallenge.twoFactorProviders" :key="provider.id" :value="provider.id" :disabled="!provider.supportsCode">
                    {{ provider.name }}
                  </option>
                </select>
                <label class="md-floating-label always-float">验证方式</label>
              </div>
              <div class="md-field">
                <input v-model="refreshToken" class="md-input" type="text" placeholder=" " required autocomplete="one-time-code" />
                <label class="md-floating-label">验证码</label>
              </div>
              <button v-if="refreshProvider === 1" class="btn btn-text" type="button" :disabled="refreshEmailSending" @click="sendRefreshEmailCode">
                {{ refreshEmailSending ? '发送中...' : (refreshEmailSent ? '重新发送邮箱验证码' : '发送邮箱验证码') }}
              </button>
              <label class="remember-row">
                <input v-model="refreshRemember" type="checkbox" />
                <span>记住此设备</span>
              </label>
            </template>
          </div>
          <div class="dialog-actions">
            <button class="btn btn-text btn-dialog" type="button" @click="closeRefreshDialog">取消</button>
            <button class="btn btn-primary btn-dialog" type="submit" :disabled="refreshSubmitting || !refreshPassword || (!!refreshChallenge && !refreshToken)">
              {{ refreshSubmitting ? '同步中...' : (refreshChallenge ? '完成验证' : '重新登录并同步') }}
            </button>
          </div>
        </form>
      </div>
    </Teleport>

    <Teleport to="body">
      <div v-if="signDialogVisible" class="dialog-overlay" @click.self="denySign">
        <div class="dialog-card">
          <div class="dialog-header">
            <svg class="dialog-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
              <path d="M12 22s8-4 8-10V5l-8-3-8 3v7c0 6 8 10 8 10z"/>
            </svg>
            <h3 class="dialog-title">签名请求</h3>
          </div>

          <div class="dialog-body" v-if="signRequest">
            <div class="dialog-row">
              <span class="dialog-label">密钥名称</span>
              <span class="dialog-value">{{ signRequest.keyName }}</span>
            </div>
            <div class="dialog-row">
              <span class="dialog-label">指纹</span>
              <span class="dialog-value mono">{{ signRequest.fingerprint }}</span>
            </div>
            <div class="dialog-row" v-if="signRequest.namespace">
              <span class="dialog-label">用途</span>
              <span class="dialog-value">{{ signRequest.namespace }}</span>
            </div>
            <div class="dialog-row">
              <span class="dialog-label">类型</span>
              <span class="dialog-value">{{ signRequest.sigType }}</span>
            </div>
          </div>

          <div class="dialog-actions">
            <button class="btn btn-text btn-dialog" @click="denySign">拒绝</button>
            <button class="btn btn-primary btn-dialog" @click="approveSign">允许</button>
          </div>
        </div>
      </div>
    </Teleport>
  </div>
</template>

<style scoped>
.main-view {
  display: flex;
  flex-direction: column;
  height: 100%;
  padding: 16px;
  gap: 12px;
  background: var(--md-surface);
}

/* 状态栏 - Material Design Card */
.status-card {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 14px 16px;
  background: var(--md-surface-container);
  border-radius: 12px;
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 1px 3px rgba(0,0,0,0.06);
}

.status-left {
  display: flex;
  align-items: center;
  gap: 10px;
}

.status-right {
  display: flex;
  align-items: center;
  gap: 8px;
}

.refresh-btn {
  width: 32px;
  height: 32px;
}

.refresh-btn .spinning {
  animation: spin 0.8s linear infinite;
}

.cache-meta {
  margin-top: -4px;
  padding: 0 4px;
  color: var(--md-on-surface-variant);
  font-size: 12px;
}

.status-icon {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
}
.status-icon.success {
  color: var(--md-tertiary);
}
.status-icon.warning {
  color: var(--warning);
}

.key-count {
  font-size: 13px;
  color: var(--md-on-surface-variant);
  font-weight: 500;
}

/* 错误 Banner */
.error-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 16px;
  background: var(--md-error-container);
  border-radius: 12px;
  color: var(--md-on-error-container);
  font-size: 14px;
  line-height: 1.4;
  word-break: break-word;
  box-shadow: 0 1px 2px rgba(0,0,0,0.1);
}

.success-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 16px;
  background: rgba(52, 168, 83, 0.14);
  border-radius: 12px;
  color: #137333;
  font-size: 14px;
  line-height: 1.4;
  word-break: break-word;
  box-shadow: 0 1px 2px rgba(0, 0, 0, 0.1);
}

.banner-icon {
  width: 20px;
  height: 20px;
  flex-shrink: 0;
  margin-top: 1px;
}

.banner-text {
  flex: 1;
}

/* 锁定区域 */
.locked-section {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 36px 24px 24px;
  gap: 12px;
}

.locked-icon {
  width: 56px;
  height: 56px;
  color: var(--warning);
  padding: 8px;
  background: rgba(232, 160, 0, 0.12);
  border-radius: 16px;
}

.locked-title {
  font-size: 20px;
  font-weight: 400;
  color: var(--md-on-surface);
  letter-spacing: 0;
}

.locked-desc {
  font-size: 14px;
  color: var(--md-on-surface-variant);
  text-align: center;
  max-width: 280px;
  line-height: 1.5;
}

.unlock-form {
  width: 100%;
  max-width: 320px;
  display: flex;
  flex-direction: column;
  gap: 20px;
  margin-top: 12px;
}

/* Material Design 填充输入框 */
.md-field {
  position: relative;
}

.md-input {
  width: 100%;
  padding: 20px 12px 6px;
  background: var(--md-surface-container-high);
  border: none;
  border-bottom: 2px solid var(--md-on-surface-variant);
  border-radius: 4px 4px 0 0;
  color: var(--md-on-surface);
  font-size: 16px;
  outline: none;
  transition: border-color 0.2s cubic-bezier(0.2, 0, 0, 1), background 0.2s;
  caret-color: var(--md-primary);
  font-family: inherit;
}

.md-input:focus {
  border-bottom-color: var(--md-primary);
  background: var(--md-surface-container);
}

/* 浮动标签 */
.md-floating-label {
  position: absolute;
  left: 12px;
  top: 50%;
  transform: translateY(-50%);
  font-size: 16px;
  color: var(--md-on-surface-variant);
  pointer-events: none;
  transition: all 0.2s cubic-bezier(0.2, 0, 0, 1);
  background: transparent;
  padding: 0 4px;
}

.md-input:focus + .md-floating-label,
.md-input:not(:placeholder-shown) + .md-floating-label {
  top: 8px;
  transform: translateY(0);
  font-size: 12px;
}

.md-input:focus + .md-floating-label {
  color: var(--md-primary);
}

.md-input:not(:focus):not(:placeholder-shown) + .md-floating-label {
  color: var(--md-on-surface-variant);
}

.unlock-btn {
  width: 100%;
  height: 44px;
  font-weight: 500;
  border-radius: 22px;
  letter-spacing: 0.5px;
}

/* 锁定状态下的登出按钮 */
.locked-actions {
  margin-top: 16px;
}

.locked-actions .logout-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 20px;
  font-size: 14px;
}

/* 信息卡片 - Material Design Card */
.info-card {
  padding: 14px 16px;
  background: var(--md-surface-container);
  border-radius: 12px;
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 1px 3px rgba(0,0,0,0.06);
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 6px;
}

.info-label {
  font-size: 12px;
  color: var(--md-on-surface-variant);
  font-weight: 500;
  letter-spacing: 0.5px;
}

/* Material Design 图标按钮 */
.icon-btn {
  background: none;
  border: none;
  cursor: pointer;
  padding: 6px;
  border-radius: 50%;
  transition: background 0.2s;
  display: inline-flex;
  align-items: center;
  justify-content: center;
}

.icon-btn:hover {
  background: rgba(26, 115, 232, 0.08);
}

.icon-svg {
  width: 18px;
  height: 18px;
  color: var(--md-on-surface-variant);
}

.icon-btn:hover .icon-svg {
  color: var(--md-primary);
}

.info-value {
  display: block;
  font-size: 13px;
  color: var(--md-primary);
  font-family: 'Roboto Mono', 'SFMono-Regular', 'Cascadia Code', 'Menlo', monospace;
  word-break: break-all;
  line-height: 1.4;
}

/* 密钥列表 */
.keys-section {
  flex: 1;
  overflow-y: auto;
  min-height: 0;
  width: 100%;
  max-width: 900px;
  margin: 0 auto;
  padding-bottom: 8px;
}

.section-title {
  font-size: 12px;
  font-weight: 500;
  color: var(--md-on-surface-variant);
  text-transform: uppercase;
  letter-spacing: 1px;
  margin-bottom: 10px;
}

.keys-list {
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--md-surface-container);
  border: 1px solid var(--md-outline-variant);
  border-radius: 8px;
}

.key-item {
  display: grid;
  grid-template-columns: 40px minmax(0, 1fr) 40px;
  align-items: center;
  gap: 12px;
  min-height: 64px;
  padding: 10px 12px;
  background: var(--md-surface-container);
  border-bottom: 1px solid var(--md-outline-variant);
  cursor: pointer;
  transition: background 0.15s ease, border-color 0.15s ease;
}

.key-item:last-child {
  border-bottom: none;
}

.key-item:hover,
.key-item.active {
  background: var(--md-surface-container-high);
}

.key-icon-box {
  display: flex;
  align-items: center;
  justify-content: center;
  width: 40px;
  height: 40px;
  background: var(--md-surface-container-low);
  border: 1px solid var(--md-outline-variant);
  border-radius: 6px;
  color: var(--md-primary);
}

.key-icon {
  width: 20px;
  height: 20px;
}

.key-info {
  display: flex;
  flex-direction: column;
  gap: 3px;
  min-width: 0;
}

.key-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
  min-width: 0;
}

.favorite-icon {
  width: 13px;
  height: 13px;
  color: var(--warning);
  flex-shrink: 0;
}

.key-name {
  font-size: 14px;
  color: var(--md-on-surface);
  font-weight: 500;
  line-height: 1.35;
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.key-fp {
  display: block;
  min-width: 0;
  overflow: hidden;
  color: var(--md-on-surface-variant);
  font-family: 'Roboto Mono', 'SFMono-Regular', 'Cascadia Code', 'Menlo', monospace;
  font-size: 12px;
  line-height: 1.4;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.key-item-actions {
  display: flex;
  align-items: center;
  justify-content: center;
}

.key-menu-trigger {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  width: 32px;
  height: 32px;
  color: var(--md-on-surface-variant);
  background: transparent;
  border: 1px solid transparent;
  border-radius: 6px;
  cursor: pointer;
  transition: background 0.12s ease, border-color 0.12s ease, color 0.12s ease;
}

.key-menu-trigger:hover,
.key-item.active .key-menu-trigger {
  color: var(--md-primary);
  background: rgba(26, 115, 232, 0.08);
  border-color: var(--md-outline-variant);
}

.menu-trigger-icon {
  width: 18px;
  height: 18px;
}

.keys-empty {
  width: 100%;
  max-width: 900px;
  margin: 0 auto;
  padding: 32px 16px;
  text-align: center;
  color: var(--md-on-surface-variant);
  font-size: 14px;
}

.btn-icon {
  width: 18px;
  height: 18px;
}

.key-actions-menu {
  position: fixed;
  z-index: 1100;
  width: 176px;
  padding: 6px;
  background: var(--md-surface);
  border: 1px solid var(--md-outline-variant);
  border-radius: 8px;
  box-shadow: 0 8px 24px rgba(0, 0, 0, 0.18), 0 2px 6px rgba(0, 0, 0, 0.12);
}

.menu-item {
  display: flex;
  align-items: center;
  gap: 10px;
  width: 100%;
  height: 38px;
  padding: 0 10px;
  color: var(--md-on-surface);
  background: transparent;
  border: none;
  border-radius: 6px;
  font: inherit;
  font-size: 13px;
  text-align: left;
  cursor: pointer;
  transition: background 0.12s ease, color 0.12s ease;
}

.menu-item:hover {
  background: var(--md-surface-container);
}

.menu-item.danger {
  color: #fca5a5;
}

.menu-item.danger:hover {
  background: rgba(127, 29, 29, 0.35);
  color: #fecaca;
}

.menu-item-icon {
  width: 17px;
  height: 17px;
  color: var(--md-on-surface-variant);
  flex-shrink: 0;
}

.menu-item:hover .menu-item-icon {
  color: var(--md-primary);
}

/* 签名确认对话框 - Material Design Dialog */
.dialog-overlay {
  position: fixed;
  inset: 0;
  background: rgba(0, 0, 0, 0.4);
  display: flex;
  align-items: center;
  justify-content: center;
  z-index: 1000;
  backdrop-filter: blur(4px);
  animation: fadeIn 0.2s;
}

@keyframes fadeIn {
  from { opacity: 0; }
  to { opacity: 1; }
}

.dialog-card {
  width: 90%;
  max-width: 380px;
  background: var(--md-surface);
  border-radius: 28px;
  padding: 24px;
  box-shadow: 0 8px 40px rgba(0, 0, 0, 0.25), 0 2px 8px rgba(0, 0, 0, 0.1);
  animation: slideUp 0.3s cubic-bezier(0.2, 0, 0, 1);
}

@keyframes slideUp {
  from { transform: translateY(16px); opacity: 0; }
  to { transform: translateY(0); opacity: 1; }
}

.dialog-header {
  display: flex;
  align-items: center;
  gap: 14px;
  margin-bottom: 20px;
}

.dialog-icon {
  width: 28px;
  height: 28px;
  color: var(--warning);
  padding: 4px;
  background: rgba(232, 160, 0, 0.12);
  border-radius: 8px;
}

.dialog-title {
  font-size: 20px;
  font-weight: 400;
  color: var(--md-on-surface);
}

.dialog-body {
  display: flex;
  flex-direction: column;
  gap: 12px;
  margin-bottom: 24px;
  padding: 0 4px;
}

.dialog-row {
  display: flex;
  flex-direction: column;
  gap: 2px;
}

.dialog-label {
  font-size: 11px;
  color: var(--md-on-surface-variant);
  text-transform: uppercase;
  letter-spacing: 0.5px;
  font-weight: 500;
}

.dialog-value {
  font-size: 14px;
  color: var(--md-on-surface);
  line-height: 1.4;
}

.dialog-value.mono {
  font-family: 'Roboto Mono', 'SFMono-Regular', 'Cascadia Code', 'Menlo', monospace;
  font-size: 12px;
  word-break: break-all;
}

.dialog-actions {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

/* Material Design Text Button */
.btn-text {
  background: transparent;
  color: var(--md-primary);
  border: none;
  border-radius: 20px;
}

.btn-text:hover {
  background: rgba(26, 115, 232, 0.08);
}

.btn-dialog {
  min-width: 80px;
  height: 40px;
  font-size: 14px;
  font-weight: 500;
  letter-spacing: 0.1px;
}

.btn-spinner {
  display: inline-block;
  width: 16px;
  height: 16px;
  border: 2.5px solid rgba(255,255,255,0.3);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.8s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>
