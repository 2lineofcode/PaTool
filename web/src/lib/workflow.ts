import type { CompressionOptions } from '@/lib/compression'

export const workflowKinds = ['input', 'kiyo', 'compress', 'subtitle'] as const
export type WorkflowKind = typeof workflowKinds[number] | 'sink'
export type WorkflowPort = 'video' | 'subtitle'
export type WorkflowSettings = {
  path?: string
  model?: string
  sensitivity?: string
  max1080?: boolean
  compression?: CompressionOptions
  language?: string
  mode?: string
  folder?: string
  name?: string
}
export type WorkflowNode = {
  id: string
  kind: WorkflowKind
  position: { x: number; y: number }
  settings: WorkflowSettings
}
export type WorkflowEdge = { source: string; target: string; port: WorkflowPort }
export type WorkflowDefinition = { name: string; nodes: WorkflowNode[]; edges: WorkflowEdge[] }
export type WorkflowStep = {
  status: 'submitting' | 'running' | 'done' | 'failed' | 'blocked'
  jobId?: string
  startedAt?: number
  finishedAt?: number
  jobStatus?: string
  phase?: string
  progress?: number
  video?: string
  subtitle?: string
  englishSubtitle?: string
  outputs?: string[]
  error?: string
}
export type WorkflowRun = {
  status: 'running' | 'done' | 'failed' | 'blocked'
  target?: string
  definition: WorkflowDefinition
  steps: Record<string, WorkflowStep>
  startedAt: number
  finishedAt?: number
  failedNode?: string
  outputs?: string[]
}
export type WorkflowRecord = { id: string; version: number; definition: WorkflowDefinition; run?: WorkflowRun }

export function workflowPresets(records: WorkflowRecord[]) {
  return records.filter(({ definition: { nodes } }) => nodes?.some(node => node.kind === 'input') &&
    nodes.some(node => node.kind === 'kiyo' || node.kind === 'compress' || node.kind === 'subtitle'))
}

export function newWorkflowURL(source: string, preset: string) {
  return `#pipeline?${new URLSearchParams({ new: '', source, ...(preset ? { preset } : {}) })}`
}

export function workflowRunNodes(run: WorkflowRun) {
  return run.target ? run.definition.nodes.filter(node => node.id === run.target) : run.definition.nodes
}

export const workflowStatus = { running: 'Berjalan', done: 'Selesai', failed: 'Gagal', blocked: 'Perlu dicek', submitting: 'Mengirim' }
export function workflowStepActive(step?: WorkflowStep) {
  return (step?.status === 'running' || step?.status === 'submitting') && step.jobStatus?.toLowerCase() !== 'queued'
}

export function workflowProcessingTime(run: WorkflowRun) {
  let completedMs: number | undefined
  let activeStartedAt: number | undefined
  for (const node of workflowRunNodes(run)) {
    if (node.kind === 'input' || node.kind === 'sink') continue
    const step = run.steps[node.id]
    const startedAt = step?.startedAt
    if (step?.status === 'done' || step?.status === 'failed') {
      if (!startedAt || step.finishedAt == null || step.finishedAt < startedAt) {
        if (step.status === 'done') return
        continue
      }
      completedMs = (completedMs ?? 0) + step.finishedAt - startedAt
    } else if (run.status === 'running' && startedAt && step?.finishedAt == null && workflowStepActive(step)) {
      activeStartedAt = startedAt
    }
  }
  return { completedMs, activeStartedAt }
}

export const workflowLabels: Record<WorkflowKind, string> = {
  input: 'Input Source', kiyo: 'Kiyo / LTX', compress: 'Compress', subtitle: 'Subtitle', sink: 'Sink Output',
}

export async function workflowRequest<T>(path = '', method = 'GET', data?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch('/api/workflows' + path, {
    method, cache: 'no-store', signal,
    ...(data === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) }),
  })
  if (!response.ok) throw new Error((await response.text()).trim() || 'Pipeline tidak bisa dimuat.')
  return response.json() as Promise<T>
}
