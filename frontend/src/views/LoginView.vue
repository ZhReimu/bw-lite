<script lang="ts" setup>
import { ref, onMounted } from 'vue'
import { App } from '../../bindings/bw-lite'

const props = defineProps<{
  savedServerURL?: string
  savedEmail?: string
  error?: string
}>()

const emit = defineEmits<{
  login: [req: { serverURL: string; email: string; password: string }]
  logout: []
}>()

const serverURL = ref('')
const email = ref('')
const password = ref('')
const submitting = ref(false)
const showPassword = ref(false)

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

async function handleLogout() {
  try {
    await App.ClearSession()
    emit('logout')
  } catch (e: any) {
    console.error('登出失败', e)
  }
}
</script>

<template>
  <div class="login-view">
    <div class="login-card">
      <!-- Logo 和标题 -->
      <div class="login-header">
        <div class="logo">
          <svg width="40" height="40" viewBox="0 0 64 64" fill="none">
            <!-- 盾牌 -->
            <path d="M32 4L8 16v16c0 14.4 10.24 27.84 24 32 13.76-4.16 24-17.6 24-32V16L32 4z"
                  fill="#89b4fa" opacity="0.9"/>
            <path d="M32 4L8 16v16c0 14.4 10.24 27.84 24 32 13.76-4.16 24-17.6 24-32V16L32 4z"
                  fill="url(#shield-gradient)" opacity="0.6"/>
            <!-- 钥匙 -->
            <circle cx="28" cy="26" r="7" stroke="white" stroke-width="2.5" fill="none"/>
            <line x1="28" y1="33" x2="28" y2="48" stroke="white" stroke-width="2.5"/>
            <line x1="28" y1="40" x2="36" y2="40" stroke="white" stroke-width="2.5"/>
            <line x1="28" y1="45" x2="34" y2="45" stroke="white" stroke-width="2.5"/>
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

      <!-- 错误提示 -->
      <div v-if="error" class="error-alert">
        <svg class="alert-svg-icon" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round">
          <circle cx="12" cy="12" r="10"/>
          <line x1="12" y1="8" x2="12" y2="12"/>
          <line x1="12" y1="16" x2="12.01" y2="16"/>
        </svg>
        <span>{{ error }}</span>
      </div>

      <!-- 登录表单 -->
      <form class="login-form" @submit.prevent="submit">
        <div class="form-group">
          <label class="label" for="server">服务器地址</label>
          <input
            id="server"
            v-model="serverURL"
            class="input"
            type="url"
            placeholder="https://vault.example.com"
            required
            autocomplete="url"
            :readonly="hasSavedSession"
          />
        </div>

        <div class="form-group">
          <label class="label" for="email">邮箱</label>
          <input
            id="email"
            v-model="email"
            class="input"
            type="email"
            placeholder="user@example.com"
            required
            autocomplete="email"
            :readonly="hasSavedSession"
          />
        </div>

        <div class="form-group">
          <label class="label" for="password">主密码</label>
          <div class="password-input">
            <input
              id="password"
              v-model="password"
              class="input"
              :type="showPassword ? 'text' : 'password'"
              placeholder="输入主密码"
              required
              autocomplete="current-password"
            />
            <button
              type="button"
              class="password-toggle"
              @click="showPassword = !showPassword"
              tabindex="-1"
            >
              <!-- Eye open -->
              <svg v-if="!showPassword" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="toggle-svg-icon">
                <path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/>
                <circle cx="12" cy="12" r="3"/>
              </svg>
              <!-- Eye off -->
              <svg v-else viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="toggle-svg-icon">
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
      </form>

      <!-- 输入主密码状态下显示登出按钮 -->
      <div v-if="hasSavedSession" class="login-actions">
        <button class="btn btn-ghost logout-btn" @click="handleLogout">
          <svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round" class="btn-svg-icon">
            <path d="M9 21H5a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2h4"/>
            <polyline points="16 17 21 12 16 7"/>
            <line x1="21" y1="12" x2="9" y2="12"/>
          </svg>
          登出
        </button>
      </div>

      <div class="login-footer">
        <p>密码不会保存到磁盘，每次启动需重新输入</p>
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
  background: linear-gradient(180deg, var(--bg-primary) 0%, var(--bg-secondary) 100%);
}

.login-card {
  width: 100%;
  max-width: 340px;
}

.login-header {
  text-align: center;
  margin-bottom: 28px;
}

.logo {
  margin-bottom: 12px;
}

.login-title {
  font-size: 24px;
  font-weight: 700;
  color: var(--text-primary);
  letter-spacing: -0.5px;
}

.login-subtitle {
  font-size: 13px;
  color: var(--text-dim);
  margin-top: 4px;
}

.error-alert {
  display: flex;
  align-items: flex-start;
  gap: 8px;
  padding: 10px 12px;
  margin-bottom: 16px;
  background: rgba(243, 139, 168, 0.1);
  border: 1px solid rgba(243, 139, 168, 0.2);
  border-radius: 6px;
  color: var(--danger);
  font-size: 13px;
  line-height: 1.4;
  word-break: break-word;
}

.alert-svg-icon {
  width: 16px;
  height: 16px;
  flex-shrink: 0;
  margin-top: 1px;
}

.login-form {
  display: flex;
  flex-direction: column;
  gap: 16px;
}

.form-group {
  display: flex;
  flex-direction: column;
  gap: 4px;
}

.password-input {
  position: relative;
}

.password-input .input {
  padding-right: 36px;
}

.password-toggle {
  position: absolute;
  right: 4px;
  top: 50%;
  transform: translateY(-50%);
  background: none;
  border: none;
  cursor: pointer;
  padding: 4px;
  line-height: 1;
  display: flex;
  align-items: center;
}

.toggle-svg-icon {
  width: 18px;
  height: 18px;
  color: var(--text-dim);
}
.password-toggle:hover .toggle-svg-icon {
  color: var(--text-secondary);
}

.login-btn {
  width: 100%;
  height: 40px;
  margin-top: 4px;
  font-size: 15px;
  font-weight: 600;
}

.btn-spinner {
  display: inline-block;
  width: 16px;
  height: 16px;
  border: 2px solid rgba(0,0,0,0.2);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.6s linear infinite;
}

/* 登出按钮区域 */
.login-actions {
  margin-top: 12px;
  display: flex;
  justify-content: center;
}

.logout-btn {
  display: inline-flex;
  align-items: center;
  gap: 6px;
  padding: 6px 16px;
  font-size: 13px;
}

.btn-svg-icon {
  width: 16px;
  height: 16px;
}

/* 只读输入框样式 */
.input[readonly] {
  opacity: 0.7;
  cursor: not-allowed;
  background: var(--bg-secondary);
}

.login-footer {
  margin-top: 20px;
  text-align: center;
}

.login-footer p {
  font-size: 11px;
  color: var(--text-dim);
}

@keyframes spin {
  to { transform: rotate(360deg); }
}
</style>
