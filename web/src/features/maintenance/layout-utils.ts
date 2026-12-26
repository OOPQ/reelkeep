// relMediaPath 把迁移预览里的绝对路径压缩成媒体根之后的展示路径。
export function relMediaPath(path: string): string {
  const parts = path.replace(/\\/g, '/').split('/')
  const i = parts.lastIndexOf('media')
  return i >= 0 ? parts.slice(i).join('/') : path
}
