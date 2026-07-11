import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import { afterEach, describe, expect, it, vi } from 'vitest'
import { nextTick } from 'vue'
import App from './App.vue'
import type { Health, IOStatus, TransportState } from './io-api'

const health: Health = {
  status: 'ok',
  service: 'orangecore-edge',
  version: '0.3.1',
  uptimeSeconds: 120,
  startedAt: '2026-07-11T08:00:00Z',
}

function makeStatus(options?: {
  enabled?: boolean
  transportState?: TransportState
  chaserState?: IOStatus['chaser']['state']
  commandValues?: Array<boolean | null>
}): IOStatus {
  const transportState = options?.transportState ?? 'ready'
  return {
    enabled: options?.enabled ?? true,
    transport: {
      kind: 'sysv-shm',
      state: transportState,
      observedAt: '2026-07-11T08:00:01Z',
      message: options?.transportState === 'unavailable' ? '共享内存段不存在' : undefined,
    },
    module: {
      name: 'N2161',
      state: 'work',
      registered: true,
      started: true,
    },
    feedback: 'command_only',
    outputs: Array.from({ length: 16 }, (_, index) => ({
      id: `do-${String(index + 1).padStart(2, '0')}`,
      slot: 1,
      channel: index + 1,
      address: 1000 + index,
      commandValue:
        options?.commandValues && index < options.commandValues.length
          ? options.commandValues[index]
          : transportState === 'ready'
            ? options?.chaserState === 'running' && index === 2
              ? true
              : false
            : null,
      writable: (options?.enabled ?? true) && transportState === 'ready',
    })),
    chaser: {
      state: options?.chaserState ?? 'idle',
      currentOutputId: options?.chaserState === 'running' ? 'do-03' : null,
      completedSteps: options?.chaserState === 'running' ? 7 : 0,
      totalSteps: options?.chaserState === 'running' ? 48 : 0,
      intervalMs: 500,
      cycles: 3,
    },
  }
}

function jsonResponse(body: unknown, status = 200): Response {
  return new Response(JSON.stringify(body), {
    status,
    headers: { 'Content-Type': 'application/json' },
  })
}

type RouteHandler = (url: string, init?: RequestInit) => Response | Promise<Response> | undefined

function installFetch(status: IOStatus, route?: RouteHandler) {
  const fetchMock = vi.fn((input: RequestInfo | URL, init?: RequestInit) => {
    const url = String(input)
    const routed = route?.(url, init)
    if (routed) return Promise.resolve(routed)
    if (url === '/api/health') return Promise.resolve(jsonResponse(health))
    if (url === '/api/io/status') return Promise.resolve(jsonResponse(status))
    return Promise.reject(new Error(`Unexpected request: ${init?.method || 'GET'} ${url}`))
  })
  vi.stubGlobal('fetch', fetchMock)
  return fetchMock
}

const wrappers: VueWrapper[] = []

async function mountApp() {
  const wrapper = mount(App)
  wrappers.push(wrapper)
  await flushPromises()
  await nextTick()
  return wrapper
}

afterEach(() => {
  wrappers.splice(0).forEach((wrapper) => wrapper.unmount())
  vi.unstubAllGlobals()
})

describe('BL237 I/O console', () => {
  it.each([
    { enabled: false, transportState: 'ready' as const, message: '写控制未启用' },
    { enabled: true, transportState: 'unavailable' as const, message: '共享内存段不存在' },
    { enabled: true, transportState: 'abi_mismatch' as const, message: 'ABI 不匹配' },
  ])('locks write controls in degraded mode: $message', async (scenario) => {
    installFetch(
      makeStatus({ enabled: scenario.enabled, transportState: scenario.transportState }),
    )
    const wrapper = await mountApp()

    expect(wrapper.text()).toContain(scenario.message)
    expect(wrapper.get('[data-testid="switch-do-01"]').attributes('disabled')).toBeDefined()
    expect(wrapper.get('[data-testid="all-off"]').attributes('disabled')).toBeDefined()
    if (scenario.transportState !== 'ready') {
      expect(wrapper.get('[data-testid="output-do-01"]').text()).toContain('UNKNOWN')
      expect(wrapper.get('[data-testid="switch-do-01"]').attributes('aria-label')).toContain(
        '状态未知',
      )
    }
  })

  it('requires one safety confirmation and never updates a channel optimistically', async () => {
    const initial = makeStatus()
    const updated = makeStatus({ commandValues: [true] })
    updated.transport.observedAt = '2026-07-11T08:00:02Z'

    let resolveWrite!: (response: Response) => void
    const writeResponse = new Promise<Response>((resolve) => {
      resolveWrite = resolve
    })
    const fetchMock = installFetch(initial, (url, init) => {
      if (url === '/api/io/outputs/do-01' && init?.method === 'PUT') return writeResponse
      return undefined
    })
    const wrapper = await mountApp()

    await wrapper.get('[data-testid="switch-do-01"]').trigger('click')
    expect(wrapper.get('[data-testid="safety-dialog"]').text()).toContain('不提供端子物理电平反馈')

    await wrapper.get('[data-testid="confirm-safety"]').trigger('click')
    await nextTick()
    expect(wrapper.get('[data-testid="output-do-01"]').text()).toContain('OFF')
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/io/outputs/do-01',
      expect.objectContaining({ method: 'PUT', body: JSON.stringify({ value: true }) }),
    )

    resolveWrite(jsonResponse(updated))
    await flushPromises()
    expect(wrapper.get('[data-testid="output-do-01"]').text()).toContain('ON')

    await wrapper.get('#chaser-tab').trigger('click')
    await wrapper.get('[data-testid="start-chaser"]').trigger('click')
    expect(wrapper.get('[data-testid="safety-dialog"]').text()).toContain('启动流水灯测试')
  })

  it('explains the all-off recovery step when a control epoch is blocked', async () => {
    const blocked = makeStatus()
    blocked.outputs.forEach((output) => {
      output.writable = false
    })
    installFetch(blocked)
    const wrapper = await mountApp()

    expect(wrapper.text()).toContain('共享内存控制代已变化')
    expect(wrapper.get('[data-testid="all-off"]').attributes('disabled')).toBeUndefined()
  })

  it('restores a running chaser from the server and stops it without a new confirmation', async () => {
    const running = makeStatus({ chaserState: 'running' })
    const stopped = makeStatus({ chaserState: 'idle' })
    stopped.transport.observedAt = '2026-07-11T08:00:02Z'
    const fetchMock = installFetch(running, (url, init) => {
      if (url === '/api/io/chaser' && init?.method === 'DELETE') return jsonResponse(stopped)
      return undefined
    })
    const wrapper = await mountApp()

    await wrapper.get('#chaser-tab').trigger('click')
    expect(wrapper.text()).toContain('流水灯测试')
    expect(wrapper.text()).not.toContain('跑马灯')
    expect(wrapper.get('[data-testid="current-output"]').text()).toBe('DO03')
    expect(wrapper.text()).toContain('7 / 48')
    expect(wrapper.get('.channel-grid button:nth-child(3)').classes()).toContain('current')
    expect(wrapper.get('.channel-grid button:nth-child(3)').classes()).toContain('is-on')
    expect(wrapper.find('[data-testid="safety-dialog"]').exists()).toBe(false)

    await wrapper.get('[data-testid="stop-chaser"]').trigger('click')
    await flushPromises()
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/io/chaser',
      expect.objectContaining({ method: 'DELETE' }),
    )
    expect(wrapper.find('[data-testid="start-chaser"]').exists()).toBe(true)
  })

  it('sends the selected channels and bounded parameters when a chaser starts', async () => {
    const initial = makeStatus()
    const running = makeStatus({ chaserState: 'running' })
    running.transport.observedAt = '2026-07-11T08:00:02Z'
    const fetchMock = installFetch(initial, (url, init) => {
      if (url === '/api/io/chaser' && init?.method === 'POST') return jsonResponse(running)
      return undefined
    })
    const wrapper = await mountApp()

    await wrapper.get('#chaser-tab').trigger('click')
    await wrapper.get('[data-testid="start-chaser"]').trigger('click')
    expect(wrapper.get('[data-testid="safety-dialog"]').text()).toContain('16 路通道')
    await wrapper.get('[data-testid="confirm-safety"]').trigger('click')
    await flushPromises()

    const startCall = fetchMock.mock.calls.find(
      ([url, init]) => String(url) === '/api/io/chaser' && init?.method === 'POST',
    )
    expect(startCall).toBeDefined()
    expect(JSON.parse(String(startCall?.[1]?.body))).toEqual({
      outputs: initial.outputs.map((output) => output.id),
      intervalMs: 500,
      cycles: 3,
    })
    expect(wrapper.find('[data-testid="stop-chaser"]').exists()).toBe(true)
  })

  it('selects only writable allowlisted channels for a chaser', async () => {
    const initial = makeStatus()
    initial.outputs[2].writable = false
    const running = makeStatus({ chaserState: 'running' })
    running.transport.observedAt = '2026-07-11T08:00:02Z'
    const fetchMock = installFetch(initial, (url, init) => {
      if (url === '/api/io/chaser' && init?.method === 'POST') return jsonResponse(running)
      return undefined
    })
    const wrapper = await mountApp()

    await wrapper.get('#chaser-tab').trigger('click')
    expect(wrapper.get('.channel-grid button:nth-child(3)').attributes('disabled')).toBeDefined()
    await wrapper.get('[data-testid="start-chaser"]').trigger('click')
    expect(wrapper.get('[data-testid="safety-dialog"]').text()).toContain('15 路通道')
    await wrapper.get('[data-testid="confirm-safety"]').trigger('click')
    await flushPromises()

    const startCall = fetchMock.mock.calls.find(
      ([url, init]) => String(url) === '/api/io/chaser' && init?.method === 'POST',
    )
    expect(JSON.parse(String(startCall?.[1]?.body)).outputs).not.toContain('do-03')
  })

  it('runs all-off immediately and applies only the returned snapshot', async () => {
    const initial = makeStatus({ commandValues: [true, true] })
    const allOff = makeStatus()
    allOff.transport.observedAt = '2026-07-11T08:00:02Z'
    const fetchMock = installFetch(initial, (url, init) => {
      if (url === '/api/io/all-off' && init?.method === 'POST') return jsonResponse(allOff)
      return undefined
    })
    const wrapper = await mountApp()

    await wrapper.get('[data-testid="all-off"]').trigger('click')
    await flushPromises()

    expect(wrapper.find('[data-testid="safety-dialog"]').exists()).toBe(false)
    expect(fetchMock).toHaveBeenCalledWith(
      '/api/io/all-off',
      expect.objectContaining({ method: 'POST' }),
    )
    expect(wrapper.get('[data-testid="output-do-01"]').text()).toContain('OFF')
    expect(wrapper.text()).toContain('非硬件急停')
  })
})
