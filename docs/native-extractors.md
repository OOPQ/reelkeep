# 原生 Extractor（.rkx）与热更新

日期：2026-11-29  
状态：v1 已实现（Windows 验证，linux/macOS 同协议）

## 1. 目标

复杂站点可以直接写 Go 解析器，编译成独立进程，不需要重新编译 Reelkeep：

```text
Reelkeep 主程序
  └─ extractor 子进程
       stdin/stdout JSON-RPC
```

- 完整 Go 能力：任意 HTTP 客户端、加密、签名、并发、二进制解析；
- 主程序不重启即可替换版本；
- 源包仍然是 `source.json`，二进制放在包内；
- 进程崩溃/更新失败可回退旧版本。

## 2. 包格式

```text
mysite.rkx（zip）
  source.json
  extractor/windows-amd64/mysite.exe
  extractor/linux-amd64/mysite
  extractor/darwin-arm64/mysite
```

`source.json`：

```json
{
  "schema": 2,
  "id": "mysite",
  "name": "My Site",
  "version": "1.0.0",
  "baseUrl": "https://example.com",
  "hosts": ["cdn.example.com"],
  "capabilities": ["scrape", "detail", "download"],
  "list": {
    "ranks": [{"key": "latest", "label": "最新"}]
  },
  "extractor": {
    "runtime": "native",
    "protocol": 1,
    "command": "extractor/windows-amd64/mysite.exe"
  }
}
```

- `schema` 为 `2` 时必须带 `extractor`；
- `list.ranks` 决定榜单；
- `list.url/item/fields` 在原生模式下可省略；
- `command` 必须是包内相对路径；
- 导入位置：`%APPDATA%\Reelkeep\sources\<id>.json`，二进制在 `sources/.native/<id>/<version>/`。

## 3. 协议

stdin/stdout，一行一个 JSON。

请求：

```json
{"id":1,"method":"list","params":{"rank":"latest","page":1,"limit":24,"baseUrl":"https://example.com"}}
```

响应：

```json
{
  "id": 1,
  "result": {
    "rows": [
      {
        "id": "123",
        "title": "标题",
        "pageUrl": "https://example.com/video/123",
        "cover": "https://.../cover.jpg",
        "duration": "12:34",
        "playable": "https://.../video.m3u8",
        "downloadMode": "hls",
        "headers": {"Referer": "https://example.com/"},
        "extra": {}
      }
    ]
  }
}
```

方法：

```text
handshake  {"protocol":1} -> {protocol,id,version,capabilities}
list       {rank,page,limit,baseUrl} -> {rows}
detail     {id,row} -> {row}
resolve    {id,row} -> {url,mode,headers,refreshOn410,useAuth}
url        {url} -> {row}
playlist   {url} -> {rows,name}
health     {} -> {ok}
```

错误：

```json
{"id":1,"error":{"code":"blocked","message":"需要登录"}}
```

## 4. 数据契约

- `id` 必填，作为 nativeID；
- token/uid 由 Reelkeep 生成；
- `pageUrl` 必填；
- `playable` 可在 `detail/resolve` 补；
- `headers` 不要放 Cookie/Authorization；
- `downloadMode` 为 `http | hls | ytdlp`；
- 输出统一经过现有入库校验，不能直接写数据库。

## 5. 示例 Go Extractor

```go
package main

import (
	"bufio"
	"encoding/json"
	"os"
)

type req struct {
	ID     int64          `json:"id"`
	Method string         `json:"method"`
	Params map[string]any `json:"params"`
}

func main() {
	sc := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for sc.Scan() {
		var r req
		if json.Unmarshal(sc.Bytes(), &r) != nil {
			os.Exit(1)
		}
		var result any
		switch r.Method {
		case "handshake":
			result = map[string]any{"protocol": 1, "id": "mysite", "version": "1.0.0"}
		case "list":
			result = map[string]any{"rows": []any{
				map[string]any{"id": "1", "title": "Example", "pageUrl": "https://example.com/1"},
			}}
		case "resolve":
			result = map[string]any{"url": "https://cdn.example.com/1.mp4", "mode": "http"}
		default:
			_ = enc.Encode(map[string]any{"id": r.ID, "error": map[string]any{"code": "unknown", "message": r.Method}})
			continue
		}
		_ = enc.Encode(map[string]any{"id": r.ID, "result": result})
	}
}
```

编译：

```powershell
go build -o extractor/windows-amd64/mysite.exe ./cmd/mysite
```

打包：把 `source.json` 和 `extractor/` 放进 zip，扩展名改为 `.rkx`。

## 6. 导入与热更新

原生 Extractor 目前是实验能力：内置源不依赖它，源管理页默认不提供 `.rkx` 入口；需要时可通过 API/CLI 显式导入。

- API：`POST /api/sources/import-rkx?overwrite=1`；
- CLI 仍可用 `source install` 安装声明式 JSON；`.rkx` 仅用于实验；
- 覆盖导入会：
  1. 校验 source.json；
  2. 解压到 `.native/<id>/<version>/`；
  3. 备份旧 `source.json` 为 `.bak`；
  4. 关闭旧进程；
  5. 注册新版本（懒启动）。

`POST /api/sources/restore` 用 `.bak` 恢复上一版。

## 7. 安全

原生 Extractor 是本机可执行代码，拥有本机权限：

- 导入时确认来源；
- 不静默自动更新；
- 不公开分发未签名二进制；
- 进程只通过 stdin/stdout 通信，不监听端口；
- 超时 15–30 秒、响应 8MB、请求数/输出限制；
- 崩溃隔离，失败可回退。

如果要做社区安全分发，应改用 WASM 运行时，协议可以保持不变。

## 8. 测试

`internal/extractor/host_test.go` 使用测试二进制模拟 extractor，覆盖 handshake、list、超时。
`internal/rule/bundle_test.go` 覆盖 `.rkx` 解包、二进制落地、注册列表源。
