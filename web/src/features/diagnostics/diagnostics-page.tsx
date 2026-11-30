import * as React from 'react'
import { useQuery } from '@tanstack/react-query'
import { Activity, Download, Plug, RefreshCw, Server, ShieldCheck, Terminal } from 'lucide-react'
import { getJSON } from '@/lib/api'
import { cn, formatBytes, formatCount } from '@/lib/utils'
import { Badge } from '@/components/ui/badge'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Select } from '@/components/ui/select'

type LogEntry = {
  time?: string
  at?: string
  level?: string
  kind?: string
  message?: string
  requestId?: string
  fields?: Record<string, unknown>
}

type Providers = {
  ok: boolean
  ytdlp: {
    available: boolean
    version?: string
    path?: string
    jsRuntime?: string
    cookiesSet?: boolean
    error?: string
  }
  listSources?: Array<{ key: string; name: string; tier?: string }>
}

type Diagnostics = {
  ok: boolean
  generatedAt: string
  app: { version: string; api: number; schemaVersion: number; goos: string; goarch: string; desktop: boolean; uptimeMinutes: number }
  project: { root: string; data: string; media: string; logs: string }
  db: { path: string; bytes: number; walBytes: number }
  media: { mediaPort: number; coverPort: number; proxy: string }
  tasks: { active: number }
  metrics: {
    total?: number
    avgMs?: number
    maxMs?: number
    maxPath?: string
    uptime?: number
    slow?: Array<{ t?: string; path?: string; ms?: number; requestId?: string }>
    clientErrors?: Array<{ t?: string; msg?: string; url?: string; requestId?: string }>
  }
  logs: LogEntry[]
}

const LEVELS = [
  { value: 'all', label: '全部级别' },
  { value: 'info', label: 'info' },
  { value: 'warn', label: 'warn' },
  { value: 'error', label: 'error' },
]

function levelTone(level?: string): 'ok' | 'bad' | 'muted' {
  if (level === 'error') return 'bad'
  if (level === 'warn') return 'muted'
  return 'ok'
}

export function DiagnosticsPage() {
  const [level, setLevel] = React.useState('all')
  const query = useQuery<Diagnostics>({
    queryKey: ['diagnostics'],
    queryFn: () => getJSON('/api/diagnostics'),
    refetchInterval: 5000,
  })
  const update = useQuery<{ current: string; canRollback: boolean; reason: string; signatureConfigured: boolean; signatureRequired: boolean; previous?: { version?: string }; lastUpdate?: { signed?: boolean; signatureError?: string } }>({
    queryKey: ['update-status'],
    queryFn: () => getJSON('/api/update/status'),
    refetchInterval: false,
  })
  const providers = useQuery<Providers>({
    queryKey: ['providers'],
    queryFn: () => getJSON('/api/providers'),
    refetchInterval: 30_000,
  })
  const data = query.data
  const logs = (data?.logs || []).filter(entry => level === 'all' || entry.level === level)

  return (
    <div className="space-y-3 p-4">
      <div className="flex items-center justify-between gap-2">
        <div>
          <div className="text-[10px] tracking-[.9px] text-[color:var(--subtle)]">DIAGNOSTICS</div>
          <h2 className="text-[17px] font-semibold">诊断</h2>
        </div>
        <div className="flex items-center gap-1.5">
          <Button size="sm" variant="outline" onClick={() => void query.refetch()} disabled={query.isFetching}>
            <RefreshCw className={cn('size-3.5', query.isFetching && 'animate-spin')} /> 刷新
          </Button>
          <Button size="sm" variant="outline" asChild>
            <a href="/api/diagnostics/export"><Download className="size-3.5" /> 导出 JSON</a>
          </Button>
        </div>
      </div>

      <div className="grid gap-3 min-[900px]:grid-cols-3">
        <Card className="p-4 min-[900px]:col-span-2">
          <div className="flex items-center gap-2"><Server className="size-3.5 text-[color:var(--primary-2)]" /><span className="text-[11.5px] font-medium">系统</span></div>
          <div className="mt-3 grid grid-cols-2 gap-2 text-[9.5px] min-[700px]:grid-cols-4">
            <Info label="版本" value={data?.app.version || '—'} />
            <Info label="API / schema" value={data ? `v${data.app.api} / v${data.app.schemaVersion}` : '—'} />
            <Info label="平台" value={data ? `${data.app.goos}/${data.app.goarch}` : '—'} />
            <Info label="运行时长" value={data ? `${data.app.uptimeMinutes} 分钟` : '—'} />
            <Info label="数据库" value={formatBytes((data?.db.bytes || 0) + (data?.db.walBytes || 0))} />
            <Info label="活跃任务" value={String(data?.tasks.active ?? 0)} />
            <Info label="媒体端口" value={String(data?.media.mediaPort || '—')} />
            <Info label="封面端口" value={String(data?.media.coverPort || '—')} />
          </div>
          <div className="mt-3 space-y-1 border-t border-[color:var(--border)] pt-2 text-[9px] text-[color:var(--subtle)]">
            <div className="truncate">项目：{data?.project.root || '—'}</div>
            <div className="truncate">日志：{data?.project.logs || '—'}</div>
          </div>
        </Card>

        <Card className="p-4">
          <div className="flex items-center gap-2"><Activity className="size-3.5 text-[color:var(--primary-2)]" /><span className="text-[11.5px] font-medium">请求指标</span></div>
          <div className="mt-3 grid grid-cols-2 gap-2">
            <Info label="请求" value={formatCount(data?.metrics.total || 0)} />
            <Info label="平均" value={`${data?.metrics.avgMs ?? 0} ms`} />
            <Info label="最慢" value={`${data?.metrics.maxMs ?? 0} ms`} />
            <Info label="客户端错误" value={String(data?.metrics.clientErrors?.length || 0)} />
          </div>
          <div className="mt-2 truncate text-[9px] text-[color:var(--subtle)]">最慢：{data?.metrics.maxPath || '—'}</div>
          {data?.metrics.slow?.length ? (
            <div className="mt-2 max-h-[110px] space-y-1 overflow-auto">
              {data.metrics.slow.slice(0, 8).map((s, i) => (
                <div key={i} className="flex justify-between gap-2 text-[9px] text-[color:var(--warning)]">
                  <span className="truncate">{s.path || '—'}</span><span>{s.ms || 0} ms</span>
                </div>
              ))}
            </div>
          ) : null}
        </Card>
      </div>

      <Card className="p-4">
        <div className="flex items-center gap-2"><Plug className="size-3.5 text-[color:var(--primary-2)]" /><span className="text-[11.5px] font-medium">解析引擎</span></div>
        <div className="mt-3 grid grid-cols-2 gap-2 min-[700px]:grid-cols-4">
          <Info label="yt-dlp" value={providers.data?.ytdlp.available ? '可用' : '未安装'} />
          <Info label="版本" value={providers.data?.ytdlp.version || '—'} />
          <Info label="JS runtime" value={providers.data?.ytdlp.jsRuntime?.split(':')[0] || '—'} />
          <Info label="列表源" value={String(providers.data?.listSources?.length || 0)} />
        </div>
        {providers.data?.ytdlp.error ? (
          <div className="mt-2 text-[9px] text-[color:var(--danger)]">{providers.data.ytdlp.error}</div>
        ) : null}
      </Card>

      <Card className="p-4">
        <div className="flex items-center gap-2"><ShieldCheck className="size-3.5 text-[color:var(--primary-2)]" /><span className="text-[11.5px] font-medium">更新</span></div>
        <div className="mt-3 grid grid-cols-2 gap-2 min-[700px]:grid-cols-4">
          <Info label="当前版本" value={update.data?.current || '—'} />
          <Info label="清单签名" value={update.data?.lastUpdate?.signed ? '已校验' : update.data?.lastUpdate?.signatureError || '未签名'} />
          <Info label="公钥" value={update.data?.signatureConfigured ? '已配置' : '未配置'} />
          <Info label="可回滚" value={update.data?.canRollback ? `v${update.data.previous?.version || '—'}` : update.data?.reason || '否'} />
        </div>
      </Card>

      {data?.metrics.clientErrors?.length ? (
        <Card className="p-4">
          <div className="text-[11.5px] font-medium text-[color:var(--danger)]">前端错误</div>
          <div className="mt-2 space-y-1">
            {data.metrics.clientErrors.slice(0, 8).map((error, i) => (
              <div key={i} className="text-[9.5px] text-[color:var(--muted)]">
                <span className="mr-2 text-[color:var(--subtle)]">{error.t || '—'}</span>
                {error.msg || '—'}
                {error.url ? <span className="ml-2 text-[color:var(--subtle)]">{error.url}</span> : null}
              </div>
            ))}
          </div>
        </Card>
      ) : null}

      <Card className="p-4">
        <div className="flex flex-wrap items-center gap-2">
          <Terminal className="size-3.5 text-[color:var(--primary-2)]" />
          <span className="text-[11.5px] font-medium">结构化日志</span>
          <Badge tone="muted">{logs.length}</Badge>
          <Select
            aria-label="日志级别"
            value={level}
            onValueChange={setLevel}
            options={LEVELS}
            className="ml-auto h-7 w-[110px]"
          />
        </div>
        <div className="mt-2 max-h-[420px] overflow-auto rounded-lg border border-[color:var(--border)] bg-[color:var(--background-2)] p-2">
          {logs.length ? logs.map((entry, i) => (
            <div key={i} className="border-b border-[color:var(--border)] py-1.5 text-[9.5px] last:border-0">
              <div className="flex gap-2">
                <span className="w-14 shrink-0 tabular-nums text-[color:var(--subtle)]">{entry.time || '—'}</span>
                <Badge tone={levelTone(entry.level)}>{entry.level || 'info'}</Badge>
                <span className="w-16 shrink-0 truncate text-[color:var(--primary-2)]">{entry.kind || 'log'}</span>
                <span className="min-w-0 flex-1 whitespace-pre-wrap break-all text-[color:var(--muted)]">{entry.message || ''}</span>
              </div>
              {entry.requestId || entry.fields ? (
                <div className="mt-0.5 pl-[92px] text-[8.5px] text-[color:var(--subtle)]">
                  {entry.requestId ? <span className="mr-2 font-mono">{entry.requestId}</span> : null}
                  {entry.fields ? <span className="break-all">{JSON.stringify(entry.fields)}</span> : null}
                </div>
              ) : null}
            </div>
          )) : <div className="p-4 text-center text-[10px] text-[color:var(--subtle)]">暂无日志</div>}
        </div>
      </Card>
    </div>
  )
}

function Info({ label, value }: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-[color:var(--border)] bg-[color:var(--surface-2)] px-2 py-1.5">
      <div className="text-[8.5px] text-[color:var(--subtle)]">{label}</div>
      <div className="mt-0.5 truncate text-[10px] font-medium tabular-nums">{value}</div>
    </div>
  )
}
