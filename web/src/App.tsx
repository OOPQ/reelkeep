import * as React from 'react'
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Route, Routes, useParams } from 'react-router-dom'
import { Toaster } from 'sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { useUiStore } from '@/store/ui'
import { useAppState } from '@/features/use-app-state'
import { AppShell } from '@/components/app-shell'
import { PreviewProvider } from '@/features/preview/preview-provider'
import { PreviewHost } from '@/features/preview/preview-host'
import { ToolSetupBanner, ToolSettingsCard } from '@/features/tools/tool-status'

const LibraryPage = React.lazy(() => import('@/features/library/library-page').then(m => ({ default: m.LibraryPage })))
const HistoryPage = React.lazy(() => import('@/features/history/history-page').then(m => ({ default: m.HistoryPage })))
const MaintenancePage = React.lazy(() => import('@/features/maintenance/maintenance-page').then(m => ({ default: m.MaintenancePage })))
const InboxPage = React.lazy(() => import('@/features/inbox/inbox-page').then(m => ({ default: m.InboxPage })))
const QueuePage = React.lazy(() => import('@/features/queue/queue-page').then(m => ({ default: m.QueuePage })))
const TaxonomyHubPage = React.lazy(() => import('@/features/taxonomy/taxonomy-hub-page').then(m => ({ default: m.TaxonomyHubPage })))
const SettingsPage = React.lazy(() => import('@/features/settings/settings-page').then(m => ({ default: m.SettingsPage })))
const BinPage = React.lazy(() => import('@/features/bin/bin-page').then(m => ({ default: m.BinPage })))
const AcquirePage = React.lazy(() => import('@/features/acquire/acquire-page').then(m => ({ default: m.AcquirePage })))
const DiagnosticsPage = React.lazy(() => import('@/features/diagnostics/diagnostics-page').then(m => ({ default: m.DiagnosticsPage })))
const ChartsPage = React.lazy(() => import('@/features/charts/charts-page').then(m => ({ default: m.ChartsPage })))
const DedupePage = React.lazy(() => import('@/features/dedupe/dedupe-page').then(m => ({ default: m.DedupePage })))
const HealthPage = React.lazy(() => import('@/features/health/health-page').then(m => ({ default: m.HealthPage })))

const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      retry: 1,
      refetchOnWindowFocus: false,
    },
  },
})

function ToasterHost() {
  const theme = useUiStore(s => s.theme)
  return <Toaster theme={theme === 'light' ? 'light' : 'dark'} position="top-right" richColors closeButton />
}

function CollectionRedirect() {
  const { id } = useParams()
  return <Navigate to={id ? `/?collection=${encodeURIComponent(id)}` : '/collections'} replace />
}

function ShellPreviewHost() {
  const { data } = useAppState()
  return (
    <PreviewHost
      rows={data?.rows || []}
      downloadItems={data?.download?.items || []}
      media={data?.media}
      playerVolume={data?.settings?.playerVolume}
      playerMuted={data?.settings?.playerMuted}
      playerPlayMode={data?.settings?.playerPlayMode}
    />
  )
}

function MaintenancePanels() {
  return {
    dedupe: <React.Suspense fallback={null}><DedupePage /></React.Suspense>,
    health: <React.Suspense fallback={null}><HealthPage /></React.Suspense>,
    tools: <ToolSettingsCard />,
  }
}

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <TooltipProvider delayDuration={220}>
        <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/$/, '') || undefined}>
          <PreviewProvider>
            <AppShell banner={<ToolSetupBanner />} previewHost={<ShellPreviewHost />}>
              <Routes>
                <Route path="history" element={<HistoryPage />} />
                <Route index element={<LibraryPage />} />
                <Route path="library" element={<LibraryPage />} />
                <Route path="queue" element={<QueuePage />} />
                <Route path="manage" element={<Navigate to="/settings" replace />} />
                <Route path="sources" element={<Navigate to="/settings" replace />} />
                <Route path="platforms" element={<Navigate to="/acquire?mode=chart" replace />} />
                <Route path="acquire" element={
                  <AcquirePage chartsSlot={<React.Suspense fallback={null}><ChartsPage embedded /></React.Suspense>} />
                } />
                <Route path="charts" element={
                  <AcquirePage chartsSlot={<React.Suspense fallback={null}><ChartsPage embedded /></React.Suspense>} />
                } />
                <Route path="inbox" element={<InboxPage />} />
                <Route path="collections" element={<TaxonomyHubPage />} />
                <Route path="collections/:id" element={<CollectionRedirect />} />
                <Route path="tags" element={<TaxonomyHubPage />} />
                <Route path="dedupe" element={<Navigate to="/maintenance?tab=dedupe" replace />} />
                <Route path="health" element={<Navigate to="/maintenance?tab=health" replace />} />
                <Route path="maintenance" element={<MaintenancePage panels={MaintenancePanels()} />} />
                <Route path="diagnostics" element={<DiagnosticsPage />} />
                <Route path="bin" element={<BinPage />} />
                <Route path="settings" element={<SettingsPage />} />
                <Route path="*" element={<Navigate to="/" replace />} />
              </Routes>
            </AppShell>
          </PreviewProvider>
        </BrowserRouter>
        <ConfirmDialog />
        <ToasterHost />
      </TooltipProvider>
    </QueryClientProvider>
  )
}
