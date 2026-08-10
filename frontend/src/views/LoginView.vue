<script lang="ts" setup>
import { ref, onMounted, watch } from 'vue'
import { App } from '../../bindings/bw-lite/internal/app/index.js'

const props = defineProps<{
  savedServerURL?: string
  savedEmail?: string
  error?: string
  edgeImporting?: boolean
  loggingOut?: boolean
  twoFactor?: {
    providers: Array<{ id: number; name: string; supportsCode: boolean }>
    selectedProvider?: number
  } | null
}>()

const emit = defineEmits<{
  login: [req: { serverURL: string; email: string; password: string }]
  importEdge: [req: { serverURL: string; email: string; password: string }]
  twoFactor: [req: { provider: number; token: string; remember: boolean }]
  logout: []
}>()

const serverURL = ref('')
const email = ref('')
const password = ref('')
const submitting = ref(false)
const showPassword = ref(false)
const twoFactorToken = ref('')
const twoFactorSubmitting = ref(false)
const rememberTwoFactor = ref(true)
const selectedTwoFactorProvider = ref<number | null>(null)
const emailCodeSending = ref(false)
const emailCodeSent = ref(false)
const twoFactorLocalError = ref('')

// 判断是否为输入主密码状态（服务器和邮箱都有保存值）
const hasSavedSession = ref(false)

onMounted(() => {
  serverURL.value = props.savedServerURL || ''
  email.value = props.savedEmail || ''
  hasSavedSession.value = !!(serverURL.value && email.value)
  // 如果服务器和邮箱都有值，自动聚焦密码框
  if (hasSavedSession.value) {
    setTimeout(() => {
      document.getElementById('password')?.focus()
    }, 100)
  }
})

watch(() => [props.savedServerURL, props.savedEmail], ([savedServerURL, savedEmail]) => {
  serverURL.value = savedServerURL || ''
  email.value = savedEmail || ''
  hasSavedSession.value = !!(serverURL.value && email.value)
  if (!hasSavedSession.value) {
    password.value = ''
  }
})

watch(() => props.twoFactor, (challenge) => {
  twoFactorToken.value = ''
  twoFactorLocalError.value = ''
  emailCodeSent.value = false
  emailCodeSending.value = false
  const providers = challenge?.providers || []
  const defaultProvider = providers.find((provider) => provider.id === challenge?.selectedProvider)
    || providers.find((provider) => provider.supportsCode)
    || providers[0]
  selectedTwoFactorProvider.value = defaultProvider?.id ?? null
  setTimeout(() => {
    document.getElementById('two-factor-token')?.focus()
  }, 100)
  if (defaultProvider?.id === 1) {
    sendEmailCode()
  }
})

watch(selectedTwoFactorProvider, (providerID, oldProviderID) => {
  twoFactorToken.value = ''
  twoFactorLocalError.value = ''
  if (providerID !== oldProviderID && providerID === 1 && !emailCodeSent.value && !emailCodeSending.value) {
    sendEmailCode()
  }
})

function getSelectedProvider() {
  const providers = props.twoFactor?.providers || []
  if (selectedTwoFactorProvider.value != null) {
    return providers.find((provider) => provider.id === selectedTwoFactorProvider.value)
  }
  if (props.twoFactor?.selectedProvider != null) {
    return providers.find((provider) => provider.id === props.twoFactor?.selectedProvider)
  }
  return providers.find((provider) => provider.supportsCode) || providers[0]
}

async function sendEmailCode() {
  if (!serverURL.value || !email.value || !password.value) return
  emailCodeSending.value = true
  twoFactorLocalError.value = ''
  try {
    await App.SendTwoFactorEmail({
      serverURL: serverURL.value,
      email: email.value,
      password: password.value,
    })
    emailCodeSent.value = true
  } catch (e: any) {
    twoFactorLocalError.value = e.message || '发送邮箱验证码失败'
  } finally {
    emailCodeSending.value = false
  }
}

async function submit() {
  if (!serverURL.value || !email.value || !password.value) return
  submitting.value = true
  emit('login', {
    serverURL: serverURL.value,
    email: email.value,
    password: password.value,
  })
  // 父组件处理完登录后会更新状态，这里延迟重置 submitting
  setTimeout(() => { submitting.value = false }, 2000)
}

async function importEdge() {
  if (!serverURL.value || !email.value || !password.value) return
  emit('importEdge', {
    serverURL: serverURL.value,
    email: email.value,
    password: password.value,
  })
}

async function submitTwoFactor() {
  const provider = getSelectedProvider()
  if (!provider || !provider.supportsCode || !twoFactorToken.value) return
  selectedTwoFactorProvider.value = provider.id
  twoFactorSubmitting.value = true
  emit('twoFactor', {
    provider: provider.id,
    token: twoFactorToken.value,
    remember: rememberTwoFactor.value,
  })
  setTimeout(() => { twoFactorSubmitting.value = false }, 2000)
}

function handleLogout() {
  emit('logout')
}
</script>

<template>
  <div class="login-view">
    <div class="login-card">
      <!-- Logo 和标题 -->
      <div class="login-header">
        <div class="logo">
          <svg width="48" height="48" viewBox="0 0 64 64" fill="none">
            <!-- 盾牌 -->
            <path d="M32 4L8 16v16c0 14.4 10.24 27.84 24 32 13.76-4.16 24-17.6 24-32V16L32 4z"
                  fill="#d3e3fd" opacity="0.9"/>
            <path d="M32 4L8 16v16c0 14.4 10.24 27.84 24 32 13.76-4.16 24-17.6 24-32V16L32 4z"
                  fill="url(#shield-gradient)" opacity="0.6"/>
            <!-- 钥匙 -->
            <circle cx="28" cy="26" r="7" stroke="#1a73e8" stroke-width="2.5" fill="none"/>
            <line x1="28" y1="33" x2="28" y2="48" stroke="#1a73e8" stroke-width="2.5"/>
            <line x1="28" y1="40" x2="36" y2="40" stroke="#1a73e8" stroke-width="2.5"/>
            <line x1="28" y1="45" x2="34" y2="45" stroke="#1a73e8" stroke-width="2.5"/>
            <defs>
              <linearGradient id="shield-gradient" x1="8" y1="4" x2="56" y2="52">
                <stop offset="0%" stop-color="white" stop-opacity="0.3"/>
                <stop offset="100%" stop-color="white" stop-opacity="0"/>
              </linearGradient>
            </defs>
          </svg>
        </div>
        <h1 class="login-title">bw-lite</h1>
        <p class="login-subtitle">轻量级 Bitwarden SSH Agent</p>
      </div>

      <!-- 错误提示 - Material Design Banner -->
      <div v-if="error" class="error-banner">
        <svg class="banner-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
        <span class="banner-text">{{ error }}</span>
      </div>

      <div v-if="twoFactorLocalError" class="error-banner">
        <svg class="banner-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
        <span class="banner-text">{{ twoFactorLocalError }}</span>
      </div>

      <!-- 登录表单 -->
      <form v-if="!twoFactor" class="login-form" @submit.prevent="submit">
        <!-- 服务器地址 - Material Design 填充输入框 -->
        <div class="md-field">
          <input
            id="server"
            v-model="serverURL"
            class="md-input"
            type="url"
            placeholder=" "
            required
            autocomplete="url"
            :readonly="hasSavedSession"
          />
          <label class="md-floating-label" for="server">服务器地址</label>
        </div>

        <!-- 邮箱 -->
        <div class="md-field">
          <input
            id="email"
            v-model="email"
            class="md-input"
            type="email"
            placeholder=" "
            required
            autocomplete="email"
            :readonly="hasSavedSession"
          />
          <label class="md-floating-label" for="email">邮箱</label>
        </div>

        <!-- 主密码 -->
        <div class="md-field">
          <div class="md-input-wrap">
            <input
              id="password"
              v-model="password"
              class="md-input"
              :type="showPassword ? 'text' : 'password'"
              placeholder=" "
              required
              autocomplete="current-password"
            />
            <label class="md-floating-label" for="password">主密码</label>
            <button
              type="button"
              class="password-toggle"
              @click="showPassword = !showPassword"
              tabindex="-1"
            >
              <!-- Eye open -->
              <svg v-if="!showPassword" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="toggle-icon">
                <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
                <circle cx="12" cy="12" r="3"/>
              </svg>
              <!-- Eye off -->
              <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="toggle-icon">
                <path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/>
                <line x1="1" y1="1" x2="23" y2="23"/>
              </svg>
            </button>
          </div>
        </div>

        <button
          type="submit"
          class="btn btn-primary login-btn"
          :disabled="submitting || !serverURL || !email || !password"
        >
          <span v-if="submitting" class="btn-spinner"></span>
          {{ submitting ? '登录中...' : '登录' }}
        </button>

        <div class="edge-import-requirement">
          <strong>从 Edge 导入前必须填写登录主密码</strong>
          <span>请输入该 Bitwarden/Vaultwarden 账号的登录主密码，不是 Edge PIN、Windows Hello、验证码或系统密码。</span>
        </div>

        <button
          type="button"
          class="btn btn-ghost edge-import-btn"
          :disabled="edgeImporting || submitting || !serverURL || !email || !password"
          @click.prevent="importEdge"
        >
          <span v-if="edgeImporting" class="btn-spinner"></span>
          {{ edgeImporting ? '正在使用主密码解锁并导入...' : '使用主密码从 Edge 缓存导入' }}
        </button>
        <p class="edge-import-help">
          {{ edgeImporting ? '主密码派生可能需要几秒钟，请稍候' : '只读访问 data/edge-bitwarden-cache，仅支持 Bitwarden Edge 2026.7.0 快照' }}
        </p>
      </form>

      <!-- 二步验证表单 -->
      <form v-else class="login-form" @submit.prevent="submitTwoFactor">
        <div class="two-factor-info">
          <div class="two-factor-title">二步验证</div>
          <div class="two-factor-desc">输入 Vaultwarden 要求的验证码以完成登录。</div>
        </div>

        <div v-if="twoFactor.providers.length > 1" class="md-field select-field">
          <select
            v-model.number="selectedTwoFactorProvider"
            class="md-input md-select"
            required
          >
            <option
              v-for="provider in twoFactor.providers"
              :key="provider.id"
              :value="provider.id"
              :disabled="!provider.supportsCode"
            >
              {{ provider.name }}{{ provider.supportsCode ? '' : '（暂不支持）' }}
            </option>
          </select>
          <label class="md-floating-label always-float">验证方式</label>
        </div>

        <div v-else-if="twoFactor.providers.length === 1" class="provider-chip">
          {{ twoFactor.providers[0].name }}
        </div>

        <div v-if="getSelectedProvider()?.supportsCode" class="md-field">
          <input
            id="two-factor-token"
            v-model="twoFactorToken"
            class="md-input"
            type="text"
            inputmode="numeric"
            placeholder=" "
            required
            autocomplete="one-time-code"
            autofocus
          />
          <label class="md-floating-label" for="two-factor-token">验证码</label>
        </div>

        <div v-if="getSelectedProvider()?.id === 1" class="email-code-row">
          <span>{{ emailCodeSent ? '验证码已发送到邮箱' : '需要先发送邮箱验证码' }}</span>
          <button
            type="button"
            class="btn btn-text resend-btn"
            :disabled="emailCodeSending"
            @click="sendEmailCode"
          >
            {{ emailCodeSending ? '发送中...' : (emailCodeSent ? '重新发送' : '发送验证码') }}
          </button>
        </div>

        <div v-if="getSelectedProvider() && !getSelectedProvider()?.supportsCode" class="unsupported-provider">
          当前验证方式需要外部交互，暂不支持在此界面完成。请切换到 TOTP、邮箱验证码或 YubiKey OTP。
        </div>

        <label class="remember-row">
          <input v-model="rememberTwoFactor" type="checkbox" />
          <span>记住此设备，下次登录复用 2FA 令牌</span>
        </label>

        <button
          type="submit"
          class="btn btn-primary login-btn"
          :disabled="twoFactorSubmitting || !getSelectedProvider()?.supportsCode || !twoFactorToken"
        >
          <span v-if="twoFactorSubmitting" class="btn-spinner"></span>
          {{ twoFactorSubmitting ? '验证中...' : '完成登录' }}
        </button>
      </form>

      <!-- 输入主密码状态下显示登出按钮 -->
      <div v-if="hasSavedSession" class="login-actions">
        <button class="btn btn-ghost logout-btn" :disabled="loggingOut" @click="handleLogout">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="btn-icon">
            <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
            <polyline points="16 17 21 12 16 7"/>
            <line x1="21" y1="12" x2="9" y2="12"/>
          </svg>
          {{ loggingOut ? '登出中...' : '登出' }}
        </button>
      </div>

      <div class="login-footer">
        <p>密码不会保存到磁盘；Edge 导入仅读取 data/edge-bitwarden-cache</p>
      </div>
    </div>
  </div>
</template>

<style scoped>
.login-view {
  display: flex;
  align-items: center;
  justify-content: center;
  height: 100%;
  padding: 24px;
  background: var(--md-surface);
  overflow-y: auto;
}

.login-card {
  width: 100%;
  max-width: 360px;
}

.login-header {
  text-align: center;
  margin-bottom: 32px;
}

.logo {
  margin-bottom: 16px;
  display: flex;
  justify-content: center;
}

.login-title {
  font-size: 28px;
  font-weight: 400;
  color: var(--md-on-surface);
  letter-spacing: 0;
  line-height: 1.2;
}

.login-subtitle {
  font-size: 14px;
  color: var(--md-on-surface-variant);
  margin-top: 8px;
  font-weight: 400;
}

/* Material Design 错误 Banner */
.error-banner {
  display: flex;
  align-items: flex-start;
  gap: 12px;
  padding: 12px 16px;
  margin-bottom: 20px;
  background: var(--md-error-container);
  border-radius: 12px;
  color: var(--md-on-error-container);
  font-size: 14px;
  line-height: 1.4;
  word-break: break-word;
  box-shadow: 0 1px 2px rgba(0,0,0,0.1);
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

.login-form {
  display: flex;
  flex-direction: column;
  gap: 20px;
}

.two-factor-info {
  padding: 12px 14px;
  background: var(--md-surface-container);
  border-radius: 12px;
}

.two-factor-title {
  font-size: 15px;
  font-weight: 500;
  color: var(--md-on-surface);
  margin-bottom: 4px;
}

.two-factor-desc {
  font-size: 13px;
  color: var(--md-on-surface-variant);
  line-height: 1.4;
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
  transition: border-color 0.2s cubic-bezier(0.2, 0, 0, 1), background 0.2s, box-shadow 0.2s;
  caret-color: var(--md-primary);
  font-family: inherit;
}

.md-input:focus {
  border-bottom-color: var(--md-primary);
  border-bottom-width: 2px;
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
  color: var(--md-primary);
}

.md-input:focus + .md-floating-label {
  color: var(--md-primary);
}

.md-input:not(:focus):not(:placeholder-shown) + .md-floating-label {
  color: var(--md-on-surface-variant);
}

.select-field .md-input {
  padding-top: 20px;
  padding-bottom: 8px;
}

.md-select {
  appearance: none;
  cursor: pointer;
}

.always-float {
  top: 8px;
  transform: translateY(0);
  font-size: 12px;
}

.provider-chip {
  display: inline-flex;
  align-items: center;
  align-self: flex-start;
  min-height: 32px;
  padding: 6px 12px;
  border-radius: 16px;
  background: var(--md-secondary-container);
  color: var(--md-on-secondary-container);
  font-size: 13px;
  font-weight: 500;
}

.unsupported-provider {
  padding: 12px 14px;
  border-radius: 12px;
  background: var(--md-error-container);
  color: var(--md-on-error-container);
  font-size: 13px;
  line-height: 1.45;
}

.remember-row {
  display: flex;
  align-items: center;
  gap: 10px;
  color: var(--md-on-surface-variant);
  font-size: 13px;
  line-height: 1.4;
  cursor: pointer;
}

.remember-row input {
  width: 18px;
  height: 18px;
  accent-color: var(--md-primary);
  flex-shrink: 0;
}

.email-code-row {
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
  color: var(--md-on-surface-variant);
  font-size: 13px;
  line-height: 1.4;
}

.resend-btn {
  flex-shrink: 0;
  padding: 6px 10px;
  min-height: 32px;
}

/* 密码输入框包装 */
.md-input-wrap {
  position: relative;
}

.md-input-wrap .md-input {
  padding-right: 44px;
}

.md-input-wrap .md-floating-label {
  right: 44px;
  left: 12px;
  width: calc(100% - 56px);
  overflow: hidden;
  text-overflow: ellipsis;
  white-space: nowrap;
}

.password-toggle {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
  background: none;
  border: none;
  cursor: pointer;
  padding: 8px;
  line-height: 1;
  display: flex;
  align-items: center;
  border-radius: 50%;
  transition: background 0.2s;
}

.password-toggle:hover {
  background: rgba(26, 115, 232, 0.08);
}

.toggle-icon {
  width: 20px;
  height: 20px;
  color: var(--md-on-surface-variant);
}

.password-toggle:hover .toggle-icon {
  color: var(--md-primary);
}

/* 只读输入框 */
.md-input[readonly] {
  opacity: 0.7;
  cursor: not-allowed;
  background: var(--md-surface-container);
}

.login-btn {
  width: 100%;
  height: 44px;
  margin-top: 8px;
  font-size: 15px;
  font-weight: 500;
  border-radius: 22px;
  letter-spacing: 0.5px;
}

.edge-import-btn {
  width: 100%;
  min-height: 42px;
  border: 1px solid var(--md-outline-variant);
}

.edge-import-requirement {
  display: flex;
  flex-direction: column;
  gap: 4px;
  padding: 10px 12px;
  margin-top: -4px;
  border-radius: 10px;
  background: var(--md-surface-container);
  color: var(--md-on-surface-variant);
  font-size: 11px;
  line-height: 1.45;
}

.edge-import-requirement strong {
  color: var(--md-on-surface);
  font-size: 12px;
}

.edge-import-help {
  margin-top: -12px;
  color: var(--md-on-surface-variant);
  font-size: 11px;
  line-height: 1.4;
  text-align: center;
}

.btn-spinner {
  display: inline-block;
  width: 18px;
  height: 18px;
  border: 2.5px solid rgba(255,255,255,0.3);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.8s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

/* 登出按钮区域 */
.login-actions {
  margin-top: 16px;
  display: flex;
  justify-content: center;
}

.logout-btn {
  display: inline-flex;
  align-items: center;
  gap: 8px;
  padding: 8px 20px;
  font-size: 14px;
}

.btn-icon {
  width: 18px;
  height: 18px;
}

.login-footer {
  margin-top: 12px;
  padding-bottom: 8px;
  text-align: center;
}

.login-footer p {
  font-size: 12px;
  color: var(--md-on-surface-variant);
  letter-spacing: 0.4px;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>
