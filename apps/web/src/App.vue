<script setup lang="ts">
import {
  Activity,
  AlertTriangle,
  Check,
  CircleHelp,
  Clock3,
  Cpu,
  Database,
  LoaderCircle,
  Minus,
  Play,
  Plus,
  Power,
  RadioTower,
  ShieldAlert,
  SlidersHorizontal,
  Square,
  TimerReset,
  X,
} from 'lucide-vue-next'
import { computed, onBeforeUnmount, onMounted, ref, shallowRef } from 'vue'
import {
  ApiError,
  allOutputsOff,
  getHealth,
  getIOStatus,
  setOutput,
  startChaser,
  stopChaser,
  type Health,
  type IOStatus,
  type ModuleState,
  type OutputStatus,
  type TransportState,
} from './io-api'

type Tab = 'manual' | 'chaser'
type ChaserAction = 'start' | 'stop' | null
type SafetyAction = {
  scope: 'manual' | 'chaser'
  title: string
  detail: string
  run: () => Promise<void>
}

const ERROR_MESSAGES: Record<string, string> = {
  invalid_request: '请求参数无效',
  io_disabled: 'I/O 写控制尚未启用',
  io_unavailable: 'I/O 共享内存当前不可用',
  abi_mismatch: '共享内存 ABI 与当前程序不匹配',
  chaser_running: '流水灯运行期间不能执行单路控制',
  io_write_failed: '共享内存命令写入失败',
  network_error: '无法连接 Edge 服务',
  request_failed: 'Edge 服务返回异常响应',
}

const TRANSPORT_LABELS: Record<TransportState, string> = {
  ready: '已连接',
  unavailable: '不可用',
  abi_mismatch: 'ABI 不匹配',
}

const MODULE_LABELS: Record<ModuleState, string> = {
  init: '初始化',
  registered: '已注册',
  work: '工作中',
  unknown: '状态未知',
}

const activeTab = ref<Tab>('manual')
const health = ref<Health | null>(null)
const ioStatus = ref<IOStatus | null>(null)
const edgeError = ref<string | null>(null)
const ioError = ref<string | null>(null)
const actionError = ref<string | null>(null)
const pendingOutputId = ref<string | null>(null)
const chaserAction = ref<ChaserAction>(null)
const allOffBusy = ref(false)
const selectedOutputs = ref<Set<string>>(new Set())
const selectionInitialized = ref(false)
const intervalMs = ref(500)
const cycles = ref(3)
const manualSafetyConfirmed = ref(false)
const safetyAction = shallowRef<SafetyAction | null>(null)

let pollTimer: number | undefined
let pollController: AbortController | null = null
let pollInFlight = false
let stopped = false
let lastSnapshotTime = 0

const outputs = computed(() => ioStatus.value?.outputs ?? [])
const chaser = computed(() => ioStatus.value?.chaser)
const chaserActive = computed(
  () => chaser.value?.state === 'running' || chaser.value?.state === 'stopping',
)
const transportReady = computed(() => ioStatus.value?.transport.state === 'ready')
const moduleWorking = computed(() => ioStatus.value?.module.state === 'work')
const writeEnabled = computed(
  () => Boolean(ioStatus.value?.enabled && transportReady.value && moduleWorking.value),
)
const allOffEnabled = computed(
  () => Boolean(ioStatus.value?.enabled && transportReady.value && !allOffBusy.value),
)
const selectedOutputList = computed(() =>
  outputs.value.filter((output) => selectedOutputs.value.has(output.id)).map((output) => output.id),
)
const outputSummary = computed(() => {
  const known = outputs.value.filter((output) => output.commandValue !== null)
  return {
    on: known.filter((output) => output.commandValue === true).length,
    unknown: outputs.value.length - known.length,
  }
})

const progressPercent = computed(() => {
  const total = chaser.value?.totalSteps ?? 0
  if (total <= 0) return 0
  return Math.min(100, Math.max(0, ((chaser.value?.completedSteps ?? 0) / total) * 100))
})

const edgeState = computed(() => {
  if (edgeError.value) return { label: '离线', tone: 'danger' }
  if (!health.value) return { label: '连接中', tone: 'neutral' }
  return health.value.status === 'ok'
    ? { label: '运行正常', tone: 'success' }
    : { label: '状态异常', tone: 'warning' }
})

const transportState = computed(() => {
  const state = ioStatus.value?.transport.state
  if (!state) return { label: '读取中', tone: 'neutral' }
  const tone = state === 'ready' ? 'success' : state === 'abi_mismatch' ? 'danger' : 'warning'
  return { label: TRANSPORT_LABELS[state], tone }
})

const moduleState = computed(() => {
  const state = ioStatus.value?.module.state
  if (!state) return { label: '读取中', tone: 'neutral' }
  const tone = state === 'work' ? 'success' : state === 'unknown' ? 'warning' : 'neutral'
  return { label: MODULE_LABELS[state], tone }
})

const observedAt = computed(() => {
  const value = ioStatus.value?.transport.observedAt
  if (!value) return '--:--:--'
  const date = new Date(value)
  if (Number.isNaN(date.getTime())) return '--:--:--'
  return date.toLocaleTimeString('zh-CN', { hour12: false })
})

const degradedMessage = computed(() => {
  const status = ioStatus.value
  if (!status) return null
  if (!status.enabled) return '写控制未启用，当前仅展示共享内存中的只读命令值。'
  if (status.transport.state === 'abi_mismatch') {
    return '共享内存 ABI 不匹配，所有写控制已锁定，请核对设备驱动版本。'
  }
  if (status.transport.state === 'unavailable') {
    return status.transport.message || 'I/O 共享内存不可用，Edge 与 Kiosk 将继续运行。'
  }
  if (status.module.state !== 'work') {
    return `N2161 模块共享状态为“${MODULE_LABELS[status.module.state]}”，普通写控制已锁定。`
  }
  if (status.chaser.state === 'faulted') {
    return '上次控制任务未正常完成，请先执行“全部关闭”确认软件命令归零。'
  }
  if (!chaserActive.value && status.outputs.length > 0 && !status.outputs.some((output) => output.writable)) {
    return '共享内存控制代已变化，请先执行“全部关闭”后再继续控制。'
  }
  return null
})

const visibleError = computed(() => actionError.value || ioError.value || edgeError.value)

const currentOutputLabel = computed(() => {
  const id = chaser.value?.currentOutputId
  if (!id) return '等待开始'
  const output = outputs.value.find((candidate) => candidate.id === id)
  return output ? formatOutputName(output) : id.toUpperCase()
})

function applySnapshot(next: IOStatus) {
  const snapshotTime = Date.parse(next.transport.observedAt)
  if (Number.isFinite(snapshotTime) && snapshotTime < lastSnapshotTime) return
  if (Number.isFinite(snapshotTime)) lastSnapshotTime = snapshotTime

  ioStatus.value = next
  ioError.value = null

  if (!selectionInitialized.value && next.chaser.state === 'idle' && next.outputs.length > 0) {
    selectedOutputs.value = new Set(
      next.outputs.filter((output) => output.writable).map((output) => output.id),
    )
    selectionInitialized.value = true
  }
}

function formatError(cause: unknown): string {
  if (cause instanceof ApiError) {
    const label = ERROR_MESSAGES[cause.code] || 'I/O 操作失败'
    return cause.message && cause.message !== label ? `${label}：${cause.message}` : label
  }
  return cause instanceof Error ? cause.message : '发生未知错误'
}

function dismissVisibleError() {
  actionError.value = null
  ioError.value = null
  edgeError.value = null
}

async function pollOnce() {
  if (stopped || pollInFlight) return

  pollInFlight = true
  pollController = new AbortController()
  const signal = pollController.signal
  const [healthResult, ioResult] = await Promise.allSettled([
    getHealth(signal),
    getIOStatus(signal),
  ])

  if (stopped || signal.aborted) {
    pollInFlight = false
    return
  }

  if (healthResult.status === 'fulfilled') {
    health.value = healthResult.value
    edgeError.value = null
  } else {
    health.value = null
    edgeError.value = formatError(healthResult.reason)
  }

  if (ioResult.status === 'fulfilled') {
    applySnapshot(ioResult.value)
  } else {
    ioError.value = formatError(ioResult.reason)
  }

  pollInFlight = false
  const delay = ioStatus.value?.chaser.state === 'running' ? 300 : 900
  pollTimer = window.setTimeout(pollOnce, delay)
}

function formatOutputName(output: OutputStatus) {
  return `DO${String(output.channel).padStart(2, '0')}`
}

function canControlOutput(output: OutputStatus) {
  return Boolean(
    writeEnabled.value &&
      output.writable &&
      !chaserActive.value &&
      chaser.value?.state !== 'faulted' &&
      pendingOutputId.value === null &&
      chaserAction.value === null &&
      !allOffBusy.value,
  )
}

function queueSafetyCheck(action: SafetyAction) {
  actionError.value = null
  if (action.scope === 'manual' && manualSafetyConfirmed.value) {
    void action.run()
    return
  }
  safetyAction.value = action
}

function cancelSafetyCheck() {
  safetyAction.value = null
}

function confirmSafetyCheck() {
  const action = safetyAction.value
  if (!action) return
  if (action.scope === 'manual') manualSafetyConfirmed.value = true
  safetyAction.value = null
  void action.run()
}

function requestOutputChange(output: OutputStatus) {
  if (!canControlOutput(output) || output.commandValue === null) return
  const nextValue = !output.commandValue
  queueSafetyCheck({
    scope: 'manual',
    title: `${formatOutputName(output)} 写入命令 ${nextValue ? 'ON' : 'OFF'}`,
    detail: `地址 ${output.address} 将写入共享内存。此操作不提供端子物理电平反馈。`,
    run: () => executeOutputChange(output.id, nextValue),
  })
}

async function executeOutputChange(id: string, value: boolean) {
  pendingOutputId.value = id
  actionError.value = null
  try {
    applySnapshot(await setOutput(id, value))
  } catch (cause) {
    actionError.value = formatError(cause)
  } finally {
    pendingOutputId.value = null
  }
}

function toggleOutputSelection(id: string) {
  if (chaserActive.value || chaserAction.value !== null) return
  if (!outputs.value.find((output) => output.id === id)?.writable) return
  const next = new Set(selectedOutputs.value)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  selectedOutputs.value = next
}

function selectAllOutputs() {
  if (chaserActive.value || chaserAction.value !== null) return
  selectedOutputs.value = new Set(
    outputs.value.filter((output) => output.writable).map((output) => output.id),
  )
}

function clearOutputSelection() {
  if (chaserActive.value || chaserAction.value !== null) return
  selectedOutputs.value = new Set()
}

function changeCycles(delta: number) {
  cycles.value = Math.min(20, Math.max(1, cycles.value + delta))
}

function requestChaserStart() {
  if (!writeEnabled.value || chaser.value?.state === 'faulted' || selectedOutputList.value.length === 0) {
    if (selectedOutputList.value.length === 0) actionError.value = '请至少选择一个流水灯通道。'
    return
  }

  queueSafetyCheck({
    scope: 'chaser',
    title: '启动流水灯测试',
    detail: `${selectedOutputList.value.length} 路通道，${intervalMs.value}ms 间隔，共 ${cycles.value} 轮。请确认测试负载可安全连续切换。`,
    run: executeChaserStart,
  })
}

async function executeChaserStart() {
  chaserAction.value = 'start'
  actionError.value = null
  try {
    applySnapshot(
      await startChaser(selectedOutputList.value, intervalMs.value, cycles.value),
    )
  } catch (cause) {
    actionError.value = formatError(cause)
  } finally {
    chaserAction.value = null
  }
}

async function executeChaserStop() {
  chaserAction.value = 'stop'
  actionError.value = null
  try {
    applySnapshot(await stopChaser())
  } catch (cause) {
    actionError.value = formatError(cause)
  } finally {
    chaserAction.value = null
  }
}

async function executeAllOff() {
  if (!allOffEnabled.value) return
  allOffBusy.value = true
  actionError.value = null
  safetyAction.value = null
  try {
    applySnapshot(await allOutputsOff())
  } catch (cause) {
    actionError.value = formatError(cause)
  } finally {
    allOffBusy.value = false
  }
}

onMounted(() => {
  void pollOnce()
})

onBeforeUnmount(() => {
  stopped = true
  pollController?.abort()
  if (pollTimer !== undefined) window.clearTimeout(pollTimer)
})
</script>

<template>
  <main class="io-shell">
    <header class="app-header">
      <div class="brand-lockup">
        <div class="brand-mark" aria-hidden="true">
          <span>OC</span>
        </div>
        <div>
          <p class="brand-name">OrangeCore</p>
          <h1>I/O 控制</h1>
        </div>
        <span class="module-model">N2161 · 16 DO</span>
      </div>

      <button
        class="button button-danger all-off-button"
        type="button"
        :disabled="!allOffEnabled"
        data-testid="all-off"
        title="软件命令，不是硬件急停"
        @click="executeAllOff"
      >
        <LoaderCircle v-if="allOffBusy" class="spin" :size="26" aria-hidden="true" />
        <Power v-else :size="26" aria-hidden="true" />
        <span><strong>全部关闭</strong><small>非硬件急停</small></span>
      </button>
    </header>

    <section class="status-strip" aria-label="设备运行状态">
      <article class="status-item">
        <span class="status-icon"><Activity :size="27" aria-hidden="true" /></span>
        <div>
          <span>EDGE</span>
          <strong :class="`tone-${edgeState.tone}`">
            <i />{{ edgeState.label }}
          </strong>
        </div>
      </article>
      <article class="status-item">
        <span class="status-icon"><Database :size="27" aria-hidden="true" /></span>
        <div>
          <span>共享内存</span>
          <strong :class="`tone-${transportState.tone}`">
            <i />{{ transportState.label }}
          </strong>
        </div>
      </article>
      <article class="status-item">
        <span class="status-icon"><Cpu :size="27" aria-hidden="true" /></span>
        <div>
          <span>N2161</span>
          <strong :class="`tone-${moduleState.tone}`">
            <i />{{ moduleState.label }}
          </strong>
        </div>
      </article>
      <article class="snapshot-meta" title="最近一次共享内存状态同步时间">
        <Clock3 :size="22" aria-hidden="true" />
        <span>同步</span>
        <strong>{{ observedAt }}</strong>
      </article>
    </section>

    <div v-if="visibleError" class="message-rail message-error" role="alert">
      <AlertTriangle :size="22" aria-hidden="true" />
      <span>{{ visibleError }}</span>
      <button type="button" aria-label="关闭错误提示" title="关闭" @click="dismissVisibleError">
        <X :size="24" aria-hidden="true" />
      </button>
    </div>
    <div v-else-if="degradedMessage" class="message-rail message-warning" role="status">
      <ShieldAlert :size="22" aria-hidden="true" />
      <span>{{ degradedMessage }}</span>
    </div>
    <div v-else class="message-rail message-info" role="note">
      <Check :size="22" aria-hidden="true" />
      <span>界面已同步共享内存命令状态 · 非物理反馈</span>
    </div>

    <nav class="tabs" role="tablist" aria-label="I/O 测试模式">
      <button
        id="manual-tab"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'manual'"
        :class="{ active: activeTab === 'manual' }"
        @click="activeTab = 'manual'"
      >
        <SlidersHorizontal :size="25" aria-hidden="true" />
        单路控制
      </button>
      <button
        id="chaser-tab"
        type="button"
        role="tab"
        :aria-selected="activeTab === 'chaser'"
        :class="{ active: activeTab === 'chaser' }"
        @click="activeTab = 'chaser'"
      >
        <TimerReset :size="25" aria-hidden="true" />
        流水灯测试
        <span v-if="chaserActive" class="running-dot" aria-label="运行中" />
      </button>
    </nav>

    <section
      v-if="activeTab === 'manual'"
      class="tab-panel manual-panel"
      role="tabpanel"
      aria-labelledby="manual-tab"
      data-testid="manual-panel"
    >
      <div class="panel-heading">
        <div class="heading-title">
          <h2>16 路输出</h2>
          <span class="live-sync"><RadioTower :size="17" aria-hidden="true" />实时同步</span>
        </div>
        <span v-if="chaserActive" class="lock-note">
          <ShieldAlert :size="18" aria-hidden="true" />流水灯运行中
        </span>
        <div v-else class="output-summary" aria-label="输出命令状态汇总">
          <span><strong>{{ outputSummary.on }}</strong> ON</span>
          <span v-if="outputSummary.unknown"><strong>{{ outputSummary.unknown }}</strong> 未知</span>
        </div>
      </div>

      <div class="output-grid" aria-label="16 路数字输出">
        <article
          v-for="output in outputs"
          :key="output.id"
          class="output-card"
          :class="{
            'is-on': output.commandValue === true,
            'is-unknown': output.commandValue === null,
            'is-pending': pendingOutputId === output.id,
            'is-locked': !canControlOutput(output),
          }"
          :data-testid="`output-${output.id}`"
          :title="`${formatOutputName(output)} · 地址 ${output.address} · 共享内存命令状态`"
        >
          <div class="output-identity">
            <strong>{{ formatOutputName(output) }}</strong>
            <span>#{{ output.address }}</span>
          </div>
          <div class="output-state" aria-hidden="true">
            <CircleHelp v-if="output.commandValue === null" :size="23" />
            <Power v-else :size="23" />
            <strong>{{ output.commandValue === null ? '—' : output.commandValue ? 'ON' : 'OFF' }}</strong>
          </div>
          <button
            class="switch"
            type="button"
            role="switch"
            :aria-checked="output.commandValue === true"
            :aria-label="`${formatOutputName(output)} 命令 ${output.commandValue === null ? '状态未知' : output.commandValue ? 'ON' : 'OFF'}`"
            :disabled="!canControlOutput(output)"
            :data-testid="`switch-${output.id}`"
            @click="requestOutputChange(output)"
          >
            <LoaderCircle
              v-if="pendingOutputId === output.id"
              class="switch-spinner spin"
              :size="23"
              aria-hidden="true"
            />
            <CircleHelp
              v-else-if="output.commandValue === null"
              class="switch-unknown"
              :size="24"
              aria-hidden="true"
            />
            <span v-else class="switch-thumb"><Power :size="20" aria-hidden="true" /></span>
          </button>
          <span class="sr-only">
            {{ output.commandValue === null ? 'UNKNOWN' : output.commandValue ? 'ON' : 'OFF' }}
          </span>
        </article>
      </div>
    </section>

    <section
      v-else
      class="tab-panel chaser-panel"
      role="tabpanel"
      aria-labelledby="chaser-tab"
      data-testid="chaser-panel"
    >
      <div class="channel-selector">
        <div class="panel-heading">
          <div class="heading-title">
            <h2>通道</h2>
            <span class="selection-count">{{ selectedOutputList.length }} / {{ outputs.length }}</span>
          </div>
          <div class="selection-actions">
            <button type="button" :disabled="chaserActive" @click="selectAllOutputs">
              <Check :size="20" aria-hidden="true" />全选
            </button>
            <button type="button" :disabled="chaserActive" @click="clearOutputSelection">
              <X :size="20" aria-hidden="true" />清空
            </button>
          </div>
        </div>
        <div class="channel-grid">
          <button
            v-for="output in outputs"
            :key="output.id"
            type="button"
            :class="{
              selected: selectedOutputs.has(output.id),
              current: chaser?.currentOutputId === output.id,
              'is-on': output.commandValue === true,
            }"
            :aria-pressed="selectedOutputs.has(output.id)"
            :disabled="chaserActive || chaserAction !== null || !output.writable"
            @click="toggleOutputSelection(output.id)"
          >
            <span class="channel-check"><Check :size="18" aria-hidden="true" /></span>
            <strong>{{ formatOutputName(output) }}</strong>
            <small>#{{ output.address }}</small>
          </button>
        </div>
        <p v-if="chaserActive && !selectionInitialized" class="server-state-note">
          页面已恢复服务端任务进度；运行通道集合由 Edge 持有。
        </p>
      </div>

      <div class="chaser-controls">
        <div class="control-block">
          <span class="control-label"><TimerReset :size="20" aria-hidden="true" />间隔</span>
          <div class="segmented" aria-label="流水灯切换间隔">
            <button
              v-for="value in [250, 500, 1000]"
              :key="value"
              type="button"
              :class="{ selected: intervalMs === value }"
              :disabled="chaserActive || chaserAction !== null"
              @click="intervalMs = value"
            >
              <strong>{{ value }}</strong><small>ms</small>
            </button>
          </div>
        </div>

        <div class="control-block cycles-control">
          <span class="control-label"><RadioTower :size="20" aria-hidden="true" />轮次</span>
          <div class="stepper">
            <button
              type="button"
              title="减少轮次"
              aria-label="减少轮次"
              :disabled="cycles <= 1 || chaserActive"
              @click="changeCycles(-1)"
            >
              <Minus :size="23" aria-hidden="true" />
            </button>
            <strong>{{ cycles }}</strong>
            <button
              type="button"
              title="增加轮次"
              aria-label="增加轮次"
              :disabled="cycles >= 20 || chaserActive"
              @click="changeCycles(1)"
            >
              <Plus :size="23" aria-hidden="true" />
            </button>
          </div>
        </div>

        <div class="run-status" :class="{ active: chaserActive, faulted: chaser?.state === 'faulted' }">
          <div class="current-channel">
            <span><RadioTower :size="19" aria-hidden="true" />当前</span>
            <strong data-testid="current-output">{{ currentOutputLabel }}</strong>
          </div>
          <div class="step-progress">
            <span>进度</span>
            <strong>{{ chaser?.completedSteps ?? 0 }} / {{ chaser?.totalSteps ?? 0 }}</strong>
          </div>
          <div class="progress-track" aria-label="流水灯执行进度">
            <span :style="{ width: `${progressPercent}%` }" />
          </div>
          <p v-if="chaser?.error">{{ chaser.error }}</p>
        </div>

        <button
          v-if="chaserActive"
          class="button button-stop button-wide"
          type="button"
          :disabled="chaserAction === 'stop'"
          data-testid="stop-chaser"
          @click="executeChaserStop"
        >
          <LoaderCircle v-if="chaserAction === 'stop'" class="spin" :size="24" aria-hidden="true" />
          <Square v-else :size="24" aria-hidden="true" />
          {{ chaser?.state === 'stopping' ? '正在停止' : '停止并全部关闭' }}
        </button>
        <button
          v-else
          class="button button-primary button-wide"
          type="button"
          :disabled="
            !writeEnabled ||
            chaser?.state === 'faulted' ||
            selectedOutputList.length === 0 ||
            chaserAction !== null ||
            allOffBusy
          "
          data-testid="start-chaser"
          @click="requestChaserStart"
        >
          <LoaderCircle v-if="chaserAction === 'start'" class="spin" :size="24" aria-hidden="true" />
          <Play v-else :size="24" aria-hidden="true" />
          启动流水灯
        </button>
      </div>
    </section>

    <footer class="app-footer">
      <span><CircleHelp :size="17" aria-hidden="true" />命令状态 ≠ 物理反馈</span>
      <span>Edge {{ health?.version || '—' }}</span>
    </footer>

    <div v-if="safetyAction" class="modal-backdrop" @click.self="cancelSafetyCheck">
      <section
        class="safety-dialog"
        role="dialog"
        aria-modal="true"
        aria-labelledby="safety-title"
        data-testid="safety-dialog"
      >
        <div class="dialog-icon"><ShieldAlert :size="30" aria-hidden="true" /></div>
        <h2 id="safety-title">安全确认</h2>
        <strong>{{ safetyAction.title }}</strong>
        <p>{{ safetyAction.detail }}</p>
        <label>
          <Check :size="20" aria-hidden="true" />
          已确认测试负载可安全切换，且 0/OFF 为安全状态
        </label>
        <div class="dialog-actions">
          <button class="button button-secondary" type="button" @click="cancelSafetyCheck">取消</button>
          <button class="button button-primary" type="button" data-testid="confirm-safety" @click="confirmSafetyCheck">
            确认并执行
          </button>
        </div>
      </section>
    </div>
  </main>
</template>
