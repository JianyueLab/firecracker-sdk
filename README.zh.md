<h1 align="center">Firecracker SDK</h1>
<p align="center">面向本地 Firecracker API 的类型化 Go 客户端</p>
<p align="center"><a href="README.md">English</a> · 简体中文</p>

通过 Unix Socket 配置和控制 Firecracker microVM

## 安装

需要 Go 1.27.2 或更高版本。在应用的 Go 模块目录中执行：

```sh
go get github.com/JianyueLab/firecracker-sdk
```

## 快速开始

先单独启动 Firecracker 并启用 API Socket。将 Socket 路径传给 `NewClient`，再调用 `GetVersion` 验证连接。这不会启动或修改 microVM

```go
package main

import (
	"context"
	"fmt"
	"log"
	"time"

	"github.com/JianyueLab/firecracker-sdk"
)

func main() {
	client, err := firecracker.NewClient("/run/firecracker/api.sock", firecracker.WithTimeout(5*time.Second))
	if err != nil {
		log.Fatal(err)
	}
	defer client.CloseIdleConnections()

	version, err := client.GetVersion(context.Background())
	if err != nil {
		log.Print(err)
		return
	}
	fmt.Println(version.FirecrackerVersion)
}
```

将 `/run/firecracker/api.sock` 替换为实际的 Socket 路径。连接 Firecracker v1.18.0 时，示例会输出 `1.18.0`

## API 覆盖范围

SDK 以 [Firecracker v1.18.0](https://github.com/firecracker-microvm/firecracker/releases/tag/v1.18.0) 为基准，支持查看实例信息、设置启动和机器配置、执行虚拟机生命周期操作，以及配置设备、限速、MMDS、快照、日志和指标。当前能执行哪些操作，由 Firecracker 根据虚拟机状态和宿主机配置决定

同一个客户端可以并发复用。API 方法接收 `context.Context`；遇到非预期的 HTTP 状态码时，返回可通过 `errors.As` 提取的 `*firecracker.APIError`。如果 MMDS 的顶层 JSON 值不是对象，请用 `GetMMDSRaw` 读取

参阅 [Go 示例](example_test.go)，了解如何配置并启动 microVM，以及如何处理 API 错误。内核和磁盘等路径必须是 Firecracker 进程可访问的路径；使用 jailer 时，应以 jail 内的路径为准

## 许可证

[MIT](LICENSE)
