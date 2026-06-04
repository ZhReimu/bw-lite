<script lang="ts" setup>
import { ref, onMounted } from 'vue'
import LoginView from './views/LoginView.vue'
import MainView from './views/MainView.vue'
import { App } from '../bindings/bw-lite'
import { Events } from '@wailsio/runtime'

const state = ref<any>(null)
const loading = ref(true)
const error = ref('')
const verbose = ref(false)

// 登录处理
async function handleLogin(req: { serverURL: string; email: string; password: string }) {
  error.value = ''
  try {
    const resp = await App.Login(req)
    if (resp.success) {
      await afterLogin()
    } else if (resp.needs2FA) {
      error.value = resp.error || '需要二步验证'
    } else {
      error.value = resp.error || '登录失败'
    }
  } catch (e: any) {
    error.value = e.message || '登录失败'
  }
}

// 登录成功后加载密钥并启动 Agent
async function afterLogin() {
  try {
    state.value = await App.LoadKeys()
    if (state.value.keyCount === 0) {
      error.value = 'Vault 中没有 SSH Key 类型的条目'
      return
    }
    state.value = await App.StartAgent()
  } catch (e: any) {
    error.value = e.message || '加载密钥失败'
  }
}

// 登出处理（从登录界面登出）
async function handleLogout() {
  try {
    const s = await App.Logout()
    state.value = s
    error.value = ''
  } catch (e: any) {
    error.value = e.message || '登出失败'
  }
}

// 状态刷新
async function refreshState() {
  try {
    state.value = await App.GetState()
  } catch (e: any) {
    console.error('刷新状态失败', e)
  }
}

// 切换调试日志
async function toggleVerbose() {
  verbose.value = !verbose.value
  await App.SetVerbose(verbose.value)
}

// 从 tray 或 backend 事件更新状态
function onStateChanged(event: any) {
  state.value = event.data
  // 如果登出，清除 error
  if (!event.data?.loggedIn) {
    error.value = ''
  }
}

onMounted(async () => {
  try {
    // 监听后端事件（tray 菜单操作）
    Events.On('state-changed', onStateChanged)

    // 检查是否有保存的登录配置
    const saved = await App.GetSavedSession()
    if (saved && saved.serverURL && saved.email) {
      state.value = {
        loggedIn: false,
        serverURL: saved.serverURL,
        email: saved.email,
      }
    }
    // 尝试获取当前状态
    const current = await App.GetState()
    if (current.loggedIn) {
      state.value = current
    }
  } catch (e: any) {
    console.error('初始化失败', e)
  } finally {
    loading.value = false
  }
})

function handleStateUpdate(newState: any) {
  state.value = newState
}

function handleError(msg: string) {
  error.value = msg
}
</script>

<template>
  <div class="app-container">
    <!-- 加载中 -->
    <div v-if="loading" class="loading-screen">
      <div class="loading-spinner"></div>
      <p>加载中...</p>
    </div>

    <!-- 登录页面 -->
    <LoginView
      v-else-if="!state?.loggedIn"
      :saved-server-u-r-l="state?.serverURL"
      :saved-email="state?.email"
      :error="error"
      @login="handleLogin"
      @logout="handleLogout"
    />

    <!-- 主界面 -->
    <MainView
      v-else
      :state="state"
      :error="error"
      @update:state="handleStateUpdate"
      @update:error="handleError"
    />
  </div>
</template>

<style>
:root {
  /* Catppuccin Latte (Light) */
  --bg-primary: #eff1f5;
  --bg-secondary: #e6e9ef;
  --bg-surface: #ccd0da;
  --text-primary: #4c4f69;
  --text-secondary: #5c5f77;
  --text-dim: #8c8fa1;
  --accent: #1e66f5;
  --accent-hover: #2a6ef5;
  --success: #40a02b;
  --warning: #df8e1d;
  --danger: #d20f39;
  --border: #bcc0cc;
  --shadow: rgba(0, 0, 0, 0.08);
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

html, body {
  height: 100%;
  overflow: hidden;
  background: var(--bg-primary);
  color: var(--text-primary);
  font-family: -apple-system, BlinkMacSystemFont, 'Segoe UI', 'Noto Sans SC', sans-serif;
  font-size: 14px;
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
}

.app-container {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--bg-primary);
}

/* 滚动条 */
::-webkit-scrollbar {
  width: 6px;
}
::-webkit-scrollbar-track {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: var(--border);
  border-radius: 3px;
}
::-webkit-scrollbar-thumb:hover {
  background: var(--text-dim);
}

/* 加载动画 */
.loading-screen {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  gap: 16px;
  color: var(--text-secondary);
}

.loading-spinner {
  width: 32px;
  height: 32px;
  border: 3px solid var(--border);
  border-top-color: var(--accent);
  border-radius: 50%;
  animation: spin 0.8s linear infinite;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

/* 通用按钮 */
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 6px;
  padding: 8px 16px;
  border: none;
  border-radius: 6px;
  font-size: 14px;
  font-weight: 500;
  cursor: pointer;
  transition: all 0.2s;
  outline: none;
}

.btn-primary {
  background: var(--accent);
  color: #fff;
}
.btn-primary:hover {
  background: var(--accent-hover);
}
.btn-primary:disabled {
  opacity: 0.5;
  cursor: not-allowed;
}

.btn-danger {
  background: var(--danger);
  color: #fff;
}
.btn-danger:hover {
  background: #e02a4a;
}

.btn-ghost {
  background: transparent;
  color: var(--text-secondary);
  border: 1px solid var(--border);
}
.btn-ghost:hover {
  background: var(--bg-surface);
  color: var(--text-primary);
}

.btn-sm {
  padding: 4px 10px;
  font-size: 12px;
}

/* 隐藏 WebView2 (Edge) 原生密码显示按钮，避免和自定义眼睛按钮重叠 */
input::-ms-reveal,
input::-ms-clear {
  display: none;
}

/* 输入框 */
.input {
  width: 100%;
  padding: 8px 12px;
  background: var(--bg-primary);
  border: 1px solid var(--border);
  border-radius: 6px;
  color: var(--text-primary);
  font-size: 14px;
  outline: none;
  transition: border-color 0.2s;
}
.input:focus {
  border-color: var(--accent);
}
.input::placeholder {
  color: var(--text-dim);
}

/* 标签 */
.label {
  display: block;
  margin-bottom: 4px;
  font-size: 12px;
  font-weight: 500;
  color: var(--text-secondary);
}

/* 状态徽章 */
.badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 2px 8px;
  border-radius: 10px;
  font-size: 11px;
  font-weight: 600;
}
.badge-success {
  background: rgba(64, 160, 43, 0.12);
  color: var(--success);
}
.badge-warning {
  background: rgba(223, 142, 29, 0.12);
  color: var(--warning);
}
.badge-danger {
  background: rgba(210, 15, 57, 0.12);
  color: var(--danger);
}
</style>
