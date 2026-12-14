# zeroo-web-server

**智能物联（AIoT）云端控制面**

![zeroo-web-server 在整体架构中的位置（云端控制层）](docs/assets/zeroo-web-server.jpeg)

---

## 是什么

1、设备接入、管理、业务承载平台。

2、标准协议gb28181、onvif标准化，私有sdk协议接入插件化，但设备、通道、能力模型是归一化的。

3、数据、指令、设备的大管家，也即物联中台。

平台有哪些菜单、每个页面做什么、对应哪些代码，见 [docs/zeroo-web-server功能清单.md](docs/zeroo-web-server功能清单.md)。

## 编译与构建

后端是 Go，前端是 Node + Vite，分开编。路径用正斜杠 `/`，cmd 和 Git Bash 都能直接用。

后端（统一带 `-tags plugaccess`，这是标准构建，编入设备插件接入能力；不带该标签就只有 GB28181/ONVIF 标准接入）：

```bash
go build -tags plugaccess -o bin/zws-server.exe ./cmd/server
```

> 首次构建会联网拉 Go 依赖（`3rdpart/gb28181-go` 已由 go.mod 的 replace 指向本地）。

**没有 `closed/` 目录也能正常编出 server。** `closed/` 是私有闭源仓库（zws-agent 源码、海康 SDK 内嵌等），clone 下来是可选步骤，只影响 agent 自身能不能从源码构建。`-tags plugaccess` 编入的是 `cmd/server` 下自己的接入与托管逻辑，不 import `closed/` 里的任何包，所以公共仓库单独拉下来按上面的命令就能出完整的 `zws-server`。

前端：

```bash
cd frontend
npm install
npm run build      # 生产：产物在 frontend/dist/
# 本地开发看界面用 npm run dev
```

## 运行

界面（前端）和后端是两个独立进程。

```bash
# 1) 首次：准备配置
cp configs/config.example.yaml configs/config.yaml   # MySQL/Redis 等按实际环境改
cp bin/agent/agent.example.yaml configs/agent.yaml   # 设备代理配置（已指向内置插件目录）

# 2) 起后端：监听 :18091
./bin/zws-server.exe --config configs/config.yaml

# 3) 前端：另开一个终端，在 frontend 目录，监听 :18092
npm run dev
```

浏览器访问 **http://127.0.0.1:18092**，它会把 `/api` 自动代理到后端 `:18091`。直接开 18091 得到 `404 page not found` 是正常的——那是 API 入口，没有页面。

### 关于设备代理（zws-agent）

agent 是独立进程，由 server 按 `configs/config.yaml` 里的 `agent.exe` 拉起并守护，所以只需要起 `zws-server` 一个命令。

- agent 二进制**不随源码构建**，仓库里直接放了预编译的 `bin/agent/zws-agent.exe`，连同它用的插件（`bin/agent/plugins/`，当前含海康）和海康运行时 DLL 一起提供。这部分源码在私有仓库，没有权限也不影响使用。
- `configs/config.example.yaml` 已经配好 `agent.exe: bin/agent/zws-agent` 和 `agent.config: configs/agent.yaml`，按"运行"里的 `cp` 拷过来即可，别漏掉 `agent:` 这一节。
- 路径是相对**启动 server 时的工作目录**解析的，在仓库根目录启动即可。没有配 `agent.exe` 时默认找 `bin/zws-agent(.exe)`，不是 `bin/agent/` 下的文件。
- 插件负责接入私有协议设备；标准设备（GB28181 / ONVIF）不经过它。
- **暂时不接插件设备也没关系**：找不到 agent 二进制时 server 只打一条日志跳过托管，不影响标准接入和播放；也可以把 `agent.mode` 设成 `off`/`remote` 明确关掉。

> `configs/config.yaml` 里配了 MySQL / Redis 等，按实际环境改。生产部署时前端用 `npm run build` 出的 `dist/` 交给静态服务器（nginx 等），并把 `/api` 反代到 18091。

