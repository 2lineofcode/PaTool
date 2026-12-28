import type { CompressionOptions } from '@/lib/compression'
import { builtinCompressionPresets } from './compression.ts'

export const workflowKinds = ['input', 'kiyo', 'compress', 'subtitle', 'mux'] as const
export type WorkflowKind = typeof workflowKinds[number] | 'sink'
export type WorkflowPort = 'video' | 'subtitle'
export type WorkflowSettings = {
  path?: string
  model?: string
  sensitivity?: string
  max1080?: boolean
  skipCheck?: boolean
  sampleStart?: number
  outputPolicy?: 'new' | 'overwrite' | 'ask'
  compression?: CompressionOptions
  language?: string
  mode?: string
  overwriteCompress?: boolean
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

export const defaultWorkflowSettings: Record<WorkflowKind, WorkflowSettings> = {
  input: {}, kiyo: { model: 'kiyo-ltx-v1.2', sensitivity: 'high', max1080: true, skipCheck: true },
  compress: { compression: builtinCompressionPresets[1].options },
  subtitle: { language: 'ja', mode: 'id' }, mux: { overwriteCompress: true }, sink: { folder: '.' },
}

export const defaultWorkflowPreset = 'complete'
export const workflowPresets = {
  complete: { label: 'Complete', steps: ['kiyo', 'compress', 'subtitle', 'mux'] },
  'ltx-only': { label: 'LTX only', steps: ['kiyo'] },
  'compress-only': { label: 'Compress only', steps: ['compress'] },
  blank: { label: 'Blank', steps: [] },
} as const

export function workflowPresetDefinition(preset: string): WorkflowDefinition | undefined {
  if (!Object.hasOwn(workflowPresets, preset)) return
  const { label, steps } = workflowPresets[preset as keyof typeof workflowPresets]
  const nodes: WorkflowNode[] = [
    { id: 'input-source', kind: 'input', position: { x: 0, y: 0 }, settings: {} },
    ...steps.map((kind, index) => ({
      id: kind, kind, position: { x: (index + 1) * 220, y: 0 },
      settings: kind === 'compress' ? { compression: {
        engine: 'gpu', container: 'mkv' as const, codec: 'av1', mode: 'bitrate',
        quality: 32, videoBitrate: 1800, resolution: 'original', fps: 0, audioBitrate: 64,
      } } : defaultWorkflowSettings[kind],
    })),
  ]
  const edges = nodes.slice(1).map((node, index): WorkflowEdge => ({
    source: nodes[index].id, target: node.id, port: 'video',
  }))
  if (preset === 'complete') edges.push({ source: 'subtitle', target: 'mux', port: 'subtitle' })
  return { name: label, nodes, edges }
}

export function newWorkflowURL(source: string, preset: string = defaultWorkflowPreset) {
  return `#pipeline?${new URLSearchParams({ new: '', source, preset })}`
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
  input: 'Input Source', kiyo: 'Kiyo / LTX', compress: 'Compress', subtitle: 'Subtitle', mux: 'Tanam Subtitle', sink: 'Sink Output',
}

export async function workflowRequest<T>(path = '', method = 'GET', data?: unknown, signal?: AbortSignal): Promise<T> {
  const response = await fetch('/api/workflows' + path, {
    method, cache: 'no-store', signal,
    ...(data === undefined ? {} : { headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(data) }),
  })
  if (!response.ok) throw new Error((await response.text()).trim() || 'Pipeline tidak bisa dimuat.')
  return response.json() as Promise<T>
}
