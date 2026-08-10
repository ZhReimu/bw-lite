<script lang="ts" setup>
import { ref, onMounted } from 'vue'
import LoginView from './views/LoginView.vue'
import MainView from './views/MainView.vue'
import { App } from '../bindings/bw-lite/internal/app/index.js'
import { Events } from '@wailsio/runtime'

const state = ref<any>(null)
const loading = ref(true)
const error = ref('')
const verbose = ref(false)
const twoFactor = ref<any>(null)
const pendingLogin = ref<any>(null)
const loginSubmitting = ref(false)
const edgeImporting = ref(false)
const loggingOut = ref(false)
const notice = ref('')

// 登录处理
async function handleLogin(req: { serverURL: string; email: string; password: string }) {
  error.value = ''
  notice.value = ''
  twoFactor.value = null
  pendingLogin.value = req
  loginSubmitting.value = true
  try {
    const resp = await App.Login(req)
    if (resp.success) {
      pendingLogin.value = null
      await afterLogin()
    } else if (resp.needs2FA) {
      error.value = resp.error || '需要二步验证'
      twoFactor.value = {
        providers: resp.twoFactorProviders || [],
        selectedProvider: resp.defaultTwoFactorProvider,
      }
    } else {
      error.value = resp.error || '登录失败'
      pendingLogin.value = null
    }
  } catch (e: any) {
    error.value = e.message || '登录失败'
    pendingLogin.value = null
  } finally {
    loginSubmitting.value = false
  }
}

async function handleEdgeImport(req: { serverURL: string; email: string; password: string }) {
  error.value = ''
  notice.value = ''
  edgeImporting.value = true
  try {
    const resp = await App.ImportEdgeCache(req)
    if (!resp.success) {
      error.value = resp.error || 'Edge 缓存导入失败'
      return
    }
    await afterLogin()
    if (resp.error) {
      error.value = resp.error
    } else {
      notice.value = `Edge 缓存导入成功：${resp.importedKeys || 0} 个个人 SSH Key`
      if (resp.organizationSkipped) {
        notice.value += `，跳过 ${resp.organizationSkipped} 个组织 SSH Key`
      }
    }
  } catch (e: any) {
    error.value = e.message || 'Edge 缓存导入失败'
  } finally {
    edgeImporting.value = false
  }
}

// 二步验证处理
async function handleTwoFactor(req: { provider: number; token: string; remember: boolean }) {
  if (!pendingLogin.value) {
    error.value = '登录状态已失效，请重新输入主密码'
    twoFactor.value = null
    return
  }

  error.value = ''
  loginSubmitting.value = true
  try {
    const resp = await App.Login({
      ...pendingLogin.value,
      twoFactorProvider: req.provider,
      twoFactorToken: req.token,
      rememberTwoFactor: req.remember,
      hasTwoFactorRequest: true,
    })
    if (resp.success) {
      twoFactor.value = null
      pendingLogin.value = null
      await afterLogin()
    } else if (resp.needs2FA) {
      error.value = resp.error || '需要二步验证'
      twoFactor.value = {
        providers: resp.twoFactorProviders || [],
        selectedProvider: resp.defaultTwoFactorProvider,
      }
    } else {
      error.value = resp.error || '二步验证失败'
    }
  } catch (e: any) {
    error.value = e.message || '二步验证失败'
  } finally {
    loginSubmitting.value = false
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
  loggingOut.value = true
  try {
    const s = await App.Logout()
    state.value = s
    error.value = ''
    notice.value = ''
    twoFactor.value = null
    pendingLogin.value = null
  } catch (e: any) {
    error.value = e.message || '登出失败'
  } finally {
    loggingOut.value = false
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
    // 全局未捕获 Promise rejection 处理器
    window.addEventListener('unhandledrejection', (event) => {
      console.error('未捕获的 Promise 错误:', event.reason)
      error.value = '发生意外错误: ' + (event.reason?.message || String(event.reason))
      event.preventDefault()
    })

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
    error.value = e.message || '读取本地配置失败'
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
      <p class="loading-text">加载中...</p>
    </div>

    <!-- 登录页面 -->
    <LoginView
      v-else-if="!state?.loggedIn"
      :saved-server-u-r-l="state?.serverURL"
      :saved-email="state?.email"
      :error="error"
      :two-factor="twoFactor"
      :login-submitting="loginSubmitting"
      :edge-importing="edgeImporting"
      :logging-out="loggingOut"
      @login="handleLogin"
      @import-edge="handleEdgeImport"
      @two-factor="handleTwoFactor"
      @logout="handleLogout"
    />

    <!-- 主界面 -->
    <MainView
      v-else
      :state="state"
      :error="error"
      :notice="notice"
      @update:state="handleStateUpdate"
      @update:error="handleError"
    />
  </div>
</template>

<style>
:root {
  /* Material Design 3 亮白色主题 */
  --md-primary: #1a73e8;
  --md-on-primary: #ffffff;
  --md-primary-container: #d3e3fd;
  --md-on-primary-container: #041e49;
  --md-secondary: #5f6368;
  --md-on-secondary: #ffffff;
  --md-secondary-container: #e8eaed;
  --md-on-secondary-container: #1c1b1f;
  --md-tertiary: #006c4c;
  --md-error: #b3261e;
  --md-on-error: #ffffff;
  --md-error-container: #f9dedc;
  --md-on-error-container: #410e0b;
  --md-surface: #ffffff;
  --md-surface-dim: #f8f9fa;
  --md-surface-container: #f1f3f4;
  --md-surface-container-low: #f8f9fa;
  --md-surface-container-high: #e8eaed;
  --md-surface-container-highest: #dadce0;
  --md-on-surface: #1f1f1f;
  --md-on-surface-variant: #444746;
  --md-outline: #747775;
  --md-outline-variant: #c4c7c5;
  --md-inverse-surface: #303133;
  --md-inverse-on-surface: #f4f4f8;
  --md-shadow: rgba(0, 0, 0, 0.1);

  /* 语义化映射 */
  --bg-primary: var(--md-surface);
  --bg-secondary: var(--md-surface-container);
  --bg-surface: var(--md-surface-container-high);
  --text-primary: var(--md-on-surface);
  --text-secondary: var(--md-on-surface-variant);
  --text-dim: var(--md-outline);
  --accent: var(--md-primary);
  --accent-hover: #1557b0;
  --success: var(--md-tertiary);
  --warning: #e8a000;
  --danger: var(--md-error);
  --border: var(--md-outline-variant);
  --shadow: var(--md-shadow);
}

* {
  margin: 0;
  padding: 0;
  box-sizing: border-box;
}

html, body {
  height: 100%;
  overflow: hidden;
  background: var(--md-surface);
  color: var(--md-on-surface);
  font-family: 'Google Sans', 'Noto Sans SC', -apple-system, BlinkMacSystemFont, 'Segoe UI', Roboto, sans-serif;
  font-size: 14px;
  line-height: 1.5;
  -webkit-font-smoothing: antialiased;
  -moz-osx-font-smoothing: grayscale;
}

.app-container {
  height: 100vh;
  display: flex;
  flex-direction: column;
  background: var(--md-surface);
}

/* 滚动条 - Material Design 风格 */
::-webkit-scrollbar {
  width: 8px;
}
::-webkit-scrollbar-track {
  background: transparent;
}
::-webkit-scrollbar-thumb {
  background: var(--md-outline-variant);
  border-radius: 4px;
  border: 2px solid transparent;
  background-clip: content-box;
}
::-webkit-scrollbar-thumb:hover {
  background: var(--md-outline);
  border: 2px solid transparent;
  background-clip: content-box;
}

/* 加载动画 - Material Design 风格 */
.loading-screen {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  height: 100%;
  gap: 20px;
  color: var(--md-on-surface-variant);
}

.loading-spinner {
  width: 40px;
  height: 40px;
  border: 4px solid var(--md-primary-container);
  border-top-color: var(--md-primary);
  border-radius: 50%;
  animation: spin 0.8s cubic-bezier(0.4, 0, 0.2, 1) infinite;
}

.loading-text {
  font-size: 14px;
  font-weight: 500;
  letter-spacing: 0.1px;
}

@keyframes spin {
  to { transform: rotate(360deg); }
}

/* Material Design 按钮 */
.btn {
  display: inline-flex;
  align-items: center;
  justify-content: center;
  gap: 8px;
  padding: 10px 24px;
  border: none;
  border-radius: 20px;
  font-size: 14px;
  font-weight: 500;
  letter-spacing: 0.1px;
  cursor: pointer;
  transition: all 0.2s cubic-bezier(0.2, 0, 0, 1);
  outline: none;
  position: relative;
  overflow: hidden;
  text-transform: none;
}

.btn::after {
  content: '';
  position: absolute;
  inset: 0;
  background: currentColor;
  opacity: 0;
  transition: opacity 0.2s;
  border-radius: inherit;
  pointer-events: none;
}

.btn:hover::after {
  opacity: 0.08;
}

.btn:active::after {
  opacity: 0.16;
}

.btn-primary {
  background: var(--md-primary);
  color: var(--md-on-primary);
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 1px 3px rgba(0,0,0,0.08);
}
.btn-primary:hover {
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 2px 6px rgba(0,0,0,0.1);
}
.btn-primary:disabled {
  background: rgba(28, 27, 31, 0.12);
  color: rgba(28, 27, 31, 0.38);
  box-shadow: none;
  cursor: not-allowed;
}
.btn-primary:disabled::after {
  display: none;
}

.btn-danger {
  background: var(--md-error);
  color: var(--md-on-error);
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 1px 3px rgba(0,0,0,0.08);
}
.btn-danger:hover {
  box-shadow: 0 1px 2px rgba(0,0,0,0.1), 0 2px 6px rgba(0,0,0,0.1);
}

.btn-ghost {
  background: transparent;
  color: var(--md-primary);
  border: 1px solid var(--md-outline);
}
.btn-ghost:hover {
  background: var(--md-primary-container);
  border-color: var(--md-primary);
}
.btn-ghost:disabled {
  background: rgba(28, 27, 31, 0.12);
  color: rgba(28, 27, 31, 0.38);
  border-color: rgba(28, 27, 31, 0.12);
  cursor: not-allowed;
}
.btn-ghost:disabled::after {
  display: none;
}

.btn-sm {
  padding: 6px 16px;
  font-size: 13px;
  border-radius: 16px;
}

/* 隐藏 WebView2 (Edge) 原生密码显示按钮，避免和自定义眼睛按钮重叠 */
input::-ms-reveal,
input::-ms-clear {
  display: none;
}

/* Material Design 输入框 - 填充样式 */
.input {
  width: 100%;
  padding: 16px 12px 4px;
  background: var(--md-surface-container-high);
  border: none;
  border-bottom: 2px solid var(--md-on-surface-variant);
  border-radius: 4px 4px 0 0;
  color: var(--md-on-surface);
  font-size: 16px;
  outline: none;
  transition: border-color 0.2s cubic-bezier(0.2, 0, 0, 1), background 0.2s;
  caret-color: var(--md-primary);
}
.input:focus {
  border-bottom-color: var(--md-primary);
  background: var(--md-surface-container);
}
.input::placeholder {
  color: var(--md-on-surface-variant);
  opacity: 0;
}

/* 标签 - Material Design 浮动标签 */
.label {
  display: block;
  margin-bottom: 0;
  font-size: 12px;
  font-weight: 400;
  color: var(--md-on-surface-variant);
  letter-spacing: 0.4px;
}

/* 状态徽章 - Material Design Chip */
.badge {
  display: inline-flex;
  align-items: center;
  gap: 4px;
  padding: 4px 12px;
  border-radius: 8px;
  font-size: 12px;
  font-weight: 500;
  letter-spacing: 0.5px;
}
.badge-success {
  background: rgba(0, 108, 76, 0.12);
  color: var(--md-tertiary);
}
.badge-warning {
  background: rgba(232, 160, 0, 0.12);
  color: #a06800;
}
.badge-danger {
  background: var(--md-error-container);
  color: var(--md-on-error-container);
}
</style>
