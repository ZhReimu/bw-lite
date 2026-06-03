<script lang="ts" setup>
import { ref, computed } from 'vue'
import {
  GetState,
  LockVault,
  UnlockVault,
  SetRemember,
  Logout,
  QuitApp,
} from '../../wailsjs/go/main/App'

const props = defineProps<{
  state: any
  error?: string
}>()

const emit = defineEmits<{
  'update:state': [state: any]
  'update:error': [msg: string]
}>()

const localError = ref('')
const unlocking = ref(false)
const copiedField = ref('')  // 'pubkey-<fp>' | 'privkey-<fp>' | 'fingerprint-<fp>'
const copiedTimer = ref<any>(null)

const statusText = computed(() => {
  if (!props.state?.loggedIn) return '未登录'
  if (props.state?.locked) return '已锁定'
  return '运行中'
})

const statusBadge = computed(() => {
  if (props.state?.locked) return 'badge-warning'
  return 'badge-success'
})

const statusIcon = computed(() => {
  if (props.state?.locked) return '🔒'
  return '🟢'
})

async function refresh() {
  try {
    const s = await GetState()
    emit('update:state', s)
  } catch (e: any) {
    localError.value = e.message
  }
}

async function lock() {
  try {
    const s = await LockVault()
    emit('update:state', s)
    localError.value = ''
  } catch (e: any) {
    localError.value = e.message
  }
}

async function unlock() {
  unlocking.value = true
  try {
    const s = await UnlockVault()
    emit('update:state', s)
    localError.value = ''
  } catch (e: any) {
    localError.value = e.message
  } finally {
    unlocking.value = false
  }
}

async function toggleRemember() {
  try {
    const s = await SetRemember(!props.state?.remember)
    emit('update:state', s)
  } catch (e: any) {
    localError.value = e.message
  }
}

async function handleLogout() {
  try {
    const s = await Logout()
    emit('update:state', s)
    localError.value = ''
  } catch (e: any) {
    localError.value = e.message
  }
}

async function quit() {
  try {
    await QuitApp()
  } catch (e: any) {
    localError.value = e.message
  }
}

function copySocketPath() {
  if (props.state?.socketPath) {
    navigator.clipboard.writeText(`export SSH_AUTH_SOCK=${props.state.socketPath}`)
    flashCopy('socket')
  }
}

function copyToClipboard(text: string, fieldId: string) {
  if (!text) return
  navigator.clipboard.writeText(text)
  flashCopy(fieldId)
}

function flashCopy(fieldId: string) {
  copiedField.value = fieldId
  if (copiedTimer.value) clearTimeout(copiedTimer.value)
  copiedTimer.value = setTimeout(() => {
    copiedField.value = ''
  }, 1500)
}

function isCopied(fieldId: string): boolean {
  return copiedField.value === fieldId
}

const displayError = computed(() => props.error || localError.value)
</script>

<template>
  <div class="main-view">
    <!-- 顶部状态栏 -->
    <div class="status-bar">
      <div class="status-left">
        <span class="status-icon">{{ statusIcon }}</span>
        <span class="badge" :class="statusBadge">{{ statusText }}</span>
      </div>
      <div class="status-right">
        <span class="key-count">{{ state?.keyCount || 0 }} 个密钥</span>
      </div>
    </div>

    <!-- 错误提示 -->
    <div v-if="displayError" class="error-alert">
      <span>⚠</span>
      <span>{{ displayError }}</span>
    </div>

    <!-- 锁定状态 -->
    <div v-if="state?.locked" class="locked-section">
      <div class="locked-icon">🔐</div>
      <h2 class="locked-title">密码库已锁定</h2>
      <p class="locked-desc">私钥已清空，公钥保留。解锁后将重新加载私钥。</p>
      <button class="btn btn-primary" @click="unlock" :disabled="unlocking">
        <span v-if="unlocking" class="btn-spinner"></span>
        {{ unlocking ? '解锁中...' : '🔓 解锁密码库' }}
      </button>
    </div>

    <!-- 正常运行 -->
    <template v-else>
      <!-- Socket 信息 -->
      <div class="info-card" v-if="state?.socketPath">
        <div class="info-row">
          <span class="info-label">Socket 路径</span>
          <button class="copy-btn" @click="copySocketPath" title="复制 export 命令">
            <span v-if="isCopied('socket')" class="copy-check">✓</span>
            <span v-else>📋</span>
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
            class="key-card"
          >
            <!-- 密钥头部：名称 + 收藏 -->
            <div class="key-header">
              <div class="key-name-row">
                <span class="key-favorite" v-if="key.favorite">⭐</span>
                <span class="key-name">{{ key.name }}</span>
              </div>
            </div>

            <!-- 指纹 -->
            <div class="key-field">
              <div class="key-field-row">
                <span class="key-field-label">指纹</span>
                <button class="copy-btn-sm" @click="copyToClipboard(key.fingerprint, `fp-${key.fingerprint}`)" title="复制指纹">
                  <span v-if="isCopied(`fp-${key.fingerprint}`)" class="copy-check">✓</span>
                  <span v-else>复制</span>
                </button>
              </div>
              <code class="key-field-value fingerprint">{{ key.fingerprint }}</code>
            </div>

            <!-- 公钥 -->
            <div class="key-field" v-if="key.publicKey">
              <div class="key-field-row">
                <span class="key-field-label">公钥</span>
                <button class="copy-btn-sm" @click="copyToClipboard(key.publicKey, `pub-${key.fingerprint}`)" title="复制公钥">
                  <span v-if="isCopied(`pub-${key.fingerprint}`)" class="copy-check">✓</span>
                  <span v-else>复制</span>
                </button>
              </div>
              <code class="key-field-value public-key">{{ key.publicKey.length > 80 ? key.publicKey.substring(0, 80) + '...' : key.publicKey }}</code>
            </div>

            <!-- 私钥 -->
            <div class="key-field" v-if="key.privateKey">
              <div class="key-field-row">
                <span class="key-field-label">私钥</span>
                <button class="copy-btn-sm" @click="copyToClipboard(key.privateKey, `priv-${key.fingerprint}`)" title="复制私钥">
                  <span v-if="isCopied(`priv-${key.fingerprint}`)" class="copy-check">✓</span>
                  <span v-else>复制</span>
                </button>
              </div>
              <code class="key-field-value private-key">••••••••••••••••</code>
            </div>
          </div>
        </div>
        <div v-else class="keys-empty">
          没有加载到 SSH Key
        </div>
      </div>
    </template>

    <!-- 操作区 -->
    <div class="actions">
      <!-- 锁定/解锁 -->
      <button v-if="!state?.locked" class="btn btn-ghost action-btn" @click="lock">
        🔒 锁定密码库
      </button>
      <button v-else class="btn btn-primary action-btn" @click="unlock" :disabled="unlocking">
        🔓 解锁密码库
      </button>

      <!-- 记住授权 -->
      <div class="remember-row">
        <label class="remember-label">
          <input
            type="checkbox"
            :checked="state?.remember"
            @change="toggleRemember"
            class="remember-checkbox"
          />
          <span>记住授权（允许过一次后自动签名）</span>
        </label>
      </div>

      <!-- 其他操作 -->
      <div class="action-row">
        <button class="btn btn-ghost btn-sm" @click="handleLogout">
          登出
        </button>
        <button class="btn btn-ghost btn-sm" @click="refresh">
          刷新
        </button>
        <button class="btn btn-danger btn-sm" @click="quit">
          退出
        </button>
      </div>
    </div>
  </div>
</template>

<style scoped>
.main-view {
  display: flex;
  flex-direction: column;
  height: 100%;
  padding: 16px;
  gap: 12px;
}

/* 状态栏 */
.status-bar {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding: 10px 14px;
  background: var(--bg-secondary);
  border-radius: 8px;
  border: 1px solid var(--border);
  box-shadow: 0 1px 2px var(--shadow);
}

.status-left {
  display: flex;
  align-items: center;
  gap: 8px;
}

.status-icon {
  font-size: 16px;
}

.key-count {
  font-size: 12px;
  color: var(--text-dim);
}

/* 错误提示 */
.error-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  background: rgba(210, 15, 57, 0.07);
  border: 1px solid rgba(210, 15, 57, 0.18);
  border-radius: 6px;
  color: var(--danger);
  font-size: 13px;
  line-height: 1.4;
}

/* 锁定区域 */
.locked-section {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  padding: 40px 24px;
  gap: 12px;
}

.locked-icon {
  font-size: 48px;
}

.locked-title {
  font-size: 18px;
  font-weight: 600;
  color: var(--text-primary);
}

.locked-desc {
  font-size: 13px;
  color: var(--text-dim);
  text-align: center;
  max-width: 280px;
}

/* 信息卡片 */
.info-card {
  padding: 10px 14px;
  background: var(--bg-secondary);
  border-radius: 8px;
  border: 1px solid var(--border);
  box-shadow: 0 1px 2px var(--shadow);
}

.info-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 4px;
}

.info-label {
  font-size: 12px;
  color: var(--text-dim);
  font-weight: 500;
}

.copy-btn {
  background: none;
  border: none;
  cursor: pointer;
  font-size: 14px;
  padding: 2px;
  opacity: 0.6;
  transition: opacity 0.2s;
}
.copy-btn:hover {
  opacity: 1;
}

.copy-check {
  color: var(--success);
  font-weight: 700;
  font-size: 13px;
}

.info-value {
  display: block;
  font-size: 12px;
  color: var(--accent);
  font-family: 'SFMono-Regular', 'Cascadia Code', 'Menlo', monospace;
  word-break: break-all;
  user-select: all;
}

/* 密钥列表 */
.keys-section {
  flex: 1;
  overflow-y: auto;
  min-height: 0;
}

.section-title {
  font-size: 12px;
  font-weight: 600;
  color: var(--text-secondary);
  text-transform: uppercase;
  letter-spacing: 0.5px;
  margin-bottom: 8px;
}

.keys-list {
  display: flex;
  flex-direction: column;
  gap: 8px;
}

/* 密钥卡片 */
.key-card {
  background: var(--bg-secondary);
  border-radius: 8px;
  border: 1px solid var(--border);
  padding: 10px 12px;
  transition: all 0.15s;
}
.key-card:hover {
  border-color: var(--accent);
  box-shadow: 0 1px 3px var(--shadow);
}

.key-header {
  margin-bottom: 8px;
}

.key-name-row {
  display: flex;
  align-items: center;
  gap: 6px;
}

.key-favorite {
  font-size: 12px;
  flex-shrink: 0;
}

.key-name {
  font-size: 13px;
  font-weight: 600;
  color: var(--text-primary);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

/* 密钥字段 */
.key-field {
  margin-top: 6px;
}

.key-field-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 2px;
}

.key-field-label {
  font-size: 11px;
  font-weight: 500;
  color: var(--text-dim);
  text-transform: uppercase;
  letter-spacing: 0.3px;
}

.copy-btn-sm {
  background: none;
  border: 1px solid var(--border);
  border-radius: 4px;
  cursor: pointer;
  font-size: 11px;
  padding: 1px 6px;
  color: var(--text-secondary);
  transition: all 0.15s;
  line-height: 1.4;
}
.copy-btn-sm:hover {
  border-color: var(--accent);
  color: var(--accent);
  background: rgba(30, 102, 245, 0.06);
}

.key-field-value {
  display: block;
  font-size: 11px;
  color: var(--text-secondary);
  font-family: 'SFMono-Regular', 'Cascadia Code', 'Menlo', monospace;
  word-break: break-all;
  line-height: 1.4;
  padding: 2px 0;
}

.key-field-value.fingerprint {
  color: var(--accent);
}

.key-field-value.public-key {
  color: var(--text-dim);
}

.key-field-value.private-key {
  color: var(--text-dim);
  letter-spacing: 1px;
}

.keys-empty {
  padding: 20px;
  text-align: center;
  color: var(--text-dim);
  font-size: 13px;
}

/* 操作区 */
.actions {
  display: flex;
  flex-direction: column;
  gap: 10px;
  padding-top: 8px;
  border-top: 1px solid var(--border);
}

.action-btn {
  width: 100%;
  height: 36px;
}

.remember-row {
  display: flex;
  align-items: center;
}

.remember-label {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  color: var(--text-secondary);
  cursor: pointer;
  user-select: none;
}

.remember-checkbox {
  accent-color: var(--accent);
  width: 15px;
  height: 15px;
}

.action-row {
  display: flex;
  gap: 8px;
  justify-content: flex-end;
}

.btn-spinner {
  display: inline-block;
  width: 14px;
  height: 14px;
  border: 2px solid rgba(255,255,255,0.3);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.6s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>
