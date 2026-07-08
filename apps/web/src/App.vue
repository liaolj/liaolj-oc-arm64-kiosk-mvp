<script setup lang="ts">
import { computed, onMounted, ref } from 'vue'

type Health = {
  status: string
  service: string
  version: string
  uptimeSeconds: number
  startedAt: string
}

type DeviceStatus = {
  hostname: string
  os: string
  arch: string
  displayMode: string
  kioskUrl: string
  edgeAddress: string
}

const health = ref<Health | null>(null)
const device = ref<DeviceStatus | null>(null)
const error = ref<string | null>(null)
const now = ref(new Date())

const statusText = computed(() => {
  if (error.value) return 'Edge Service 异常'
  if (!health.value) return '连接中'
  return health.value.status === 'ok' ? '运行正常' : '状态未知'
})

const uptimeText = computed(() => {
  const seconds = health.value?.uptimeSeconds ?? 0
  const hours = Math.floor(seconds / 3600)
  const minutes = Math.floor((seconds % 3600) / 60)
  const rest = seconds % 60
  return `${hours}h ${minutes}m ${rest}s`
})

async function loadStatus() {
  try {
    const [healthResponse, deviceResponse] = await Promise.all([
      fetch('/api/health'),
      fetch('/api/device/status'),
    ])

    if (!healthResponse.ok || !deviceResponse.ok) {
      throw new Error('API returned non-200 response')
    }

    health.value = await healthResponse.json()
    device.value = await deviceResponse.json()
    error.value = null
  } catch (cause) {
    error.value = cause instanceof Error ? cause.message : 'unknown error'
  }
}

onMounted(() => {
  loadStatus()
  window.setInterval(loadStatus, 5000)
  window.setInterval(() => {
    now.value = new Date()
  }, 1000)
})
</script>

<template>
  <main class="kiosk-shell">
    <section class="hero-panel">
      <div>
        <p class="brand">OrangeCore ARM64 Kiosk MVP</p>
        <h1>Text Mode 启动验证界面</h1>
        <p class="subtitle">
          当前设备应从 systemd multi-user.target 启动，由最小 Xorg 会话直接进入 Chromium Kiosk。
        </p>
      </div>
      <div class="status-card" :class="{ danger: error }">
        <span class="status-dot" />
        <div>
          <strong>{{ statusText }}</strong>
          <small>{{ error || '本地 Edge API 可访问' }}</small>
        </div>
      </div>
    </section>

    <section class="grid">
      <article class="metric-card accent">
        <span>启动模式</span>
        <strong>{{ device?.displayMode || 'text-mode-kiosk' }}</strong>
        <small>目标：不进入完整桌面 GUI</small>
      </article>

      <article class="metric-card">
        <span>设备架构</span>
        <strong>{{ device?.arch || 'unknown' }}</strong>
        <small>{{ device?.os || 'waiting for api' }}</small>
      </article>

      <article class="metric-card">
        <span>服务运行时间</span>
        <strong>{{ uptimeText }}</strong>
        <small>Started: {{ health?.startedAt || '-' }}</small>
      </article>

      <article class="metric-card">
        <span>当前时间</span>
        <strong>{{ now.toLocaleTimeString('zh-CN', { hour12: false }) }}</strong>
        <small>{{ now.toLocaleDateString('zh-CN') }}</small>
      </article>
    </section>

    <section class="checklist-panel">
      <div>
        <h2>Phase 0 验证清单</h2>
        <p>这块屏幕只验证最小闭环，后续再接入 MES、设备协议与 AI 视觉。</p>
      </div>
      <ul>
        <li><span />系统默认进入 multi-user.target</li>
        <li><span />Display Manager 已禁用</li>
        <li><span />orangecore-edge.service 已启动</li>
        <li><span />orangecore-kiosk.service 已启动</li>
        <li><span />Chromium 以 Kiosk 模式打开本地界面</li>
      </ul>
    </section>

    <footer>
      <span>Host: {{ device?.hostname || '-' }}</span>
      <span>Edge: {{ device?.edgeAddress || '127.0.0.1:8080' }}</span>
      <span>URL: {{ device?.kioskUrl || 'http://127.0.0.1:8080' }}</span>
    </footer>
  </main>
</template>
