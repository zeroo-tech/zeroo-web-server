# 客户端 API 契约（zws ↔ zplayer-base）

本目录是 **zero-web-server 与桌面客户端（zplayer-base）之间的接口契约**，是双方唯一的机器可读事实源。

- `openapi.json` —— 契约本体（OpenAPI 3.1，JSON 格式便于无依赖解析）。
- `examples/*.json` —— 每个关键响应的 golden 样例，两端测试与联调对照使用。
- `gen/gen.mjs` —— 生成器（Node，无第三方依赖）。

## 约束与约定

1. **响应包裹**：所有接口统一 `{code, msg, data}`；`code=0` 成功，非 0 为业务错误。`data` 载荷即 `openapi.json` 中的 schema。
2. **鉴权**：`Authorization: Bearer <token>`（登录返回的 `token`）。
3. **登录**：`POST /api/v1/auth/login`，body `{username, password}`，**密码明文**（服务端 bcrypt 校验）。生产部署必须启用 HTTPS；不要在 URL/query 里携带密码。
4. **命名空间**：客户端专用接口统一在 `/api/v1/client/*`，与管理后台 API 隔离；管理 API 的演进不影响客户端。
5. **时间**：一律 epoch **毫秒**（int64）。
6. **通道主键**：统一 `channelId`（int64）。设备国标号 / 通道国标号 / 内码只作展示字段。
7. **播放地址**：`StreamResult.urls` 是协议→地址的 map（`rtsp/flv/ws/hls/whep`），客户端按自身能力挑选；回放地址由服务端生成，客户端不拼存储细节。
8. **云台与预置位只由用户手动触发**：双击/选择通道起播时**不得**调用 PTZ/预置位接口；仅当用户打开云台面板或点击相关按钮时按需调用，失败要静默降级（面板置灰/轻提示），不能打断播放。服务端契约同样不在取流响应里夹带云台/预置位信息。

## 改动流程（两步走，缺一不可）

```bash
# 1. 修改 api/openapi.json（先改契约）
# 2. 重新生成两端类型与路径常量
node api/gen/gen.mjs
# 3. 同步 api/examples 后跑校验
node api/gen/gen.mjs --check   # 生成物与契约不一致会失败
```

生成物（入库，禁止手改）：

| 端 | 路径 |
|---|---|
| 服务端 Go | `internal/interfaces/http/clientapi/types_gen.go` |
| 客户端 C++ | `zplayer-base/src/platform/api/zws_models.h`、`zws_endpoints.h` |

客户端目录默认 `../zplayer-base/src/platform/api`，可用环境变量 `ZP_API_DIR` 覆盖。

## 兼容规则

- 路径前缀 `v1`；**只增不改**：新增字段/接口兼容；改字段语义、删字段、改路径属于破坏性变更，需升 `v2` 并在本文件记录。
- 枚举（`type`、`kind`、`direction`、`role`）只能追加新值，客户端需容忍未知值。

## 接口一览

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/v1/auth/login` | 登录，返回 token |
| POST | `/api/v1/auth/logout` | 登出（幂等） |
| GET | `/api/v1/client/catalog/children` | 统一目录懒加载（region/group/device/channel） |
| POST | `/api/v1/client/channels/{channelId}/live/start` | 实时预览取流 |
| POST | `/api/v1/client/channels/{channelId}/live/heartbeat` | 观看者心跳（20s） |
| POST | `/api/v1/client/channels/{channelId}/live/stop` | 停止预览 |
| POST | `/api/v1/client/channels/{channelId}/ptz` | 云台控制（用户触发） |
| GET/POST | `/api/v1/client/channels/{channelId}/presets` | 预置位列表 / 保存 |
| POST | `/api/v1/client/channels/{channelId}/presets/{presetId}/goto` | 调用预置位 |
| DELETE | `/api/v1/client/channels/{channelId}/presets/{presetId}` | 删除预置位 |
| GET | `/api/v1/client/channels/{channelId}/playback/segments` | 云端录像片段 |
| POST | `/api/v1/client/channels/{channelId}/playback/start` | 云端回放起播（服务端生成地址） |
| POST | `/api/v1/client/channels/{channelId}/playback/stop` | 云端回放停止（幂等） |

## 错误码（客户端需要区分处理的）

| code | 含义 |
|---|---|
| 0 | 成功 |
| 401 | 未登录 / token 过期（HTTP 401，客户端回登录页） |
| 1001 / 1002 / 1003 | 用户名或密码错误 / 账号禁用 / 资料读取失败 |
| 7002 | 预览取流失败 |
| 7101 | 云端录像查询/回放失败 |
| 7200 | 云台或预置位失败（设备不支持/超时） |
