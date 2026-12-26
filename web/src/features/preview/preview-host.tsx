import * as React from 'react'
import type { DownloadItem, MediaConfig, Row } from '@/types'
import { useLibraryActions } from '@/features/library/use-library-actions'
import { usePreview } from '@/features/preview/preview-provider'

const PreviewDialog = React.lazy(() => import('@/features/library/preview-dialog').then(m => ({ default: m.PreviewDialog })))

export function PreviewHost({
  rows,
  downloadItems,
  media,
  playerVolume,
  playerMuted,
  playerPlayMode,
}: {
  rows: Row[]
  downloadItems: DownloadItem[]
  media?: MediaConfig
  playerVolume?: number
  playerMuted?: boolean
  playerPlayMode?: string
}) {
  const { session, navigate, close, removeRow } = usePreview()
  const actions = useLibraryActions()
  const resolvedRows = React.useMemo(() => {
    if (!session) return []
    const latest = new Map(rows.map(row => [row.token, row]))
    return session.rows.map(row => latest.get(row.token) || row)
  }, [rows, session])
  const token = session?.token || null
  const downloadItem = token ? downloadItems.find(item => item.token === token) : undefined
  if (!session || !token) return null
  return (
    <React.Suspense fallback={null}>
      <PreviewDialog
        rows={resolvedRows}
        token={token}
        autoplay={session.autoplay}
        media={media}
        downloadItem={downloadItem}
        playerVolume={playerVolume}
        playerMuted={playerMuted}
        playerPlayMode={playerPlayMode}
        onClose={close}
        onNavigate={navigate}
        onFav={row => actions.fav([row.token], row.fav !== '1')}
        onRemoveRow={removeRow}
      />
    </React.Suspense>
  )
}
