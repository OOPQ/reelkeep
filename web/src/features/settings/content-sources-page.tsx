import { Link, useSearchParams } from 'react-router-dom'
import { ArrowLeft } from 'lucide-react'
import { Badge } from '@/components/ui/badge'
import { SourcesPage } from '@/features/sources/sources-page'

export function ContentSourcesPage() {
  const [searchParams] = useSearchParams()
  const initialView = searchParams.get('sub') === 'platforms' ? 'platforms' : 'sources'
  return (
    <div className="flex flex-col gap-3 p-4">
      <div className="flex flex-wrap items-start justify-between gap-3 rounded-[12px] border border-[color:var(--border)] bg-[color:var(--surface)] px-3.5 py-3">
        <div>
          <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">SETTINGS</div>
          <div className="mt-0.5 text-[15px] font-semibold">内容源</div>
          <div className="mt-1 text-[10px] text-[color:var(--muted)]">
            平台、内置解析器、外部源和 Extractor 都集中在这里；日常抓取去「榜单」。
          </div>
        </div>
        <div className="flex items-center gap-2">
          <Badge tone="muted">全局配置</Badge>
          <Link
            to="/settings"
            className="inline-flex h-8 items-center gap-1 rounded-[9px] border border-[color:var(--border)] px-2.5 text-[10px] text-[color:var(--muted)] hover:bg-[color:var(--surface-2)]"
          >
            <ArrowLeft className="size-3.5" /> 返回设置
          </Link>
        </div>
      </div>

      <SourcesPage initialView={initialView} embedded />
    </div>
  )
}
