import * as React from 'react'
import { useSearchParams } from 'react-router-dom'
import { BarChart3, FileVideo, Link2 } from 'lucide-react'
import { Page, PageBody, PageHeader, PageToolbar } from '@/components/layout/page'
import { SegmentedControl } from '@/components/layout/toolbar'
import { useAppState } from '@/features/use-app-state'
import { LinkScrapeDialog, ScrapeDialog } from '@/features/acquire/scrape-dialog'

const ChartsPage = React.lazy(() => import('@/features/charts/charts-page').then(m => ({ default: m.ChartsPage })))

type Mode = 'chart' | 'link' | 'local'

export function AcquirePage() {
  const [searchParams, setSearchParams] = useSearchParams()
  const { data } = useAppState()
  const raw = searchParams.get('mode')
  const mode: Mode = raw === 'link' || raw === 'local' ? raw : 'chart'

  const setMode = (next: Mode) => {
    setSearchParams(previous => {
      const params = new URLSearchParams(previous)
      if (next === 'chart') params.delete('mode')
      else params.set('mode', next)
      return params
    }, { replace: true })
  }

  return (
    <Page>
      <PageHeader
        title="获取数据"
        meta={<span>{mode === 'chart' ? '管理榜单并抓取' : mode === 'link' ? '粘贴链接，预览后入库' : '扫描本地文件夹并入库'}</span>}
      />
      <PageToolbar>
        <SegmentedControl
          value={mode}
          items={[
            { value: 'chart' as const, label: '榜单', icon: BarChart3 },
            { value: 'link' as const, label: '链接', icon: Link2 },
            { value: 'local' as const, label: '本地视频', icon: FileVideo },
          ]}
          onChange={setMode}
          ariaLabel="获取数据方式"
        />
      </PageToolbar>

      <PageBody scroll={mode !== 'chart'} className={mode === 'chart' ? 'px-0 pb-0' : undefined}>
        <div className={mode === 'chart' ? 'h-full' : 'hidden'}>
          <React.Suspense fallback={null}>
            <ChartsPage embedded />
          </React.Suspense>
        </div>
        <div className={mode === 'link' ? 'block' : 'hidden'}>
          <LinkScrapeDialog inline open onOpenChange={() => {}} />
        </div>
        <div className={mode === 'local' ? 'block' : 'hidden'}>
          <ScrapeDialog inline open onOpenChange={() => {}} initialMode="local" catalog={data?.sourceCatalog || []} />
        </div>
      </PageBody>
    </Page>
  )
}
