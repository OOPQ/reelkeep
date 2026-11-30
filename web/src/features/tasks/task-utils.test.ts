import { describe, expect, it } from 'vitest'
import { formatElapsed, phaseLabel, taskPercent, taskProgress } from './task-utils'
import type { Task } from './types'

function makeTask(patch: Partial<Task> = {}): Task {
  return {
    id: 'chart:current',
    kind: 'chart',
    title: '抓取榜单',
    state: 'running',
    progress: { done: 3, total: 16, percent: 18.75, indeterminate: false },
    ...patch,
  }
}

describe('task utils', () => {
  it('clamps percent and respects indeterminate', () => {
    expect(taskPercent(makeTask())).toBe(18.75)
    expect(taskPercent(makeTask({ progress: { done: 0, total: 0, percent: 120, indeterminate: false } }))).toBe(100)
    expect(taskPercent(makeTask({ progress: { done: 0, total: 0, percent: 0, indeterminate: true } }))).toBe(0)
  })

  it('marks running tasks without total as indeterminate', () => {
    const task = makeTask({ progress: { done: 0, total: 0, percent: 0, indeterminate: false } })
    expect(taskProgress(task).indeterminate).toBe(true)
    expect(taskProgress(makeTask({ state: 'succeeded' })).indeterminate).toBe(false)
  })

  it('formats phases and elapsed time', () => {
    expect(phaseLabel('covers')).toBe('补封面')
    expect(phaseLabel('unknown')).toBe('unknown')
    expect(formatElapsed(12)).toBe('12 秒')
    expect(formatElapsed(65)).toBe('1 分 5 秒')
    expect(formatElapsed(120)).toBe('2 分')
    expect(formatElapsed(0)).toBe('')
  })
})
