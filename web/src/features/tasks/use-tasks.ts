import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { getJSON } from '@/lib/api'
import type { TasksResponse } from './types'

export function useTasks() {
  const qc = useQueryClient()
  const [fallback, setFallback] = React.useState(false)

  const query = useQuery<TasksResponse>({
    queryKey: ['tasks'],
    queryFn: ({ signal }) => getJSON<TasksResponse>('/api/tasks?active=1', signal),
    refetchInterval: fallback ? 5000 : false,
    staleTime: 500,
    retry: false,
    refetchOnWindowFocus: true,
  })

  React.useEffect(() => {
    if (typeof EventSource === 'undefined') {
      setFallback(true)
      return
    }
    const source = new EventSource('/api/tasks/events?active=1')
    const onTasks = (event: MessageEvent<string>) => {
      try {
        const next = JSON.parse(event.data) as TasksResponse
        qc.setQueryData(['tasks'], next)
      } catch {
        // 忽略坏事件，继续等下一次推送
      }
    }
    source.addEventListener('tasks', onTasks as EventListener)
    source.onerror = () => {
      setFallback(true)
      source.close()
    }
    return () => {
      source.removeEventListener('tasks', onTasks as EventListener)
      source.close()
    }
  }, [qc])

  return query
}
