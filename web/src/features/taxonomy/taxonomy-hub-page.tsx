import { useLocation, useNavigate, useSearchParams } from 'react-router-dom'
import { Layers, Tags } from 'lucide-react'
import { Page, PageHeader } from '@/components/layout/page'
import { SegmentedControl } from '@/components/layout/toolbar'
import { TaxonomyManager } from './taxonomy-page'

type TaxonomyKind = 'collection' | 'tag'

export function TaxonomyHubPage() {
  const { pathname } = useLocation()
  const [params] = useSearchParams()
  const navigate = useNavigate()
  const kind: TaxonomyKind = pathname.startsWith('/tags') ? 'tag' : 'collection'

  const switchKind = (next: TaxonomyKind) => {
    const query = params.toString()
    navigate({
      pathname: next === 'tag' ? '/tags' : '/collections',
      search: query ? `?${query}` : '',
    })
  }

  return (
    <Page>
      <PageHeader
        title="分类"
        description="合集和标签统一维护；点击条目进入媒体库筛选对应内容。"
        actions={
          <SegmentedControl
            value={kind}
            items={[
              { value: 'collection' as const, label: '合集', icon: Layers },
              { value: 'tag' as const, label: '标签', icon: Tags },
            ]}
            onChange={value => switchKind(value as TaxonomyKind)}
            ariaLabel="分类类型"
          />
        }
      />
      <TaxonomyManager kind={kind} />
    </Page>
  )
}
