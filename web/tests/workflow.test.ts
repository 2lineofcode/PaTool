import assert from 'node:assert/strict'
import { workflowProcessingTime } from '../src/lib/workflow.ts'
import type { WorkflowKind, WorkflowRun } from '../src/lib/workflow.ts'

const run: WorkflowRun = {
  status: 'done', startedAt: 1000, finishedAt: 90000,
  definition: {
    name: 'Sample',
    nodes: (['input', 'kiyo', 'compress', 'subtitle', 'sink'] as WorkflowKind[])
      .map(kind => ({ id: kind, kind, settings: {}, position: { x: 0, y: 0 } })),
    edges: [],
  },
  steps: {
    input: { status: 'done', startedAt: 1000, finishedAt: 2000 },
    kiyo: { status: 'done', startedAt: 40000, finishedAt: 42000 },
    compress: { status: 'done', startedAt: 50000, finishedAt: 53000 },
    subtitle: { status: 'done', startedAt: 60000, finishedAt: 64000 },
    sink: { status: 'done', startedAt: 65000, finishedAt: 66000 },
  },
}

assert.deepEqual(workflowProcessingTime(run), { completedMs: 9000, activeStartedAt: undefined })
assert.deepEqual(workflowProcessingTime({ ...run, target: 'subtitle' }), { completedMs: 4000, activeStartedAt: undefined })
assert.equal(workflowProcessingTime({ ...run, steps: { ...run.steps, kiyo: { status: 'done' } } }), undefined)

const running: WorkflowRun = { ...run, status: 'running', steps: { ...run.steps } }
running.steps.subtitle = { status: 'running', jobStatus: 'QUEUED' }
assert.deepEqual(workflowProcessingTime(running), { completedMs: 5000, activeStartedAt: undefined })
running.steps.subtitle = { status: 'running', jobStatus: 'processing', startedAt: 80000 }
assert.deepEqual(workflowProcessingTime(running), { completedMs: 5000, activeStartedAt: 80000 })

const failed: WorkflowRun = { ...run, status: 'failed', steps: { ...run.steps } }
failed.steps.subtitle = { status: 'failed', startedAt: 75000, finishedAt: 78000 }
assert.deepEqual(workflowProcessingTime(failed), { completedMs: 8000, activeStartedAt: undefined })
failed.steps.subtitle = { status: 'failed' }
assert.deepEqual(workflowProcessingTime(failed), { completedMs: 5000, activeStartedAt: undefined })
assert.deepEqual(workflowProcessingTime({ ...failed, target: 'subtitle' }), { completedMs: undefined, activeStartedAt: undefined })
