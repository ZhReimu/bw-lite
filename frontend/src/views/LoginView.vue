<script lang="ts" setup>
import { ref, onMounted } from 'vue'

const props = defineProps<{
  savedServerURL?: string
  savedEmail?: string
  error?: string
}>()

const emit = defineEmits<{
  login: [req: { serverURL: string; email: string; password: string }]
}>()

const serverURL = ref('')
const email = ref('')
const password = ref('')
const submitting = ref(false)
const showPassword = ref(false)

onMounted(() => {
  serverURL.value = props.savedServerURL || ''
  email.value = props.savedEmail || ''
  // 如果服务器和邮箱都有值，自动聚焦密码框
  if (serverURL.value && email.value) {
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
                  fill="#1e66f5" opacity="0.85"/>
            <path d="M32 4L8 16v16c0 14.4 10.24 27.84 24 32 13.76-4.16 24-17.6 24-32V16L32 4z"
                  fill="url(#shield-gradient)" opacity="0.6"/>
            <!-- 钥匙 -->
            <circle cx="28" cy="26" r="7" stroke="white" stroke-width="2.5" fill="none"/>
            <line x1="28" y1="33" x2="28" y2="48" stroke="white" stroke-width="2.5" stroke-linecap="round"/>
            <line x1="28" y1="40" x2="36" y2="40" stroke="white" stroke-width="2.5" stroke-linecap="round"/>
            <line x1="28" y1="45" x2="34" y2="45" stroke="white" stroke-width="2.5" stroke-linecap="round"/>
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
        <span class="error-icon">⚠</span>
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
              {{ showPassword ? '🙈' : '👁' }}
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
  box-shadow: inset 0 0 80px rgba(30, 102, 245, 0.03);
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
  background: rgba(210, 15, 57, 0.07);
  border: 1px solid rgba(210, 15, 57, 0.18);
  border-radius: 6px;
  color: var(--danger);
  font-size: 13px;
  line-height: 1.4;
}

.error-icon {
  flex-shrink: 0;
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
  font-size: 16px;
  padding: 4px;
  line-height: 1;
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
  border: 2px solid rgba(255,255,255,0.3);
  border-top-color: currentColor;
  border-radius: 50%;
  animation: spin 0.6s linear infinite;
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
