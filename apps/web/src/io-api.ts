export type Health = {
  status: string
  service: string
  version: string
  uptimeSeconds: number
  startedAt: string
}

export type TransportState = 'ready' | 'unavailable' | 'abi_mismatch'
export type ModuleState = 'init' | 'registered' | 'work' | 'unknown'
export type ChaserState = 'idle' | 'running' | 'stopping' | 'faulted'

export type TransportStatus = {
  kind: 'sysv-shm'
  state: TransportState
  observedAt: string
  message?: string
}

export type ModuleStatus = {
  name: string
  state: ModuleState
  registered: boolean
  started: boolean
}

export type OutputStatus = {
  id: string
  slot: number
  channel: number
  address: number
  commandValue: boolean | null
  writable: boolean
}

export type ChaserStatus = {
  state: ChaserState
  currentOutputId: string | null
  completedSteps: number
  totalSteps: number
  intervalMs: number
  cycles: number
  error?: string
}

export type IOStatus = {
  enabled: boolean
  transport: TransportStatus
  module: ModuleStatus
  feedback: 'command_only'
  outputs: OutputStatus[]
  chaser: ChaserStatus
}

type ErrorEnvelope = {
  error?: {
    code?: string
    message?: string
  }
}

export class ApiError extends Error {
  readonly code: string
  readonly status: number

  constructor(code: string, message: string, status = 0) {
    super(message)
    this.name = 'ApiError'
    this.code = code
    this.status = status
  }
}

async function requestJSON<T>(path: string, init?: RequestInit): Promise<T> {
  let response: Response

  try {
    response = await fetch(path, init)
  } catch (cause) {
    const message = cause instanceof Error ? cause.message : 'Network request failed'
    throw new ApiError('network_error', message)
  }

  if (!response.ok) {
    let payload: ErrorEnvelope = {}
    try {
      payload = (await response.json()) as ErrorEnvelope
    } catch {
      // The status code still gives the UI a stable fallback when the body is not JSON.
    }

    throw new ApiError(
      payload.error?.code || 'request_failed',
      payload.error?.message || `Request failed with HTTP ${response.status}`,
      response.status,
    )
  }

  return (await response.json()) as T
}

function jsonRequest(method: string, body?: unknown, signal?: AbortSignal): RequestInit {
  return {
    method,
    signal,
    headers: body === undefined ? undefined : { 'Content-Type': 'application/json' },
    body: body === undefined ? undefined : JSON.stringify(body),
  }
}

export function getHealth(signal?: AbortSignal): Promise<Health> {
  return requestJSON<Health>('/api/health', { signal })
}

export function getIOStatus(signal?: AbortSignal): Promise<IOStatus> {
  return requestJSON<IOStatus>('/api/io/status', { signal })
}

export function setOutput(id: string, value: boolean): Promise<IOStatus> {
  return requestJSON<IOStatus>(
    `/api/io/outputs/${encodeURIComponent(id)}`,
    jsonRequest('PUT', { value }),
  )
}

export function startChaser(
  outputs: string[],
  intervalMs: number,
  cycles: number,
): Promise<IOStatus> {
  return requestJSON<IOStatus>(
    '/api/io/chaser',
    jsonRequest('POST', { outputs, intervalMs, cycles }),
  )
}

export function stopChaser(): Promise<IOStatus> {
  return requestJSON<IOStatus>('/api/io/chaser', jsonRequest('DELETE'))
}

export function allOutputsOff(): Promise<IOStatus> {
  return requestJSON<IOStatus>('/api/io/all-off', jsonRequest('POST'))
}
