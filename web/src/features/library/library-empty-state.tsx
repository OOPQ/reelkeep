import { useNavigate } from 'react-router-dom'
import { BarChart3, FileVideo, Link2, Search } from 'lucide-react'
import { Button } from '@/components/ui/button'

type Props = {
  hasData: boolean
  hasFilters: boolean
  scope: '合集' | '标签' | null
  onClear: () => void
}

export function LibraryEmptyState({ hasData, hasFilters, scope, onClear }: Props) {
  const navigate = useNavigate()

  if (!hasData) {
    return (
      <div className="grid min-h-[360px] place-items-center rounded-card border border-border bg-surface p-6">
        <div className="w-full max-w-[720px] text-center">
          <div className="mx-auto grid size-11 place-items-center rounded-full border border-border text-primary">
            <FileVideo className="size-5" />
          </div>
          <h2 className="mt-3 text-title">媒体库还是空的</h2>
          <p className="mx-auto mt-1 max-w-[440px] text-meta leading-5 text-subtle">
            先导入已有视频，或从链接/榜单抓取新内容。入库后可以在这里预览、分类和播放。
          </p>

          <div className="mt-5 grid gap-2 text-left sm:grid-cols-3">
            {[
              ['1', '获取内容', '导入本地视频、粘贴链接，或从榜单抓取。'],
              ['2', '确认入库', '在采集箱确认要保留的条目，需要时加入下载队列。'],
              ['3', '在媒体库使用', '预览、收藏、评分，或加入合集和标签。'],
            ].map(([step, title, description]) => (
              <div key={step} className="rounded-control border border-border bg-surface-2 px-3 py-2.5">
                <div className="flex items-center gap-2">
                  <span className="grid size-5 place-items-center rounded-full bg-primary-soft text-meta font-medium text-primary">{step}</span>
                  <span className="text-caption font-medium">{title}</span>
                </div>
                <p className="mt-1 text-meta leading-5 text-subtle">{description}</p>
              </div>
            ))}
          </div>

          <div className="mt-4 flex flex-wrap justify-center gap-1.5">
            <Button size="sm" onClick={() => navigate('/acquire?mode=local')}>
              <FileVideo className="size-3.5" /> 导入本地视频
            </Button>
            <Button size="sm" variant="outline" onClick={() => navigate('/acquire?mode=link')}>
              <Link2 className="size-3.5" /> 粘贴链接
            </Button>
            <Button size="sm" variant="ghost" onClick={() => navigate('/acquire')}>
              <BarChart3 className="size-3.5" /> 浏览榜单
            </Button>
          </div>
        </div>
      </div>
    )
  }

  if (hasFilters) {
    return (
      <div className="grid min-h-[280px] place-items-center rounded-card border border-border bg-surface p-6">
        <div className="max-w-[420px] text-center">
          <div className="mx-auto grid size-10 place-items-center rounded-full border border-border text-subtle">
            <Search className="size-4" />
          </div>
          <h2 className="mt-2 text-body font-medium">{scope ? `这个${scope}还没有内容` : '没有匹配的条目'}</h2>
          <p className="mt-1 text-meta leading-5 text-subtle">
            {scope ? '可以清除范围查看全部内容，或先把条目加入这里。' : '当前搜索或筛选条件没有结果，清除后再试。'}
          </p>
          <div className="mt-3 flex flex-wrap justify-center gap-1.5">
            <Button size="sm" onClick={onClear}>清除筛选</Button>
            <Button size="sm" variant="outline" onClick={() => navigate('/acquire')}>去获取数据</Button>
          </div>
        </div>
      </div>
    )
  }

  return (
    <div className="grid min-h-[240px] place-items-center rounded-card border border-border bg-surface p-6">
      <div className="max-w-[420px] text-center">
        <h2 className="text-body font-medium">暂时没有可显示的条目</h2>
        <p className="mt-1 text-meta leading-5 text-subtle">可以刷新，或去获取页导入新的内容。</p>
        <div className="mt-3 flex justify-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => navigate('/acquire')}>去获取数据</Button>
        </div>
      </div>
    </div>
  )
}
