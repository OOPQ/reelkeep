import { create } from 'zustand'
import type { Task } from './types'

type ClientTaskState = {
  tasks: Task[]
  upsert: (task: Task) => void
  remove: (id: string) => void
}

/** 前端发起的短任务（目前用于链接预览），与后端 /api/tasks 合并展示。 */
export const useClientTasks = create<ClientTaskState>(set => ({
  tasks: [],
  upsert: task => set(state => ({
    tasks: [task, ...state.tasks.filter(item => item.id !== task.id)],
  })),
  remove: id => set(state => ({ tasks: state.tasks.filter(item => item.id !== id) })),
}))
