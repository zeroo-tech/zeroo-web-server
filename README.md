# zeroo-web-server

**智能物联（AIoT）云端控制面**

![zeroo-web-server 在整体架构中的位置（云端控制层）](docs/assets/zeroo-web-server.jpeg)

## 是什么

设备接入、管理、业务承载平台，也是设备、通道、能力模型的归一化物联中台。

支持 GB28181、ONVIF 标准协议；私有 SDK 协议通过插件接入，设备/通道/能力模型统一归一。
平台菜单、页面与对应代码见 [docs/zeroo-web-server功能清单.md](docs/zeroo-web-server功能清单.md)。

## 编译

后端 Go，前端 Node + Vite，分开编。路径用正斜杠 `/`，cmd 和 Git Bash 都能直接用。

```bash
# 后端
go build -tags plugaccess -o bin/zws-server.exe ./cmd/server

# 前端
cd frontend
npm install
npm run build        # 产物在 frontend/dist/
```

## 配置

只有 `configs/` 下两个文件，打开按实际环境改一下即可：

- **configs/config.yaml** —— 服务端口、MySQL、Redis、播放签名等
- **configs/agent.yaml** —— 设备代理配置，本地托管时一般不用改

## 运行

```bash
# 首次先建库
mysql -uroot -p < sql/init_zws_mysql.sql

# 起后端（默认读 configs/config.yaml，监听 :18091）
./bin/zws-server.exe

# 前端另开一个终端（监听 :18092）
cd frontend && npm run dev
```

浏览器打开 **http://127.0.0.1:18092**，`/api` 已代理到 `:18091`。
直接打开 18091 得到 `404 page not found` 是正常的，那是 API 入口，没有页面。

server 启动时会自动拉起并守护设备代理 `bin/agent/zws-agent.exe`，插件也一起起来，不需要单独启动。
agent 和插件运行时（含海康插件及 DLL）已随仓库放在 `bin/agent/`，不需要额外构建或下载。

生产部署：把前端 `npm run build` 的 `dist/` 交给 nginx 等静态服务器，`/api` 反代到 18091。
