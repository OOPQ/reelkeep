import * as React from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { toast } from 'sonner'
import { post } from '@/lib/api'
import { Dialog, DialogContent } from '@/components/ui/dialog'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { TaxonomyChoiceList } from '@/features/taxonomy/taxonomy-picker'
import type { TaxonomyChoice } from '@/features/taxonomy/taxonomy-utils'

type Collection = TaxonomyChoice & { has?: boolean }

export function CollectionPicker({
  open,
  tokens,
  onOpenChange,
}: {
  open: boolean
  tokens: string[]
  onOpenChange: (open: boolean) => void
}) {
  const qc = useQueryClient()
  const [query, setQuery] = React.useState('')
  const [busy, setBusy] = React.useState<number | null>(null)
  const [creating, setCreating] = React.useState(false)

  const { data, isLoading } = useQuery<{ items: Collection[] }>({
    queryKey: ['collections'],
    queryFn: async () => {
      const res = await fetch('/api/collections', { cache: 'no-store' })
      if (!res.ok) throw new Error('读取合集失败')
      return res.json()
    },
    enabled: open,
    staleTime: 5_000,
  })

  const after = () => {
    qc.invalidateQueries({ queryKey: ['collections'] })
    qc.invalidateQueries({ queryKey: ['state'] })
    qc.invalidateQueries({ queryKey: ['library-rows'] })
    onOpenChange(false)
  }

  const add = async (item: Collection) => {
    if (item.has) return
    setBusy(item.id)
    try {
      const r = await post<{ ok: boolean; error?: string }>('/api/collections', { action: 'add', id: item.id, tokens })
      if (!r.ok) throw new Error(r.error || '加入失败')
      toast.success('已加入合集')
      after()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setBusy(null)
    }
  }

  const create = async (name: string) => {
    setCreating(true)
    try {
      const r = await post<{ ok: boolean; id?: number; existing?: boolean; error?: string }>('/api/collections', {
        action: 'create',
        name,
        tokens,
      })
      if (!r.ok || !r.id) throw new Error(r.error || '新建失败')
      toast.success(r.existing ? '已加入已有合集' : '已新建并加入合集')
      after()
    } catch (e) {
      toast.error((e as Error).message)
    } finally {
      setCreating(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent
        title="加入合集"
        description={`已选 ${tokens.length} 条`}
        size="sm"
        footer={
          <div className="flex w-full items-center justify-between gap-2">
            <span className="text-meta text-subtle">按使用次数排序，可搜索或直接新建</span>
            <Button size="sm" variant="outline" onClick={() => onOpenChange(false)}>关闭</Button>
          </div>
        }
      >
        <div className="p-2">
          {isLoading ? (
            <div className="space-y-2 p-2">
              {Array.from({ length: 4 }, (_, i) => <Skeleton key={i} className="h-9 rounded-lg" />)}
            </div>
          ) : (
            <TaxonomyChoiceList
              kind="collection"
              items={data?.items || []}
              query={query}
              onQuery={setQuery}
              onToggle={item => void add(item)}
              onCreate={create}
              busyId={busy}
              creating={creating}
              autoFocus
            />
          )}
        </div>
      </DialogContent>
    </Dialog>
  )
}
