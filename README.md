# zeroo-web-server

**智能物联（AIoT）云端控制面**

让设备接入简单化、模型化，提供多源归一化异构设备接入能力。

![zeroo-web-server 在整体架构中的位置（云端控制层）](docs/assets/zeroo-web-server.jpeg)

---

## 这是什么

zeroo-tech 是我们自己做的一套视频物联底座。设备照常接进来，录像在边缘落盘，Web 后台和桌面客户端各自取流。控制面和媒体面分开跑，云端只做调度，不搬运视频。

说白了：装起来能用，接设备不折腾，加协议不用改主程序。

## 编译与构建

后端是 Go，前端是 Node + Vite，分开编。路径用正斜杠 `/`，cmd 和 Git Bash 都能直接用。

后端：

```bash
go build -o bin/zws-server.exe ./cmd/server
```

> 首次构建会联网拉 Go 依赖（`3rdpart/gb28181-go` 已由 go.mod 的 replace 指向本地）。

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
# 1) 后端：监听 :18091，只有 API
./bin/zws-server.exe --config configs/config.yaml

# 2) 前端：另开一个终端，在 frontend 目录，监听 :18092
npm run dev
```

浏览器访问 **http://127.0.0.1:18092**，它会把 `/api` 自动代理到后端 `:18091`。直接开 18091 得到 `404 page not found` 是正常的——那是 API 入口，没有页面。

> `configs/config.yaml` 里配了 MySQL / Redis 等，按实际环境改。生产部署时前端用 `npm run build` 出的 `dist/` 交给静态服务器（nginx 等），并把 `/api` 反代到 18091。

