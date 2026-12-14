# 本地开发依赖：NanoMQ + MinIO（Windows 服务版）

给 `zero-web-server` 提供可在本机直接测试的 **MQTT Broker** 和 **S3 兼容对象存储**，装成 Windows 服务、开机自启，跟已有的 MySQL / Redis 一致。

> 只装环境，不改业务代码。应用侧仍通过「基础设施配置 / `/infra`」页面填写下面这些值。

---

## 一键安装

以 **管理员身份** 打开 PowerShell：

```powershell
cd F:\services\dev-services
.\install.ps1
```

装完会自动跑一遍验证，并在最后打印要填到 `/infra` 的全部参数。

默认结果：

| 组件 | 版本 | 端口 | 服务名 | 账号 |
| --- | --- | --- | --- | --- |
| NanoMQ | 0.25.7 | 1883 TCP / 8083 WS / 8081 HTTP API | `nanomq` | 匿名可连；API `admin` / `public` |
| MinIO | RELEASE.2025-07-23 | 9000 API / 9001 Console | `minio` | `minioadmin` / `minioadmin` |

MinIO 会自动建好桶 **`zws`**。控制台：<http://127.0.0.1:9001>

---

## 目录结构

```
F:\services\
├─ dev-services\              <- 本套脚本（可整个复制到别的机器）
│  ├─ install.ps1             安装 / 重配置（幂等）
│  ├─ verify.ps1              端到端自检
│  ├─ uninstall.ps1           卸载
│  ├─ common.ps1              默认值、下载源、公共函数
│  ├─ templates\              配置模板（端口/路径/账号用占位符）
│  │  ├─ nanomq.conf.tmpl
│  │  ├─ minio-service.xml.tmpl
│  │  └─ nanomq-service.xml.tmpl
│  └─ README.md
├─ packages\                  <- 下载缓存（离线安装源）
│  ├─ minio.exe
│  ├─ mc.exe
│  ├─ WinSW-x64.exe
│  └─ nanomq-0.25.7-windows-x86_64.zip
├─ common\WinSW-x64.exe       服务托管器
├─ minio\  minio.exe mc.exe data\ logs\ mc-config\ *-service.exe/.xml
├─ nanomq\ bin\ config\ logs\ data\ *-service.exe/.xml
└─ dev-services.json          <- 机器可读的安装结果（端口/账号/路径）
```

---

## 前置条件

- Windows 10/11 或 Server 2016+，**64 位**
- PowerShell 5.1（系统自带）
- 首次安装需要联网（改用离线包见下文）
- 端口 `1883 / 8083 / 8081 / 9000 / 9001` 未被占用
- `curl.exe`（Windows 10 1803+ 自带）

---

## 安装参数（都可选）

```powershell
.\install.ps1 `
  -Root D:\svc `                    # 安装根目录（默认 F:\services）
  -MqttPort 1883 -MqttWsPort 8083 -MqttHttpPort 8081 `
  -MinioPort 9000 -MinioConsolePort 9001 `
  -MinioAccessKey minioadmin -MinioSecretKey minioadmin `
  -Bucket zws `
  -MqttUser "" -MqttPassword "" `   # 只写进摘要，broker 始终允许匿名
  -PackageDir .\packages `          # 离线安装包目录
  -Force `                          # 忽略缓存重新下载
  -NoStart `                        # 只装服务不启动
  -SkipVerify                       # 跳过自检
```

重跑 `install.ps1` 会先卸载再重装同名服务，配置按新参数重新生成，数据保留。

---

## 应用侧配置（照抄到 `/infra`）

**MQTT / 消息总线**

| 字段 | 值 |
| --- | --- |
| Enabled | 开 |
| Broker | `tcp://127.0.0.1:1883` |
| ClientIdPrefix | `zws` |
| TopicPrefix | `zws/events` |
| QoS | `1` |
| KeepAliveSec | `30` |
| Username / Password | 留空（匿名） |
| TLS | 关 |

**对象存储**

| 字段 | 值 |
| --- | --- |
| Enabled | 开 |
| Provider | `minio` |
| Endpoint | `http://127.0.0.1:9000` |
| Region | 留空 |
| Bucket | `zws` |
| AccessKey | `minioadmin` |
| SecretKey | `minioadmin` |
| UseSSL | 关 |
| PathStyle | **开**（MinIO 必须） |
| PublicBase | 留空（本机直连）；反向代理后填外部前缀 |

保存后点「保存并重载」，`ready` 应为 `true`。

代码里对应的常量位置：

- 端口/账号结构：`internal/port/messagebus.go`、`internal/port/objectstore.go`
- MQTT 实现：`internal/adapter/mqttbus/paho.go`（订阅 `$share/{group}/{prefix}/#`，失败回落 `{prefix}/#`）
- 对象存储实现：`internal/adapter/objectstore/minio.go`（`PathStyle` 对应 `BucketLookupPath`）

---

## 验证

```powershell
.\verify.ps1
```

检查项：两个服务 Running → 四个端口监听 → MinIO `health/live` 与 Console 200 → MinIO 真实 Put/Get/Delete → NanoMQ HTTP API → MQTT 共享订阅往返（用 `$share/zws/zws/events/#`，与 `paho.go` 一致）。全部通过返回 0。

手工验证：

```powershell
# 订阅（另开一个窗口）
F:\services\nanomq\bin\nanomq_cli.exe sub -h 127.0.0.1 -p 1883 -t '$share/zws/zws/events/#' -q 1
# 发布一条事件
F:\services\nanomq\bin\nanomq_cli.exe pub -h 127.0.0.1 -p 1883 -t "zws/events/door/opened" -m "hello" -q 1

# 桶操作
& F:\services\minio\mc.exe --config-dir F:\services\minio\mc-config ls local/zws
```

浏览：MinIO 控制台 <http://127.0.0.1:9001>；NanoMQ API <http://127.0.0.1:8081/api/v4/brokers>（`admin`/`public`）。

---

## 服务管理

```powershell
Get-Service minio, nanomq
Restart-Service minio
Stop-Service nanomq
Start-Service nanomq
```

日志：

- MinIO：`F:\services\minio\logs\`（`minio-service.out.log` 等）
- NanoMQ：`F:\services\nanomq\logs\nanomq.log`，服务托管日志 `*.wrapper.log`

服务由 WinSW 托管，定义文件 `F:\services\minio\minio-service.xml`、`F:\services\nanomq\nanomq-service.xml`（改端口/账号后重跑 `install.ps1` 更稳妥）。

---

## 离线安装

1. 在有网机器上先跑一遍 `install.ps1`，或直接把下列文件放进 `packages\`：
   - `minio.exe`（> 50 MB）
   - `mc.exe`（> 10 MB）
   - `WinSW-x64.exe`（> 10 MB）
   - `nanomq-0.25.7-windows-x86_64.zip`（> 3 MB）
2. 把 `F:\services\dev-services\`、`F:\services\packages\` 一起拷到目标机。
3. 目标机上执行：

```powershell
.\install.ps1 -PackageDir F:\services\packages
```

脚本优先用 `-PackageDir` 里的文件，缺失才联网下载。

---

## 卸载

```powershell
.\uninstall.ps1                 # 只删服务，保留 data/logs/配置
.\uninstall.ps1 -PurgeData      # 连数据、日志、二进制一起删
```

---

## 常见问题

| 现象 | 原因 / 处理 |
| --- | --- |
| `dl.min.io` 返回 410 | 国内网络常见。脚本已自动切到 `dl.minio.org.cn` 官方镜像；仍失败就用离线包 |
| 下载文件大小不对（WinSW 报 bundle corruption） | 下载被截断。删掉 `packages\` 里对应文件后重跑，或 `-Force` |
| 端口被占用 | `.\install.ps1 -MqttPort 1884 -MinioPort 9010 -MinioConsolePort 9011`，记得同步改 `/infra` |
| MinIO 连接成功但 Put 报错 | 检查 `PathStyle` 是否开启、Bucket 是否已建 |
| 浏览器拿不到预签名直链 | 本机访问留空 `PublicBase` 即可；跨机/反代时把 `Endpoint` 改成可达地址，或设置 `PublicBase` |
| MQTT 连不上 | 先看 `nanomq.log`；确认 1883 监听；`Start-Service nanomq` |
| 服务启动即退出 | 看 `*.wrapper.log`；多为配置路径/端口错误 |
| 想看某客户端是否在线 | NanoMQ API `GET /api/v4/clients`（`admin`/`public`） |

---

## 给其他 AI / 自动化的速查

```text
安装（管理员）：  powershell -ExecutionPolicy Bypass -File F:\services\dev-services\install.ps1
自检：            powershell -ExecutionPolicy Bypass -File F:\services\dev-services\verify.ps1
卸载：            powershell -ExecutionPolicy Bypass -File F:\services\dev-services\uninstall.ps1

MQTT:   tcp://127.0.0.1:1883   anonymous   topicPrefix=zws/events  qos=1  keepAlive=30
        shared subscription = $share/zws/zws/events/#
MinIO:  http://127.0.0.1:9000  bucket=zws  accessKey=minioadmin  secretKey=minioadmin
        useSSL=false  pathStyle=true   console=http://127.0.0.1:9001
结果文件：F:\services\dev-services.json（端口/账号/路径/版本，机器可读）
```

只要 `verify.ps1` 退出码为 0，就说明 MQTT 与对象存储可在本机端到端使用。
