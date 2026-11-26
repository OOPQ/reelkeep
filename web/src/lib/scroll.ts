// 页面切换后回到主滚动区/表格滚动区顶部；优先用 AppShell 的 main 和视图内部滚动容器。
export function scrollViewTop() {
  const roots = document.querySelectorAll('[data-scroll-root], [data-view-scroll]')
  let found = false
  roots.forEach(root => {
    if (root instanceof HTMLElement) {
      root.scrollTop = 0
      found = true
    }
  })
  if (!found) window.scrollTo(0, 0)
}
