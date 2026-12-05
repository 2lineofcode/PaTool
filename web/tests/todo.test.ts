import assert from 'node:assert/strict'
import { groupTodos, type Todo } from '../src/lib/todo.ts'

const task = (id: number, priority: number, utc: string, completed = false): Todo => ({ id, title: `Task ${id}`, priority, completed, createdAt: utc ? Date.parse(utc) : 0 })

const groups = groupTodos([
  task(1, 3, ''),
  task(2, 5, '2026-12-06T10:00:00Z'),
  task(3, 0, '2026-12-04T18:00:00Z'),
  task(4, 0, '2026-12-05T13:00:00Z', true),
  task(5, 0, '2026-12-04T16:59:00Z'),
])
assert.deepEqual(groups.map(({ priority, date, items }) => [priority, date, items.map(item => item.id)]), [
  [0, '5 Dec 2026', [3, 4]],
  [0, '4 Dec 2026', [5]],
  [3, 'Tanpa tanggal', [1]],
  [5, '6 Dec 2026', [2]],
])
