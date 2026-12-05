export type Todo = { id: number; title: string; completed: boolean; priority: number; createdAt: number }

const todoDate = new Intl.DateTimeFormat('en-GB', { timeZone: 'Asia/Jakarta', year: 'numeric', month: 'short', day: 'numeric' })

export function groupTodos(items: Todo[]) {
  const sorted = [...items].sort((a, b) => a.priority - b.priority || b.createdAt - a.createdAt || b.id - a.id)
  const groups: { priority: number; date: string; items: Todo[] }[] = []
  for (const item of sorted) {
    const date = item.createdAt ? todoDate.format(item.createdAt) : 'Tanpa tanggal'
    const last = groups.at(-1)
    if (last?.priority === item.priority && last.date === date) last.items.push(item)
    else groups.push({ priority: item.priority, date, items: [item] })
  }
  for (const group of groups) group.items.sort((a, b) => Number(a.completed) - Number(b.completed))
  return groups
}
