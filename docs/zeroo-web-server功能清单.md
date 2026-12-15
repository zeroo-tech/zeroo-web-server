# zeroo-web-server 功能清单

按菜单整理这个平台有哪些页面、每个页面做什么、对应哪些代码，用来按页面查实现。菜单结构以 `frontend/src/layout/menu.js` 为准，页面有增减时先改菜单，再同步本文。

## 平台做什么

zeroo-web-server 是视频物联平台的控制面：把 GB28181、ONVIF 和厂商插件接入的设备、通道统一成一套模型，管目录归属、事件报警、媒体和存储节点、录像计划与云端录像，并通过 `api/openapi.json` 对外提供统一的客户端 API。视频流本身不经过这个服务，播放器直接连媒体服务器（ZMS）和存储服务器（ZCS）。

不做的事：不转码、不转发、不落盘视频；不做流媒体分发（ZMS 负责）；不做录像存储（ZCS 负责）；不实现播放器内核；本期不做国标级联。

运行时的角色关系：

```
zsmart-device / GB28181 设备 / ONVIF 设备 / 厂商设备
        │ SIP / ONVIF / SDK
        ▼
zeroo-web-server（本仓：接入调度、设备通道、目录归属、事件报警、节点纳管、API）
        │ 控制面                             │  数据面（浏览器 / 桌面直连）
        ▼                                   ▼
  ZMS 媒体服务器 ◄──────► ZCS 存储服务器    Web / 桌面客户端
```

基础设施：MySQL 存业务数据，Redis 可选，MQTT 收插件事件，对象存储放报警图片。

主要链路：

1. 接入：设备入库 → 通道同步 → 能力矩阵（`protocol_operation` / `capability`）→ 目录挂载。
2. 预览：通道播放 → 平台向 ZMS 申请流 → 返回 FLV 地址 → 播放器播放 → 关闭时停流。
3. 录像与事件：ZCS 封口回调或插件 MQTT 事件 → 事件入库 → 报警投影 → 回放窗口（事件前 10 秒到后 10 秒）。

## 菜单总览

| 一级 | 二级 | 路由 | 页面入口 | 做什么 |
|---|---|---|---|---|
| 应用管理 | 电子地图 | `/map` | `views/map/index.vue` + `components/map/` | 设备按经纬度打点，点设备即预览 |
| 应用管理 | 报警管理 | `/alarm` | `views/alarm/index.vue` | 事件中需要报警的部分，处置和回放都在这 |
| 应用管理 | 事件中心 | `/events` | `views/events/index.vue` | 只读的全量事件流 |
| 接入管理 | 设备接入 | `/devices` | `views/devices/index.vue` | 设备增删改查、通道列表、预览入口 |
| 接入管理 | 国标配置 | `/gbConfig` | `views/gbConfig/index.vue` | 本机 SIP 服务器的单行配置 |
| 接入管理 | 插件管理 | `/agents` | `views/agents/index.vue` | 代理宿主和插件实例的启停、重启（`plugaccess` 构建才有） |
| 媒体管理 | 媒体节点 | `/mediaServer` | `views/mediaServer/index.vue` | ZMS 节点自注册展示，改名、删离线 |
| 媒体管理 | 媒体会话 | `/mediaSession` | `views/mediaSession/index.vue` | 当前活动推拉流会话，排障用 |
| 存储管理 | 基础设施 | `/infra` | `views/infra/index.vue` | MySQL / Redis / 对象存储 / MQTT 配置与检查 |
| 存储管理 | 存储节点 | `/storageNode` | `views/storageNode/index.vue` | ZCS 节点自注册展示，容量、改名、删离线 |
| 存储管理 | 录制计划 | `/recordPlan` | `views/recordPlan/index.vue` | 设备维度的录制开关和计划 |
| 存储管理 | 云端录像 | `/cloudRecord` | `views/cloudRecord/index.vue` | 按通道按天看时间轴、片段，删除录像 |
| 组织管理 | 行政区划 | `/region` | `views/org/CatalogPage.vue` | 区划树、设备挂载、一键建树 |
| 组织管理 | 业务分组 | `/group` | `views/org/CatalogPage.vue` | 业务分组树、设备挂载 |
| 运维管理 | 接入鉴权 | `/accessToken` | `views/accessToken/index.vue` | 开放 API 的 Token 管理 |
| 运维管理 | 数据字典 | `/dict` | `views/dict/index.vue` | 全局枚举字典 |
| 用户管理 | 用户列表 | `/user` | `views/user/index.vue` | 平台用户与角色 |
| 用户管理 | 角色管理 | `/role` | `views/role/index.vue` | 按一级菜单授权 |

插件管理这一项依赖 `plugaccess` 编译标签。服务端能力位 `pluginAccess` 为 false 时，菜单和 `plugin` 协议入口一起隐藏。

已经去掉、不会再迁回的有：分屏监控 `/live`、旧的插件页 `/plugins`、资源监控 `/dashboard`、历史/实时日志、一级菜单「系统配置」（数据字典并进了运维管理）。登录后默认落到 `/devices`。

## 应用管理

面向最终用户：地图看设备在哪，事件中心看发生了什么，报警管理看要处理什么。

### 电子地图 `/map`

前端 `views/map/index.vue`、`components/map/`；后端 `handler/device_handler.go`、`handler/mapconfig_handler.go`、`application/device`、`application/mapcfg`；表 `device`、`device_ext`、`map_config`。

- 左侧是区划 / 业务分组的懒加载目录树，点设备在地图上定位；右侧是 OpenLayers 画布，底图用高德 XYZ 瓦片（不用 key，GCJ02）。
- 工具条：按名称或编号搜索、只看在线、刷新、设为默认中心、定位和显示计数。左下角是在线/离线图例。
- 点位按设备类型用不同图标，有在线、离线、选中三态。hover 显示名称、编号、类型、通道数、状态。
- 点在线设备取它的视频通道（优先在线通道、主码流），拉起全局播放器；离线设备只提示，不播放。
- 加载后自动缩放到全部点位；配了默认中心时优先用默认中心，「设为默认中心」把当前中心和缩放写进 `zws_map_config`。
- 坐标统一按 WGS84 存，展示前转 GCJ02，选点回填前转回 WGS84。

接口：`GET /api/v1/map/devices`，`GET/PUT /api/v1/map/config`。

### 报警管理 `/alarm`

前端 `views/alarm/index.vue`；后端 `handler/event_handler.go`、`application/event`；表 `alarm`。

报警是事件里 `alarm_eligible` 的那部分投影出来的工单。处置状态和处置动作只在这一页，事件中心不参与。

- 列表：报警时间、级别、设备、通道、报警类型、图片、处置状态、处置人、操作。
- 筛选：时间范围、设备、通道、级别、处置状态。
- 详情抽屉里看大图和处置信息；排障区的 `bbox` 和原始报文用全局 `JsonViewer` 格式化。
- 回放取报警时刻前 10 秒到后 10 秒，超出片段边界会被裁剪并返回 `truncated`。
- 处置结果为 `handled` 或 `ignored`，可加备注；处置人取当前登录态，不接受前端传值。
- 支持按时间段删除或全部清空，只删报警，对应事件保留。
- 报警类型和事件类型共用一套字典（`alarm_code = event_type`）。

接口：`GET /api/v1/alarms`、`GET /api/v1/alarms/:id`、`PUT /api/v1/alarms/:id/disposal`、`POST /api/v1/alarms/:id/playback`、`POST /api/v1/alarms/purge`。

### 事件中心 `/events`

前端 `views/events/index.vue`；后端 `handler/event_handler.go`、`application/event`、`application/eventingest`；表 `event`、`event_type`。

这一页只是看事件，不处置。

- 列表：发生时间、设备、通道、事件类型、级别、图片、详情和回放。
- 设备和通道显示可读名称，不显示内码。级别来自事件类型的字典属性，不是人填的。
- 默认最新在前，可以正排倒排。筛选有时间范围、设备、通道、事件类型、级别，没有状态筛选。
- 详情抽屉里 `bbox` 和原始报文用 `JsonViewer` 格式化，等宽字体，可一键复制。
- 回放同报警页（前 10 秒到后 10 秒）。
- 支持按时间段删除或全部清空；事件有关联报警的，删事件时报警一起删。
- 数据来源：设备目录/报警上报、ONVIF PullPoint、插件经 MQTT 报上来的事件（`zws.event.v1`）。

接口：`GET /api/v1/events`、`GET /api/v1/events/:id`、`POST /api/v1/events/:id/playback`、`POST /api/v1/events/purge`。

## 接入管理

把 GB28181、ONVIF、厂商插件三种来源的设备统一成「设备 → 通道 → 码流 + 能力」。

### 设备接入 `/devices`

前端 `views/devices/index.vue`；后端 `handler/device_handler.go`、`handler/channel_handler.go`、`application/device`、`channel`、`access`、`onvif`、`eventsub`；表 `device`、`access_binding`、`channel`、`device_ext`、`channel_ext`、`stream_profile`。

全平台设备只有这一个入口，单页两种状态：设备列表，点进去是该设备的通道列表，页头返回。

设备列表：

- 筛选：关键字（名称 / 国标编号 / 内码）、协议（gb28181 / onvif / plugin）、在线状态、设备类型。
- 列：名称、厂商、型号、类型、协议、接入标识、状态、通道数、最近心跳、订阅。
- 行操作同步、通道、编辑、删除。GB 设备的同步是拉目录，离线时禁用；ONVIF 同步是主动连接发现 profile 落成通道，后台每 15 秒巡检一次启用的设备；插件设备通过 agent 反代重新登录插件并同步通道。
- 添加设备分两步。第一步选协议卡片，填名称、厂商、设备类型和存储类型（`cloud` / `device`，NVR 默认 `device`，其它默认 `cloud`）。第二步按协议填接入参数：GB28181 用国标编码生成器填 20 位国标编号（中心/行业/网络默认继承平台，类型只能从 111–143 选，全系统唯一）、注册密码、字符集，流媒体节点选 auto；ONVIF 填 IP、端口、用户名、密码，`IP:端口` 唯一；插件选在线插件再填 IP / 端口 / 用户名 / 密码，deviceUID 自动取 `IP:端口`。
- 编辑抽屉：基本信息（名称、类型、厂商、型号、序列号、启用）、接入信息（只读）、扩展信息（安装位置、经纬度、坐标系、地图选点、备注、标签）。通道列表可以内联改名称、类型、监视方位、种类、状态、编码列。

通道列表：

- 列：通道号、名称、类型、监视方位、种类、状态、编码列、操作。
- 一个物理视频源就是一个通道。ONVIF 的主/子/第三码流是这个通道的 `stream_profile`，不拆成多行。
- ONVIF 的编码列是码流下拉，带分辨率，选了就用于这行播放。
- 播放是弹窗纯播放，没有云台和预置位。GB 走 SIP INVITE 让 ZMS 收流；ONVIF 用 GetStreamURI 让 ZMS `proxy/add` 拉流；插件让 ZMS `rtp/open`，再经 agent 反代 `/v1/live/start` 让插件推 RTP/PS。

订阅开关在设备行：GB28181 有目录、位置、报警三个，ONVIF 一个事件，插件一个事件。设备离线时禁用；操作失败不改勾选状态并显示 `last_error`；设备上线自动重订，到期自动续订。

接口：`GET/POST/PUT/DELETE /api/v1/devices[/:id]`、`POST /api/v1/devices/:id/sync`、`GET /api/v1/devices/:id/channels`、`POST /api/v1/channels/:id/live/start|stop`、`GET/PUT /api/v1/devices/:id/subscriptions[/:kind]`。

用到的字典：`device_type`、`channel_type`、`coordinate_system`、`manufacturer`。

### 国标配置 `/gbConfig`

前端 `views/gbConfig/index.vue`；后端 `handler/gbconfig_handler.go`、`application/gbconfig`；表 `gb_sip_config`（单行 `id=1`）。

本机 SIP 服务器的配置表单，本期不做上下级级联。

- 字段：对外 IP、SIP 端口、国标域、平台国标编号、注册密码、SIP 传输（UDP/TCP）、RTP 传输（UDP/TCP）、订阅告警、预注册、自动按区划挂载、目录带区划。
- 平台国标编号用国标编码生成器填写（20 位分段选，类型 200–211，行业/网络取国标字典）；保存时校验类型、字典、中心编码与根区划一致；国标域留空默认取编号前 10 位。
- 目录带区划默认关：区划只作挂载组织，不作为国标目录节点；开启后区划按 216 虚拟组织节点码派生进目录。
- 除「自动挂载」开关外，保存后都要重启服务生效，SIP 服务器启动时从库里读配置。
- 密码不回填，留空表示不修改。

接口：`GET/PUT /api/v1/gb-config`、`GET /api/v1/gbcode/dicts`（行业 / 类型 / 网络字典，编码生成器用）。

### 插件管理 `/agents`

前端 `views/agents/index.vue`；后端 `handler/agent_handler.go`、`application/agent`、`application/pluginaccess`；表 `agent`、`plugin`。

这一页管的是插件实例，不管 agent 进程本身；设备事件订阅在设备页。

- 可以按代理筛选，代理带主机名和 IP 副标。
- 列：插件名称、厂商、版本、协议、所属代理、运行状态、最近心跳、操作。
- 行操作启用、停用、重启（重启要二次确认），顶部刷新。
- 服务端先查 `/api/v1/server/capabilities` 的 `pluginAccess`，为 false 就整个菜单和插件协议入口都不显示。
- 空态提示怎么放插件：在宿主插件目录放一个含 `plugin.yaml` 的目录，agent 会自动发现并上报。

接口：`GET /api/v1/agents`、`GET /api/v1/agents/:agentId/plugins`、`POST /api/v1/agents/:agentId/plugins/:pluginId/{enable|disable|restart}`。

插件跑在 `zws-agent` 进程里（`RegisterBuiltin`），server 以 `agent.mode=local` 拉起并守护 agent。agent 的部署方式见仓库 README。

## 媒体管理

只做媒体节点的纳管和活动会话排障，流媒体能力都在 ZMF。

### 媒体节点 `/mediaServer`

前端 `views/mediaServer/index.vue`；后端 `handler/media_handler.go`、`application/media`；表 `node`（统一节点表，本页取 `type IN (media, all)`）。

ZMF 通过统一启动 hook 注册、心跳保活自动入库，页面只负责改名、看状态、删离线节点。

- 列：名称（可改）、节点标识（`ip_serverId`）、类型（流媒体 / 流媒体+存储）、IP、HTTP / RTSP / RTMP 端口、状态、最近心跳、版本。
- 删除只能点离线节点，在线置灰，后端也会拒绝。
- 在线判定：心跳刷新 `online=1`，后台巡检发现 `last_hb` 超过 90 秒就置离线。
- 不显示 `id`、`secret`、`hook_index` 这类系统字段。

接口：`GET /api/v1/media-servers`、`PUT/DELETE /api/v1/media-servers/:id`。ZMF 侧 hook：`POST /index/hook/on_node_started|keepalive`（旧 `on_server_started|keepalive` 兼容）。

### 媒体会话 `/mediaSession`

前端 `views/mediaSession/index.vue`；后端 `handler/preview_handler.go`、`application/preview`；数据在内存里。

看当前正在推拉流的会话。

- 列：设备/通道（可读名）、流标识 `app/stream`、媒体节点（名 + IP:HTTP 端口）、状态、开始时间、播放地址（HTTP-FLV）。
- 行操作：播放、复制播放地址、停止。空态显示「当前没有活动会话」。

接口：`GET /api/v1/media-sessions`。

## 存储管理

录像从配置、录制到检索清理的完整流程。真正落盘和回放由 ZMF 的存储能力做。

### 基础设施 `/infra`

前端 `views/infra/index.vue`；后端 `handler/infra_handler.go`、`application/infra`；数据落 `configs/config.yaml`、`object_store_config`、`mqtt_config`。

四个页签：MySQL、Redis、对象存储、MQTT，都是配置编辑加状态检查。

- 每个页签顶部一行状态：状态点（在线绿、离线红、未启用灰、待重启黄）、文字说明、地址摘要、失败原因、刷新。
- 表单两列分组，短字段并排，底部保存和重置。
- MySQL / Redis 填 Host、Port、User、Password（留空不改）、Database。保存写回 `configs/config.yaml`，重启生效，页面会一直提示「待重启」。
- 对象存储：启用、Endpoint、Bucket、AccessKey、SecretKey、是否 HTTPS、公网前缀，按 MinIO / S3 兼容的 path-style 处理。
- MQTT：启用、Broker、用户名、密码、Topic 前缀（默认 `zws/events`）。
- 状态检查：MySQL 用运行时 `Ping`，Redis 发 RESP `PING`（支持 AUTH）；对象存储和 MQTT 只是对保存的地址做端口探测，不验凭据。

接口：`GET /api/v1/infra/database`、`PUT /api/v1/infra/mysql`、`PUT /api/v1/infra/redis`、`GET/PUT /api/v1/infra/object-store` 和 `/mqtt`，另有对应的 `POST .../check`。

### 存储节点 `/storageNode`

前端 `views/storageNode/index.vue`；后端 `handler/media_handler.go`、`application/media`；表 `node`（统一节点表，本页取 `type IN (storage, all)`）。

ZMF 自注册后在这里看，和媒体节点是同一张表按类型拆的两个视图。

- 列：名称（弹性列，可改）、节点标识、类型（存储 / 流媒体+存储）、IP、HTTP 端口、回放 RTSP 端口、容量（已用/总 GB）、槽位（空闲/总）、状态、最近心跳、版本、操作。
- 删除只对离线节点开放，删节点时连带删掉它名下的云端录像片段记录。

接口：`GET /api/v1/storage-nodes`、`PUT/DELETE /api/v1/storage-nodes/:id`。ZMF 侧 hook：`POST /index/hook/on_node_started|keepalive`（旧 `on_storage_started|keepalive` 兼容）。

### 录制计划 `/recordPlan`

前端 `views/recordPlan/index.vue` 和计划配置子页；后端 `handler/record_handler.go`、`application/record`、`application/playback`；表 `record_plan`、`record_plan_channel`。

按设备管录制，一台设备一条计划，覆盖它的全部视频通道。

- 顶部：搜索设备名或编号、按状态筛选（全部 / 录制中 / 已停止 / 未添加）、批量开启或停止、刷新。
- 列：展开、设备名称（弹性列）、设备编号、在线、通道数、录像状态（`录制中 N/M`、`已停止`、`未添加`）、操作。
- 展开行是 CSS grid 紧凑表，列出通道、流标识、通道在线、录像状态，没开启的通道也列出来。
- 行操作：开启、查看录像（跳 `/cloudRecord?deviceId=&from=recordPlan`）、停止、计划配置（跳 `/recordPlan/config/:deviceId`）。
- 计划配置：录制模式分连续（全时段）和按时段，按时段用周网格 `ScheduleGrid` 选，多段自动合并、跨零点自动拆分；另外配录制格式（PS / MP4 / fMP4）、保留天数、时区。
- 开启时会先把设备的每个视频通道常驻推进 ZMS（复用预览的 `live/start`），再调 ZCS 的 `zstorage/record/start`。后台看护器每 20 秒对一次账，断流补推，ZCS 重启后重下。
- NVR 开了云端录制后 `storage_kind` 自动切成 `cloud`；停止录制不切回来，历史片段还要回放。

接口：`GET /api/v1/record/plans`、`GET /api/v1/record/plans/:deviceId/channels`、`POST /api/v1/record/plans/:deviceId/enable|disable`、`GET/PUT /api/v1/record/plans/:deviceId/schedule`。

### 云端录像 `/cloudRecord`

前端 `views/cloudRecord/index.vue`；后端 `handler/record_handler.go`、`application/record`；表 `cloud_record`。

这页只做检索和清理。Web 端不提供点播回放，回放由桌面客户端直连 ZCS 或走客户端 API。

- 左侧是设备和通道两态的懒加载树，可搜索，只列视频通道；进页面自动展开第一个设备并选中第一个通道。
- 右侧上方是设备 › 通道摘要和日期选择（带今天 / 昨天 / 前天快捷），下面是 24 小时时间轴（6 小时一个刻度，蓝块表示有录像，hover 看时间段）和当天片段列表。
- 从录制计划点「查看录像」进来时，页头有返回箭头。
- 片段列表：时间范围（录制中的片段带标签）、时长、大小、删除。
- 时间轴色块只能看，点了不播放。
- 删除不可恢复，二次确认。删除时按「通道 + 时间段」实时向 ZCS 解析对象 id，真正删成功了才删记录；片段正在回放或还没封口会失败，提示稍后再试；ZCS 里已经查不到这段（被覆盖或重置）就当已删除，直接清记录。
- 批量删除有「删除本通道录像」和「删除本设备录像」，都是全部日期，危险操作要二次确认。
- 保留天数由录制计划决定，这页不单独设置。
- 数据来自 ZCS 的 `on_record_object` 封口回调，看护器还会周期对账补录。

接口：`GET /api/v1/cloud-records?channelId=&start=&end=`（返回片段和 `playBase/channelKey`）、`DELETE /api/v1/cloud-records/:id`、`POST /api/v1/cloud-records/purge?deviceId=|channelId=`。

事件和报警页的「回放」不受这条限制，仍然由后端生成片段地址交给全局播放器，窗口是前后 10 秒。

## 组织管理

设备归属都记在 `zws_catalog` 里，按挂载对象多态存储。区划页和分组页共用 `views/org/CatalogPage.vue`，靠 `kind=region|group` 区分，差异只在区划特有的功能上。展示上一律名称优先、编码折叠。

### 行政区划 `/region`

前端 `views/org/CatalogPage.vue`（`kind=region`）；后端 `handler/catalog_handler.go`、`application/catalog`、`domain/civilcode`、`domain/gbcode`；表 `region`、`catalog`、`region_code_mapping`。

- 左栏是自关联的区划树，懒加载，节点显示名称、编码副文本和挂载设备数角标。
- 树操作：新建根或子节点、编辑、移动（同树内移动，防环）、删除（级联下级，只解除设备挂载，不删设备）。
- 区划编码 2 / 4 / 6 / 8 位，根 2 位，逐级加 2 且以父编码为前缀，按层级自动带入。区划用原始区划码，不派生 20 位国标码。
- 一键建树：省、市、区县三级联选，自动补齐上级链路，已有的跳过。
- 编码映射：维护「区划编码 → 对外 20 位国标码」，仅在「目录带区划」开启时覆盖派生值；对外码类型位须为 216（虚拟组织）。
- 国标目录预览：展示区划、业务分组、区划下挂载的通道三类条目。区划默认不是目录节点（国标编号/上级编号显示 —，只展示区划码），通道挂区划时上级编号 = 平台编号并携带区划码；开启「目录带区划」后区划按 216 节点码派生展示。
- 右栏是选中节点下已挂载的设备，可以多选添加未挂载设备，也可以移除挂载（不删设备）。

接口：`GET /api/v1/regions/children`、`POST /api/v1/regions`、`PUT/DELETE /api/v1/regions/:id`、`PUT /api/v1/regions/:id/parent`、`GET/POST/DELETE /api/v1/regions/:id/devices`、`POST /api/v1/regions/from-civil-code`、`GET /api/v1/regions/civil-codes`、`GET/PUT /api/v1/regions/code-mappings`、`GET /api/v1/catalog/preview`。

### 业务分组 `/group`

前端 `views/org/CatalogPage.vue`（`kind=group`）；后端 `handler/catalog_handler.go`、`application/catalog`、`domain/gbcode`；表 `group`、`catalog`。

和区划页结构一样，分组树加设备挂载、移除。分组编码是 20 位国标节点码，新建用国标编码生成器（根 215、子 216 类型锁死，前缀默认继承平台），序号留空保存时按前缀顺序自动分配；编辑标准 20 位码同样走生成器，历史内部码沿用输入框。业务分组根节点（215）不能直接挂载设备，只有虚拟组织（216）节点可以挂。一键建树、编码映射、国标目录预览是区划独有的，这页没有。

接口：`/api/v1/groups/*` 和 `GET/POST/DELETE /api/v1/groups/:id/devices`。

## 运维管理

平台自身开放能力和全局枚举配置。

### 接入鉴权 `/accessToken`

前端 `views/accessToken/index.vue`；后端 `handler/access_token_handler.go`、`application/accesstoken`；表 `access_token`。

开放 API 用的 Token 管理。

- 列表：名称、Token（掩码）、状态、备注。Token 原文不在列表里显示。
- 操作：启用/停用、重置（换发新 Token，完整串只展示一次）、编辑、删除。
- 新增时名称必填，Token 留空自动生成 32 位十六进制。

接口：`GET/POST /api/v1/access-tokens`、`PUT/DELETE /api/v1/access-tokens/:id`、`PUT /api/v1/access-tokens/:id/enabled`、`POST /api/v1/access-tokens/:id/reset`。

### 数据字典 `/dict`

前端 `views/dict/index.vue`；后端 `handler/dict_handler.go`、`application/dict`；表 `dict_type`、`dict_item`。

全局枚举都在这里维护：设备类型、通道类型、厂商、坐标系、事件类型、级别等。左边是类型列表，右边是该类型的字典项（编码、名称、排序、启用）。业务侧通过 `GET /api/v1/dict/items?type=` 只读使用。

接口：`GET/POST/PUT/DELETE /api/v1/dict/types` 和 `/api/v1/dict/items`。

## 用户管理

账号和「按一级菜单」的权限控制。

### 用户列表 `/user`

前端 `views/user/index.vue`；后端 `handler/user_handler.go`、`application/user`、`application/auth`；表 `user`、`role`。

- 列：用户名、昵称、角色、状态、最后登录。
- 筛选：关键字、角色、状态。分页默认 15 条，可选 10 / 15 / 20 / 50。
- 操作：编辑（昵称、角色、启用）、重置密码、删除。内置管理员和当前登录用户不能删也不能禁用。
- 新增：用户名 3 到 32 位，字母数字和 `._-`，唯一；初始密码至少 6 位；再填昵称、角色、启用。
- 默认账号 `admin/admin`，登录用 JWT，登录后落到 `/devices`。

接口：`POST /api/v1/auth/login`、`GET /api/v1/auth/profile`、`POST /api/v1/auth/logout`、`GET/POST/PUT/DELETE /api/v1/users[/:id]`、`PUT /api/v1/users/:id/password`。

### 角色管理 `/role`

前端 `views/role/index.vue`；后端 `handler/role_handler.go`、`application/role`；表 `role`、`user`。

- 列：角色名称（内置角色带「系统」标记）、菜单权限（一级菜单名 tag，`*` 表示全部）、用户数。
- 编辑名称和一级菜单勾选，内置管理员权限固定；删除内置角色不行，还有用户引用的也会拦住并提示人数。
- 权限码就是 `frontend/src/layout/menu.js` 里的一级菜单 `id`（app / access / media / storage / org / ops / user）。
- 改完权限后，相关用户重新登录生效。

接口：`GET/POST/PUT/DELETE /api/v1/roles[/:id]`、`GET /api/v1/roles/menus`。

## 各页面都会用到的能力

| 能力 | 位置 | 说明 |
|---|---|---|
| 登录与鉴权 | `internal/application/auth`、`middleware/` | JWT，除登录和 hook 外 `/api/v1/*` 都要 Bearer Token |
| 菜单与权限 | `frontend/src/layout/menu.js`、`utils/permission` | 一级菜单即能力域，角色按一级菜单授权 |
| 全局播放器 | `frontend/src/components/player/`（`$player`） | 全站唯一的 `PlayerDialog`，默认 Jessibuca（MSE，H264），遇到 H265 切 `H265Player`（h265web.js WASM）；页面只调 `open` / `openUrl` |
| 电子地图模块 | `frontend/src/components/map/` | `MapCanvas`、`MapPicker` 共用 `olMapBase.js`，高德 XYZ（免 key，GCJ02） |
| 设备图标 | `components/map/deviceIcons.js` | 按类型和状态生成 SVG data URL，不用 PNG |
| JSON 展示 | 全局 `JsonViewer` | 详情里的 `bbox` 和原始报文格式化、复制 |
| 客户端契约 | `api/openapi.json`、`api/gen/gen.mjs` | 契约以此为准，`node api/gen/gen.mjs --check` 检查是否漂移 |
| 插件与代理 | `internal/application/agent`、`pluginaccess`、`procjob` | `zws-agent` 托管插件，`plugaccess` 编译开关门控 |
| 日志 | `zn/util/log`（znet） | 统一结构化日志 |

列表和表格的约定：

- 每列按内容定宽，全表只留一个弹性列（名称这类长文本）。
- 时间 165 到 180，状态 80 到 110，IP/端口 120 到 150，操作列按按钮数预留。
- 长文本用 `show-overflow-tooltip`；父子表用 CSS grid 紧凑表，不嵌套 `el-table`。
- 页头、工具栏、弹性列、空态文案统一，页面不各造一套。

## 代码地图

前端：

```
frontend/src/
├─ layout/menu.js              # 菜单唯一来源
├─ router/index.js             # 路由，没挂组件的走 PlaceholderPage
├─ views/
│  ├─ map/ devices/ alarm/ events/
│  ├─ gbConfig/ agents/
│  ├─ mediaServer/ mediaSession/
│  ├─ infra/ storageNode/ recordPlan/ cloudRecord/
│  ├─ org/CatalogPage.vue      # 区划和分组共用
│  └─ user/ role/ accessToken/ dict/
├─ components/
│  ├─ map/                     # olMapBase / MapCanvas / MapPicker / deviceIcons
│  └─ player/                  # 全局 $player
└─ api/                        # 请求封装和契约生成的类型
```

后端按页面查入口。下表主要表省略统一前缀 `zws_`（`device` 即 `zws_device`）：

| 页面 | HTTP Handler | Application 包 | 主要表 |
|---|---|---|---|
| 电子地图 | `device_handler.go`、`mapconfig_handler.go` | `device`、`mapcfg` | device / device_ext / map_config |
| 报警管理 | `event_handler.go` | `event` | alarm / event / event_type |
| 事件中心 | `event_handler.go` | `event`、`eventingest` | event / event_type / event_subscription |
| 设备接入 | `device_handler.go`、`channel_handler.go` | `device`、`channel`、`access`、`onvif`、`eventsub` | device / access_binding / channel / *_ext / stream_profile |
| 国标配置 | `gbconfig_handler.go` | `gbconfig` | gb_sip_config |
| 插件管理 | `agent_handler.go` | `agent`、`pluginaccess` | agent / plugin |
| 媒体节点 | `media_handler.go` | `media` | node |
| 媒体会话 | `preview_handler.go` | `preview` | 内存会话 |
| 基础设施 | `infra_handler.go` | `infra` | object_store_config / mqtt_config / config.yaml |
| 存储节点 | `media_handler.go` | `media` | node |
| 录制计划 | `record_handler.go` | `record`、`playback` | record_plan / record_plan_channel |
| 云端录像 | `record_handler.go` | `record`、`playback` | cloud_record |
| 行政区划 | `catalog_handler.go` | `catalog` | region / catalog / region_code_mapping |
| 业务分组 | `catalog_handler.go` | `catalog` | group / catalog |
| 接入鉴权 | `access_token_handler.go` | `accesstoken` | access_token |
| 数据字典 | `dict_handler.go` | `dict` | dict_type / dict_item |
| 用户列表 | `user_handler.go` | `user`、`auth` | user / role |
| 角色管理 | `role_handler.go` | `role` | role / user |
| 客户端 API | `client_handler.go` | `clientcatalog`、`preview`、`control`、`playback` | 聚合读取 |

新功能先归到下面某个业务切片里：

| 切片 | 管什么 | 典型表 |
|---|---|---|
| A 物模型与接入 | 设备、通道、码流、绑定 | device / access_binding / channel / *_ext / stream_profile |
| B 能力体系 | 协议操作矩阵、通道能力 | protocol_operation / capability |
| C 目录与归属 | 区划、分组、目录挂载 | region / group / catalog / region_code_mapping |
| D 事件与报警 | 事件类型、事件、报警、订阅 | event_type / event / alarm / event_subscription |
| E 媒体与存储 | 节点、录制、云端录像 | media_server / storage_node / record_plan / cloud_record |
| F 业务叠加 | 路线等（规划中） | route / route_point |
| G 用户与配置 | 用户、角色、密钥、国标、基础设施 | user / role / access_token / gb_sip_config / object_store_config / mqtt_config |

## 维护约定

1. 增删页面先改 `frontend/src/layout/menu.js`，再同步本文。
2. 新页面在对应一级菜单下补一节，写清楚路径、代码位置、功能点、接口。
3. 删页面记到「已经去掉」列表里，不要直接删掉不交代。
4. API 契约改 `api/openapi.json`，然后 `node api/gen/gen.mjs` 生成，`--check` 通过再提交；生成物不要手改。
