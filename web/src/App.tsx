import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { Toaster } from 'sonner'
import { TooltipProvider } from '@/components/ui/tooltip'
import { ConfirmDialog } from '@/components/confirm-dialog'
import { useUiStore } from '@/store/ui'
import { AppShell, PlaceholderPage } from '@/components/app-shell'
import { LibraryPage } from '@/features/library/library-page'
import { HistoryPage } from '@/features/history/history-page'
import { DedupePage } from '@/features/dedupe/dedupe-page'
import { HealthPage } from '@/features/health/health-page'
import { InboxPage } from '@/features/inbox/inbox-page'
import { QueuePage } from '@/features/queue/queue-page'
import { CollectionsPage } from '@/features/collections/collections-page'
import { TagsPage } from '@/features/collections/tags-page'
import { SettingsPage } from '@/features/settings/settings-page'
import { BinPage } from '@/features/bin/bin-page'
import { SourcesPage } from '@/features/sources/sources-page'
import { ChartsPage } from '@/features/charts/charts-page'
import { PlatformsPage } from '@/features/platforms/platforms-page'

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

export default function App() {
  return (
    <QueryClientProvider client={queryClient}>
      <TooltipProvider delayDuration={220}>
        <BrowserRouter basename={import.meta.env.BASE_URL.replace(/\/$/, '') || undefined}>
          <Routes>
            <Route element={<AppShell />}>
              <Route path="history" element={<HistoryPage />} />
              <Route index element={<LibraryPage />} />
              <Route path="queue" element={<QueuePage />} />
              <Route path="charts" element={<ChartsPage />} />
              <Route path="platforms" element={<PlatformsPage />} />
        <Route path="inbox" element={<InboxPage />} />
              <Route path="collections" element={<CollectionsPage />} />
              <Route path="collections/:id" element={<CollectionsPage />} />
              <Route path="tags" element={<TagsPage />} />
              <Route path="dedupe" element={<DedupePage />} />
        <Route path="health" element={<HealthPage />} />
              <Route path="bin" element={<BinPage />} />
              <Route path="sources" element={<SourcesPage />} />
              <Route path="settings" element={<SettingsPage />} />
              <Route path="*" element={<Navigate to="/" replace />} />
            </Route>
          </Routes>
        </BrowserRouter>
        <ConfirmDialog />
        <ToasterHost />
      </TooltipProvider>
    </QueryClientProvider>
  )
}
