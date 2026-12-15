# zws 本体模型

> 本文件是 zws 平台的**唯一设计契约总纲**，由原 5 份文档合并而成（数据模型 ER、设备接入实施计划、前端规范、前端交互规范、页面业务矩阵）。
> 原文档文件已删除；文中「本文 §N」即指本文件对应章节，旧文件名不再有效。
> 修改结构仍遵循 SSOT 顺序：**本文件（设计权威）→ `sql/init_zws_mysql.sql`（唯一建库脚本）→ GORM 模型**。

## 目录

- **§1 数据模型（ER，设计权威）**
  - 0. 总约定
  - 1. 业务切片（新功能必须归入其一）
  - 2. 表定义
  - 3. ER 图
- **§2 设备接入实施计划**
  - 分批（每批独立验收，可真机验证）
  - 扩展点与后续规划（国标级联 / 设备接入插件）
  - 关键技术决策
- **§3 前端规范（视觉 / 布局 / 菜单）**
  - 1. 设计令牌（颜色 / 字体 / 圆角 / 阴影）
  - 2. 布局骨架
  - 3. 菜单规范（双列侧栏）
  - 4. 登录页
  - 5. Element UI 主题
  - 6. 约定
  - 7. 独立前端模块
  - 8. 电子地图设备图标规范
- **§4 前端交互规范（页面展示契约）**
  - 1. 字段三层（硬规则，全局适用，不可协商）
  - 2. 列表页模板（每页必须登记这些，缺一不许写 Vue）
  - 3. 排序
  - 4. 分页
  - 5. 删除规范
  - 6. 状态
  - 7. 页面文案边界（内部决策不上 UI）
  - 8. 与 AI 的协作方式（避免"AI 猜列"跑偏）
  - 9. 已登记页面一览
- **§5 页面业务矩阵**
  - 页面清单（对应前端 menu.js）
  - 字段 / 筛选 / 能力依赖

---
## 1. 数据模型（ER，设计权威）

> 本节是数据库设计的**唯一权威（SSOT）**。改结构顺序：本节 → `sql/init_zws_mysql.sql`（唯一建库脚本）→ `internal/infrastructure/persistence/model/`（GORM 模型）。
>
> 当前进展：A 物模型接入 / B 能力体系 / C 目录归属 / D 事件报警 / E 媒体·录制·回放 / G 用户与配置 的表均已落地；表级与列级 DDL↔GORM 已对齐。新增结构按本节逐步扩展。

### 0. 总约定

- 表前缀统一 `zws_`。
- 主键 `id BIGINT AUTO_INCREMENT`。
- 时间字段一律 `VARCHAR(50)`，格式 `2006-01-02 15:04:05`（不私自改 DATETIME，全局性改动单独立项）。
- 字符集 `utf8mb4` / `utf8mb4_unicode_ci`；引擎 InnoDB。
- 软状态用 `TINYINT(1)`（如 `enabled`），不建 `is_deleted` 通用列，删除留待各业务切片按需设计。
- 禁止业务代码 `CREATE/ALTER TABLE`；建库唯一入口 `sql/init_zws_mysql.sql`。

### 1. 业务切片（新功能必须归入其一）

| 切片 | 状态 | 涉及表 |
|---|---|---|
| G 用户与配置 | **登录、用户/角色、接入鉴权已实现**；国标 SIP 配置、数据字典、对象存储/MQTT 配置已建表 | `zws_user`、`zws_role`、`zws_access_token`、`zws_gb_sip_config`、`zws_dict_type`、`zws_dict_item`、`zws_object_store_config`、`zws_mqtt_config` |
| A 物模型与接入 | **本期实现（第 1 批）** | `zws_device`、`zws_access_binding`、`zws_channel`、`zws_device_ext`、`zws_channel_ext`、`zws_stream_profile` |
| B 能力体系 | **本期实现（第 1 批）** | `zws_protocol_operation`、`zws_capability` |
| C 目录与归属 | **本期实现** | `zws_region`、`zws_group`、`zws_catalog`、`zws_region_code_mapping` |
| D 事件与报警 | **表已建（批次 3 起写入）** | `zws_event_type`、`zws_event`、`zws_alarm`、`zws_event_source`、`zws_event_subscription` |
| E 媒体与存储 | 节点 + 录制/云端录像本期实现 | `zws_media_server`、`zws_storage_node`、`zws_record_plan`、`zws_record_plan_channel`、`zws_cloud_record` |
| F 业务叠加 | 待实现 | （后续登记） |
| H 插件与代理接入 | **本期实现（P1 起，受 `plugaccess` 编译开关门控）** | `zws_agent`、`zws_plugin`（并扩展 A 切片 `zws_access_binding.plugin_instance_id`） |

### 2. 表定义

#### 2.1 `zws_user` — 用户（切片 G）

| 字段 | 类型 | 说明 |
|---|---|---|
| id | BIGINT PK AI | 主键 |
| username | VARCHAR(64) UNIQUE | 登录名 |
| password | VARCHAR(100) | bcrypt 哈希（60 字节，留余量） |
| role_id | BIGINT | 角色 id → `zws_role.id`（默认 1 = 内置管理员） |
| nickname | VARCHAR(64) | 昵称 |
| enabled | TINYINT(1) | 1 启用 / 0 禁用 |
| last_login | VARCHAR(50) | 最后登录时间 |
| create_time | VARCHAR(50) | 创建时间 |
| update_time | VARCHAR(50) | 更新时间 |

唯一约束：`uk_user_username(username)`；外键 `fk_user_role(role_id) → zws_role(id)`（RESTRICT，角色被引用不可删）。

种子：`admin / admin`（bcrypt cost=10，role_id=1）。重置密码：`go run ./cmd/hashpass <新密码>`。

#### 2.2 A 切片：设备与接入（第 1 批）

**`zws_device` 设备**（物理资产，稳定信息）— 关键列：

| 字段 | 类型 | 说明 |
|---|---|---|
| id | BIGINT PK AI | 主键 |
| internal_code | VARCHAR(32) UK | 平台内码 `D…`（对外身份/流名/事件） |
| gb_code | VARCHAR(20) | 国标设备码（`NULLIF('')` 函数唯一索引，空可并存） |
| name / manufacturer / model / firmware / serial_number | — | 设备静态信息 |
| device_type | VARCHAR(64) | 字典 device_type |
| storage_kind | VARCHAR(16) | 存储来源：`cloud` 云端（ZCS）/ `device` 设备本地（NVR）；回放按此反查链路 |
| online / enabled / status | TINYINT/TINYINT/VARCHAR | 运行时在线 / 启用 / 注册状态 |

**`zws_access_binding` 接入绑定**（设备 1:1）：`device_id` 唯一；`protocol`(gb28181/onvif/plugin) + `external_id`（GB码/ONVIF地址/插件 deviceUID）复合唯一（`NULLIF('')`）；`config_json` 存协议凭据（对外脱敏）；`last_seen` 心跳(unix ms)。插件接入（H 切片）：`protocol='plugin'`、`mode='active'`、`plugin_instance_id`（VARCHAR(32)，约定最长 32、超长截断）关联运行期 `zws_plugin.instance_id`、`config_json={driverParams,protocol:厂商协议}`。

**`zws_channel` 通道**：`internal_code` UK、`gb_code`（函数唯一）、`external_key`（协议侧标识：GB 通道号 / ONVIF 物理视频源 `videoSourceToken` / 插件通道号）、`(device_id, external_key)` 复合唯一（函数唯一，空串按 `NULLIF` 处理，同步幂等的数据库兜底）、`kind`（video_sensor 等）、`online/status`；`device_id` 外键。
> 归一化：**一个物理视频源 = 一个通道**（ONVIF 同源的多个 profile 不再拆成多个通道）；通道默认名 `<设备名称>_channel_<物理通道号>`（与国标兜底命名一致），用户改名在重同步时保留。
> 在线联动：**设备置离线时其通道一并置离线**（`online=0/status=OFF`，同事务）；设备恢复后由协议同步回填通道在线状态。通道自身没有心跳，不做独立在线判定。
> 不变量：通道归属只认 `zws_catalog`（C 切片）；`channel_ext.gb_json` 是协议原始存档，禁止用于归属查询。

**`zws_device_ext` / `zws_channel_ext`**：经纬度、地图层级、PTZ 类型、方位、`gb_json`、`extra_json` 等易变信息（与主表 1:1）。
> `zws_channel_ext` 另存 GB 目录上报的归一化字段：`civil_code`（区划码）、`gb_parent_id`（设备上报父节点，可 `/` 分隔多值）、`gb_business_group`（业务分组码）。三者**只用于自动挂载推导与未来级联推送**，不参与归属查询（归属唯一事实源仍是 `zws_catalog`）。

**`zws_stream_profile` 码流**：`(channel_id, role)` 唯一，`role ∈ main/sub/third`（主/子/第三码流）；`selector_json` 存协议选择器（ONVIF：`{"profileToken":"…","videoSourceToken":"…"}`；事件按通道 `external_key` 归属，预览按 `role` 选择 profile）。

#### 2.3 B 切片：能力体系（第 1 批）

- **`zws_protocol_operation`**（静态）：`(protocol, operation)` 主键，声明协议实现了哪些操作。种子本期为 `play/event/ptz/preset`（gb28181、onvif、plugin）+ **`record/playback`（设备侧录像检索/回放：gb28181 P1a、onvif Profile G P1b 均已实现）**。**云台与预置位供客户端播放器使用，web 播放器不接入**。设备侧录像回放由 `domain/port.PlaybackDriver` 提供（GB / ONVIF 已实现）；云端录像回放（ZCS）已实现且不走该矩阵。
- **`zws_capability`**（三态）：`(channel_id, operation)` 唯一，`supported ∩ configured ∩ available` 才可用。**唯一推演入口** `channel.DeriveCapabilities(协议矩阵 ∩ 设备/插件声明, PTZType, 是否设备本地存储)`，三条同步各自整表覆盖写入：GB 目录同步（`access.OnCatalog` 与 IPC 兜底通道）、ONVIF 同步（`syncWithClient`）、插件通道同步（`pluginaccess.syncChannels`，manifest 能力映射 live→play、ptz→ptz+preset、arm|disarm→event、record_query→record、playback→playback 后与矩阵取交集）。`ptz/preset` 需 `channel_ext.ptz_type>0`；`record/playback` 指设备侧录像，仅设备本地存储（NVR）通道。业务与展示侧**只读**该表，不得自行拼装能力。

#### 2.4 G 切片：国标 SIP 配置

**`zws_gb_sip_config`**（单行 id=1）：`ip/port/domain/device_id/password/alarm/require_pre_register/transport/stream_mode/auto_mount_catalog`。批次 3 起 SIP 服务器从此表读配置。
`auto_mount_catalog`（默认 0）：设备上报目录（Catalog）时，按通道上报的 `CivilCode` 自动补齐区划树并把设备/通道挂到区划节点；关闭则只落库不挂载。

**`zws_gb_code_seq` 国标编码序号分配**（原子自增，服务端本地设备/通道编码生成用）

- `prefix VARCHAR(14)` **PK**：编码前缀 = 中心(8) + 行业(2) + 类型(3) + 网络(1)
- `next_seq BIGINT`：下一个可用序号（按 prefix 原子取号，事务内 `SELECT … FOR UPDATE`）
- `update_time VARCHAR(50)`
- 用途：GB 设备/通道已有上报码，不生成；ONVIF/自建设备无国标码时，按本表取 6 位序号拼出 20 位（`gbcode.New`）。前缀来源 `zws_gb_sip_config.device_id[:10]`；SIP 未配置则不生成。

#### 2.5 G 切片：数据字典（第 2 批）

- **`zws_dict_type`**：`code`（唯一）`/name/remark/builtin/sort`。内置类型 `builtin=1` 可停用不可删。
- **`zws_dict_item`**：`(type_code, value)` 唯一，`label/sort/enabled/builtin`。
- 内置类型与种子项：
  - `device_type`：枪机/半球/球机/遥控枪机/遥控半球/多目全景/多目分割/NVR/其他
  - `channel_type`：可见光/热成像/红外/测温/其他
  - `coordinate_system`：WGS84/CGCS2000/GCJ02/BD09
  - `manufacturer`：海康/大华/宇视/华为/其他
- 第 2 批只需**只读**接口 `GET /api/v1/dict/items?type=&enabled=` 供下拉；字典页 `/dict` 的增删改后续实现。

#### 2.6 D 切片：事件与报警（表已建，批次 3 起写入）

> `sql/init_zws_mysql.sql` 与 GORM 模型（`model/event.go`）已按本节定义建表；批次 3 起由 GB28181 报警/位置回调写入 `zws_event/zws_alarm`，订阅状态写 `zws_event_subscription`。批次 4 起 ONVIF PullPoint 事件同表写入（`source=onvif`）。
> 事件时间用 `BIGINT` 毫秒（unix ms，与 `zws_access_binding.last_seen` 一致）；记录时间沿用 `VARCHAR(50)`。

**`zws_event_type` 事件类型（静态注册表 + 种子）**

- `code` PK（motion / line_crossing / intrusion / region_entrance / region_exiting / loitering / video_loss / tamper / audio_abnormal / face / plate / scene_change / defocus / alarm_input / other …）
- `name`、`category`（alarm/info）、`severity`（critical/major/warning/info）
- `alarm_eligible`（是否投影为报警）、`requires_video`、`sort`、`enabled`
- `create_time/update_time VARCHAR(50)`
- **级别（severity）是类型属性，入库时以字典为准**（协议侧上报值仅兜底）；未注册类型统一落 `other`（原始码保留在 `raw_json`），`other` 不投影报警。种子含 `alarm`（GB 未识别报警类型的兜底码，`alarm_eligible=1`）。
- **统一入库**：GB 报警 / ONVIF 事件 / 插件 MQTT 事件三条路径都只把上报转换成 `event.IngestInput`，交给 `application/eventingest.Service.Ingest` 一处做「字典归一 → 是否投影报警 → 事件与报警同事务落库」（`EventRepository.SaveEventWithAlarm`，报警 `event_ref` 回填事件 id，任一失败整体回滚；自然键命中重复则都不写）。

**`zws_event` 事件（统一信封）**

- `id` PK AI（**事件身份即平台自增 id**，不设外部事件号；各协议只负责把事件落到这一行）
- `device_id` FK→device（级联删）；`channel_id` FK→channel（可空，**ON DELETE SET NULL**：通道重同步被删时保留历史事件/报警，靠冗余 `channel_internal_code` 展示）
- `event_type VARCHAR(64)`（指向 event_type.code；入库前按字典归一，未注册一律落 `other`）
- `severity VARCHAR(16)`、`status VARCHAR(16)`（new/handled/ignored）
- `occurred_at BIGINT`、`received_at BIGINT`（ms）
- `device_internal_code / channel_internal_code`（冗余，便于检索）
- `bbox_json TEXT`、`image_url VARCHAR(1024)`（**存对象 key**，如 `events/<内码>/YYYY/MM/DD/<事件图>.jpg`；查询出参时按对象存储配置现生成访问地址——配了 `public_base` 给直链，否则短时预签名；`http(s)://` 开头的历史/外部 URL 原样返回）、`raw_json LONGTEXT`
- `source VARCHAR(16)`（gb28181/onvif/plugin，来源协议）
- `create_time VARCHAR(50)`
- 索引：`(device_id,occurred_at)`、`(channel_id,occurred_at)`、`(event_type,occurred_at)`；**幂等唯一键 `uk_event_dedup(source, device_internal_code, channel_internal_code, event_type, occurred_at)`**——同一来源同一通道同类型同一毫秒视为同一条（挡住 MQTT QoS1 重复投递、GB 报警重发），冲突则不重复投影报警。
- 删除联动：清空事件（`/events/purge`）或删设备（事件随外键级联）时，**同步删除对象存储中的事件图片**（先收集 key、库删成功后尽力删除，失败只记日志）。只清报警（`/alarms/purge`）不动事件，也不删图片。

**`zws_alarm` 报警（处置投影，与事件 1:1，仅 alarm_eligible 事件生成）**

- `id` PK AI；`event_ref BIGINT` UK FK→event.id（级联删；报警通过事件 id 关联，不另存事件号）
- `device_id`、`channel_id`（可空）、`alarm_code VARCHAR(64)`（=event_type）
- `severity`、`alarm_time BIGINT`（ms）
- `device_internal_code / channel_internal_code`（冗余）
- `longitude/latitude DECIMAL(10,7)`（沿用设备/通道扩展的坐标精度）、`bbox_json TEXT`
- `status VARCHAR(32)` 默认 `unhandled`（unhandled/handled/ignored）
- `handled_by VARCHAR(128)`、`handled_at BIGINT`、`remark VARCHAR(255)`
- `create_time VARCHAR(50)`
- 索引：`(alarm_time)`、`(status)`、`(device_id)`；UK `event_ref`。

**`zws_event_source` 事件来源（可配置，批次 4 起用于 ONVIF 事件通道/来源映射）**

- `id` PK AI；`device_id` FK→device（级联删）；`channel_id` FK→channel（可空，级联删）
- `kind VARCHAR(32)`（gb_alarm / onvif_pullpoint …）、`external_key VARCHAR(255)`
- `enabled TINYINT(1)`、`config_json TEXT`
- `create_time/update_time VARCHAR(50)`

**`zws_event_subscription` 订阅/布防状态（核心）**

- `id` PK AI；`device_id` FK→device（级联删）
- `protocol VARCHAR(16)`（gb28181/onvif）
- `kind VARCHAR(32)`：GB=`catalog|mobile_position|alarm`；ONVIF=`event`
- `enabled TINYINT(1)` 默认 0（是否启用订阅）
- `cycle_sec INT`（GB SUBSCRIBE 有效期/刷新周期，默认 60）
- `interval_sec INT`（mobile_position 上报间隔，默认 0）
- `remote_id VARCHAR(128)`（GB Call-ID / ONVIF SubscriptionReference）
- `status VARCHAR(16)`（active/pending/ended/error；`pending` = 插件重启丢会话后待重新下发，探活对账重试直至成功）
- `last_error VARCHAR(500)`、`last_notify BIGINT`（ms）、`expire_at BIGINT`（ms）
- `create_time/update_time VARCHAR(50)`
- 唯一键 `uk_sub_device_kind (device_id, kind)`；索引 `(device_id)`。

**订阅生命周期（批次 3/4 实现）**

1. 设备上线（GB REGISTER 成功 / ONVIF 连接成功）后，平台对 `enabled=1` 的 kind 自动 `SubscribeEvents`，写回 `remote_id/status=active/expire_at`。
2. 定时刷新（GB SUBSCRIBE 到期前重订）；`last_notify` 记最近一次 NOTIFY/Pull。
3. 关闭订阅：`UnsubscribeEvents`，`status` 置 ended，`enabled=0`。
4. 事件到达：驱动把上报转换为 `event.IngestInput` → `eventingest.Service.Ingest` 按字典归一写入 `zws_event`，`alarm_eligible` 事件同事务投影 `zws_alarm`。


#### 2.7 E 切片：媒体节点与存储节点（自注册）

> 节点由各自服务通过 **hook（启动注册 + 心跳）** 自动 upsert 入库，页面只做**改名 + 查看状态 + 删除离线节点**，不做启停/远程控制。
> 删除仅针对**离线节点**（清理脏数据）：条件删除（`online=0` 才删，堵住与心跳的竞态）；在线节点置灰不可点、后端拒绝。
> **删除存储节点时连带删除其名下云端录像片段记录**（`zws_cloud_record.storage_node_id` 为字符串快照，按 NodeID / IP 两值匹配；离线节点的片段已不可回放，留着即悬空数据）。删媒体节点不影响录像记录。
> 在线判定：hook 心跳刷新 `online=1` 与 `last_hb`；后台巡检 `last_hb` 超过窗口（心跳 30s×3 ≈ 90s）未刷新置 `online=0`。
> `secret` 为敏感字段，GORM/出参均 `json:"-"`，永不下发前端。

**`zws_media_server` 媒体节点（ZMS）** — 来自 `on_server_started / on_server_keepalive`

- `id` PK AI；`media_server_id VARCHAR(64)` UK（ZMS 自报 `mediaServerId`）
- `name VARCHAR(128)` 展示名（默认「ZMS-<ip>」，用户可改，重注册保留）
- `ip / hook_ip VARCHAR(64)`；`secret VARCHAR(128)` 敏感
- 端口：`http_port / http_ssl_port / rtsp_port / rtsp_ssl_port / rtmp_port / rtmp_ssl_port / srt_port / webrtc_port_min / webrtc_port_max INT`
- 能力：`enable_rtsp / enable_rtmp / enable_hls / enable_srt / enable_webrtc TINYINT(1)`
- `version VARCHAR(32)`；`online TINYINT(1)`；`last_hb BIGINT`(ms，与 `access_binding.last_seen` 一致)
- `create_time / update_time VARCHAR(50)`

**`zws_storage_node` 存储节点（ZCS）** — 来自 `on_storage_started / on_storage_keepalive`

- `id` PK AI；`node_id VARCHAR(128)` UK（**统一节点标识 `<ip>_<server_id>`**：ZCS 上报的对外 IP + 自报 `mediaServerId`。ZCS 缺省 `server_id` 都是 `zcs_server`，不能作为分布式唯一身份，必须并入 IP）
- `name VARCHAR(128)`（默认「ZCS-<ip>」，可改，重注册保留）；`ip / hook_ip`；`secret VARCHAR(128)` 敏感
- `http_port / rtsp_port INT`（控制端口 / RTSP 回放端口）
- 容量：`capacity_gb / used_gb BIGINT`；`slots / free_slots INT`（槽位总数 / 空闲）
- `playback_app VARCHAR(32)` 默认 `playback`（RTSP 回放 app）
- `version VARCHAR(32)`；`online TINYINT(1)`；`last_hb BIGINT`(ms)
- `create_time / update_time VARCHAR(50)`

#### 2.8 G 切片：基础设施配置（对象存储 / MQTT）

> 事件管道（事件图片归档、事件消息推送）使用的单行配置；页面 `/infra` 只做配置编辑与连通性检查。
> 敏感字段（`secret_key`、`password`）不出参；保存时留空表示不修改。
> **配置只保留「必要且常用」字段**：驱动恒为 MinIO / S3 兼容（不再有 noop/s3 选择）、path-style 固定开、MQTT 的 ClientID 前缀/QoS/KeepAlive/TLS 用固定合理值（`zws-<rand>` / QoS 1 / 30s；TLS 由 broker 的 `ssl://` scheme 决定），不开放页面配置，避免无效下拉与认知负担。
> 本批只落配置与配置校验；事件管道对接（上传/发布）在事件分发批次使用这两张表。
> **MySQL / Redis 连接参数属于部署配置（`configs/config.yaml`），不入库**；`/infra` 页面可修改并写回配置文件，保存后需重启服务生效（MySQL/Redis 当前状态由运行时连接 ping 得到）。MySQL 字符集固定 `utf8mb4`、连接池用 `database/sql` 缺省值；Redis 单库（db 0），均不开放配置。

**`zws_object_store_config` 对象存储配置**（单行 id=1）

- `id` BIGINT PK（固定 1）
- `enabled TINYINT(1)`、`endpoint VARCHAR(255)`、`bucket VARCHAR(128)`
- `access_key VARCHAR(128)`、`secret_key VARCHAR(256)`（敏感）
- `use_ssl TINYINT(1)`、`public_base VARCHAR(255)`（直链前缀，可空）
- `create_time / update_time VARCHAR(50)`

**`zws_mqtt_config` 消息队列配置**（单行 id=1）

- `id` BIGINT PK（固定 1）
- `enabled TINYINT(1)`、`broker VARCHAR(255)`（`tcp://host:1883` / `ssl://host:8883`）
- `username VARCHAR(128)`、`password VARCHAR(256)`（敏感）
- `topic_prefix VARCHAR(128)`（必须与插件侧一致，缺省 `zws/events`）
- `create_time / update_time VARCHAR(50)`

#### 2.9 C 切片：目录与归属（行政区划 / 业务分组 / 目录挂载）

> 本期实现。归属**唯一事实源**为 `zws_catalog`（多态多挂载）；`zws_region` / `zws_group` 各自自关联成树。
> 旧工程「目录归属查 `channel_ext.gb_json` / civilCode 存通道扩展」的模式**不复制**（`civil_code` 等上报字段只作自动挂载/级联推导）。
> 不设「资源组」第三棵树：区划（组织位置）+ 业务分组（业务归属）两棵树已覆盖旧平台的全部实际用途。

**编码总则（唯一解析入口 `internal/domain/gbcode`）**

- 20 位：中心(8) + 行业(2) + 类型(3) + 网络(1) + 序号(6)；类型 `200`=平台、`215`=业务分组、`216`=虚拟组织、`131`=摄像机，类型 `<200` 为通道类。
- 解析/生成/类型判定一律走 `gbcode.Decode / TypeCode / IsGroupNode / IsChannel / New`，**禁止业务代码散落 substring**。
- 交互原则：**名称优先、编码折叠**——树/列表主显名称，编码放副文本/悬浮提示；编码默认自动生成，仅在「高级」里允许覆盖；用户无需记忆国标码。

**`zws_region` 行政区划（自关联树）**

- `id` BIGINT PK AI；`parent_id` BIGINT NULL，FK→`zws_region(id)` **ON DELETE SET NULL**
- `code` VARCHAR(20) **UNIQUE**（区划码，**纯数字，长度 ∈ {2,4,6,8}**）；`name` VARCHAR(128)；`sort` INT 默认 0
- `create_time / update_time VARCHAR(50)`
- 索引 `idx_region_parent(parent_id)`。
- 校验：根节点 2 位；子节点**以父节点编码为前缀**且长度 = 父 + 2（省 2 → 市 4 → 区 6 → 基层 8）。8 位为基层自编号，用户可自定后两位。区划原始码只存库与展示（`CivilCode`）；**对外目录编号（`BuildCatalog` 的 `DeviceID/ParentID`）一律 20 位国标码**（映射优先、否则按规则推导），节点自身与子节点/挂载通道的父编号同一口径。
- 「一键建树」按区划编码自动补齐上级链路（数据源 `internal/domain/civilcode`，已内嵌）。
- 「移动节点」：**只允许同父级内调序**，跨级移动拒绝（`ErrRegionMoveParent`；层级编码与上级前缀绑定，跨级会让编码脱节，需删后重建）；目标不得为自身或子树成员。编辑时编码留空或未改动保留原区划码，只有改编码才校验父前缀层级。

**`zws_group` 业务分组（自关联树）**

- 结构同 `zws_region`：`id / parent_id(FK→zws_group SET NULL) / code(VARCHAR(20) UNIQUE) / name / sort / 时间`。
- `code` 即 **20 位国标节点码**：根节点类型 `215`（业务分组），子节点类型 `216`（虚拟组织）；默认按 `gbcode.New` 自动生成，允许高级覆盖，但覆盖值必须通过 `gbcode.IsGroupNode` 校验且不入重。
- 「所属业务分组（215 根）」由祖先链推导（沿 `parent_id` 上溯到根），**不冗余落列**，避免移动/改码后不一致；级联推送时按需计算。
- 移动：同树内改父，禁止移动到自身或子树，编码不变；编辑时编码留空或未改动保留原国标码。

**`zws_catalog` 目录挂载（多态多挂载）**

- `id` BIGINT PK AI
- `region_id` BIGINT NULL，FK→`zws_region` **ON DELETE CASCADE**
- `group_id` BIGINT NULL，FK→`zws_group` **ON DELETE CASCADE**
- `target_type` VARCHAR(16)（`device` / `channel`；手动挂载与 ONVIF 用 `device`，自动挂载按 GB 上报区划挂 `channel`）
- `target_id` BIGINT（多态，应用层保证对象存在）
- `sort` INT 默认 0；`create_time VARCHAR(50)`
- 唯一键：`uk_catalog_region(region_id,target_type,target_id)`、`uk_catalog_group(group_id,target_type,target_id)`（NULL 互不冲突）。
- 索引 `idx_catalog_target(target_type,target_id)`。
- 应用层不变式：`region_id` / `group_id` **恰好一个非空**；同一设备可挂多个节点（「多挂载」），同节点不重复。
- **⚠ 多态清理不变式**：`target_id` 多态**无外键**，删设备/通道时必须**应用层清理**对应 catalog 行，否则产生孤儿。
  删设备时在 `DeviceRepository.DeleteDevice` 事务内一并删除 `(target_type='device' AND target_id=设备id)` 与该设备各通道的
  `(target_type='channel' AND target_id∈通道ids)` 行；删区划/分组节点时其 catalog 行由 FK `ON DELETE CASCADE` 自动清除（不删设备本身）。

**自动挂载（`auto_mount_catalog` 开关）**

- GB 目录上报时把 `CivilCode` / `ParentID` / `BusinessGroupID` 归一化落 `zws_channel_ext`（见 §2.2）。
- 开关开启：按 `civil_code` 经 `civilcode.Ancestors` 补齐区划树（同「一键建树」），并把该**通道**挂到对应区划节点（幂等）。**每次上报先清该通道旧的区划挂载再挂新值**（`RemoveChannelRegionMounts`）：`civil_code` 变化时旧挂载随之解除、不会同时挂在新旧区划；清空或无法识别时只清不挂；只动区划挂载，不动分组/设备挂载。
- 业务分组挂载：仅当上报的 `gb_business_group` 已存在于本平台分组树时挂载，不存在则不凭空造组（保守策略）。
- 开关关闭：只落库，不建树、不挂载。

**`zws_region_code_mapping` 区划→对外国标码映射（可空，单期仅配置）**

- `region_id` BIGINT **PK**，FK→`zws_region` **ON DELETE CASCADE**
- `gb_code` VARCHAR(20) NOT NULL（对外国标码，20 位数字；未配置则按默认规则推导）
- `update_time VARCHAR(50)`
- 推导规则：有映射用映射；无映射用 `gbcode.RegionNode(区划码)`（区划码补 8 位中心 + 行业 `00` + 类型 `216` + 网络 `0` + 序号 `000000`）。
- 本期只落配置并在 `/region` 页维护，供未来国标级联使用（**真实 SIP 级联本期不做**）。

#### 2.10 E 切片：录制与云端录像（录像计划 / 录像记录 / 云端录像片段，三层解耦）

> 录制统一由 **ZCS** 承担（默认 MPEG-PS 落盘 + RTSP 回放；format 支持 PS/MP4/fMP4）。ZMS 只做实时预览转封装。
> **三层解耦**：**计划表**（配置，何时录/保留/格式）→ **记录表**（每通道运行态：计划应录 vs 实际录制）→ **片段表**（封口数据，格式无关、以 locator 为身份）。
> **时段编排**：计划可 `continuous`（全时段）或 `scheduled`（按时段）；时段规则存 `zws_record_schedule`，多规则取**并集**（保存即区间合并归一化）。跨零点在 `00:00:00` 物理切块（由 ZCS 保证目录日期=数据时间）。计划应录状态由 zws 分钟级调度器计算并回写记录表 `active_state`；实际录制状态由看护器按 ZCS 对齐回写 `rec_state`。
> **封口登记**：ZCS `on_record_object`（`format` 缺省/0 视为 PS，兼容旧版 `on_record_ps`；`locator` 为片段身份，PS=`slot:<id>`，MP4/fMP4=对象路径；`period_key` 为归属日 YYYY-MM-DD）。看护器另以 `record/query` 周期对账补录漏收片段——**只按 `(channel_key, locator)` 补缺失，不覆盖 webhook 已登记段**。
> **设备删除联动**：删设备前（通道随设备级联删除前）停止该设备各通道的 ZCS 录制任务并释放预览引用，删除其云端录像片段（物理删除按片段所属存储节点删槽位/对象，尽力而为；失败不影响记录清理），并清空计划/时段/通道记录。**通道重同步导致的通道行删除不清理录像**（通道可能只是临时未上报）。
> 对账口径：`record/query` 只返回**已封口**对象（ZCS `state=SEALED`），单次上限 256 条；平台以回看窗口按 1 小时切片查询，避免截断。

**`zws_record_plan` 录像计划**（配置层，一台设备一条）

- `id` BIGINT PK AI
- `device_id` BIGINT **UK**（一台设备一条）；`device_internal / device_gb_code VARCHAR(64)` 快照（展示用）
- `mode TINYINT`：0 连续录制 / 1 按时段
- `time_zone VARCHAR(64)`：时段判定时区，默认 `Asia/Shanghai`
- `retention_days INT`：保留天数，0=用全局默认；支持重点通道独立配置
- `record_format TINYINT`：录制格式 1 PS（默认）/ 2 MP4 / 3 fMP4
- `enabled TINYINT(1)`：1 计划启用 / 0 停止
- `remark VARCHAR(255)`；`create_time / update_time VARCHAR(50)`

**`zws_record_schedule` 录像时段规则**（计划子表，多规则取并集）

- `id` BIGINT PK AI；`plan_id BIGINT`
- `days_of_week VARCHAR(20)`：生效周几 CSV，`0=周日..6=周六`，空=每天
- `start_min INT`（0..1439）/ `end_min INT`（1..1440，1440=次日 00:00）
- `enabled TINYINT(1)`；`create_time / update_time VARCHAR(50)`

**`zws_record_plan_channel` 录像记录**（运行态，每视频通道一条）

- `id` BIGINT PK AI；`plan_id / device_id / channel_id BIGINT`
- `channel_internal VARCHAR(64)` 通道内码；`channel_key VARCHAR(160)` **UK**：`<设备内码>_<通道内码>`（= 预览流名 = ZCS `channel`）
- `active_state TINYINT`：0 计划不应录 / 1 计划应录（调度器按时段计算回写）
- `rec_state TINYINT`：0 未录制 / 1 录制中 / 2 异常（看护器回写）
- `storage_node_id VARCHAR(128)`：承载该通道录制的存储节点；`last_start_ms BIGINT`：最近一次下发起录时间
- `create_time / update_time VARCHAR(50)`

**`zws_cloud_record` 云端录像片段**（封口回调登记，格式无关）

- `id` BIGINT PK AI
- `device_id / channel_id BIGINT`（**真实落值**，用于按通道+时间检索）
- `device_internal / channel_internal / channel_key VARCHAR(160)`
- `format TINYINT`：1 PS / 2 MP4 / 3 fMP4
- `locator VARCHAR(512)`：存储定位（**片段身份，由 ZCS 生成、平台当不透明字符串**）——PS=`slot:<id>`，MP4/fMP4=对象路径。多盘位下 locator 由 ZCS 保证节点内唯一（可带盘位前缀），平台不按 `slot:` 前缀强解析
- `slot_id BIGINT`：ZCS 槽位号（PS 专用，非 PS 为 0；仅作兼容展示/回退，删除与回放优先按 `record/query` 解析出的 object id）
- `period_key VARCHAR(16)`：归属日 `YYYY-MM-DD`（本地时区，目录/按天聚合）
- `start_ms / end_ms / duration_ms / size_bytes BIGINT`（**统一毫秒**，无秒/毫秒混用）
- `storage_node_id VARCHAR(128)`：所属存储节点标识（`<ip>_<server_id>`）；`status TINYINT`：1 录制中 / 2 正常 / 3 残片
- `create_time VARCHAR(50)`
- 约束：`UNIQUE KEY (storage_node_id, channel_key, locator)`（**片段身份必须含节点**：各 ZCS 的槽位号独立编号，离开节点维度会跨节点互相覆盖）；`KEY (channel_id, start_ms)`（天时间轴查询）；`KEY (channel_id, period_key)`（按天聚合）；`KEY (start_ms)`。回放/删除/对账一律按片段的 `storage_node_id` 路由到所属节点，不用“第一台在线节点”。

#### 2.11 G 切片：角色与接入鉴权

> 角色权限为**一级菜单（能力域）可见性**，权限码与 `frontend/src/layout/menu.js` 的 `primaryMenus[].id` 一一对应：`app / access / media / storage / org / ops / user`。
> 本批只做菜单可见性（登录返回权限码，前端侧栏按权限过滤）；接口级鉴权后续接入。

**`zws_role` 角色**

- `id` BIGINT PK AI
- `name VARCHAR(50)` UK
- `authority VARCHAR(512)`：`*` 表示全部菜单；否则为 JSON 数组（菜单码），如 `["access","media"]`
- `builtin TINYINT(1)`：1 = 内置管理员角色（固定全部权限，不可删除）
- `create_time / update_time VARCHAR(50)`

种子：`(1, '管理员', '*', 1)`；内置角色权限固定，仅名称可改。
校验：菜单码必须在上述 7 个之内；删除角色前若仍有用户引用则阻断（DB 外键 RESTRICT + 应用层提示）。

**`zws_access_token` 对外接入密钥**

> 供外部集成方携带（如推/拉流 URL 的 `?token=`）的凭证。列表**只回显掩码**（如 `abcd****wxyz`），完整串仅在「新建 / 重置」时返回一次。

- `id` BIGINT PK AI
- `name VARCHAR(128)` 集成方名称
- `token VARCHAR(128)` UK（密钥串，长度 ≤128，不含英文逗号）
- `enabled TINYINT(1)` 默认 1；停用即失效
- `remark VARCHAR(255)`
- `create_time / update_time VARCHAR(50)`

**权限码解析规则**

- `role_id = 1`（内置管理员）或 `authority = '*'` → 返回全部菜单码。
- 其余按 JSON 数组解析并去重、过滤未知码；解析失败视为无权限。
- 登录 / `GET /api/v1/auth/profile` 返回用户角色与权限码；前端侧栏据此只渲染有权限的一级菜单。

#### 2.11 G 切片：电子地图配置（默认中心点）

> 单行（`id=1`）。页面 `/map` 进入时读取该中心点/缩放作为初始视野；用户在工具栏「设为默认中心」保存当前视图中心+缩放。
> `center_lng/center_lat` 存**高德底图显示坐标（GCJ02）**，可空（空=未配置，前端用内置默认视野）。

**`zws_map_config` 电子地图配置**

- `id` BIGINT PK（固定 1）
- `center_lng / center_lat DOUBLE NULL`（默认中心，GCJ02）
- `zoom INT` 默认 12
- `update_time VARCHAR(50)`

#### 2.12 H 切片：插件与代理接入（Agent / Plugin）

> 设备接入的商业化扩展：宿主侧 `zws-agent` 托管私有协议插件，插件以 **JSON-over-HTTP** 对外提供私有协议能力（登录/通道/取流/云台/事件订阅等）；平台经 agent 反代调用插件，按 `protocol=plugin` 落地到 A 切片统一资产表。事件经 **插件 → MQTT 旁路** 回到 D 切片。**不再支持网页上传安装包**。
>
> **插件两种托管形态**：
> - **builtin（默认，本地部署）**：插件作为 Go 包编进 `zws-agent`（如海康 `hik-ipc`，`-tags hik` + cgo），agent 启动即在插件声明的本地端口起内嵌 HTTP server，进程内运行，**无独立插件 exe**；线协议、反代、watchdog、注册上报与子进程形态完全一致。
> - **子进程（远程/第三方）**：`plugin_dir` 放 `plugin.yaml` + `executable`，由 agent exec 拉起监督；同 id 内建优先，目录同 id 条目忽略。
>
> **agent 托管方式**（`config.yaml` 的 `agent.mode`，仅 plugaccess 构建生效）：`local`（缺省）——zws-server 启动时自动拉起并守护 `zws-agent` 子进程（Windows Job 对象 / Linux Pdeathsig 保证随 server 退出回收），日常只有一个后端入口；`remote`——agent 外部单独部署；`off`——不启用。server 以 `-platform-url/-token` 注入派生 agent，token 与 `ZWS_AGENT_TOKEN` 同源。
>
> **可选编译（商业化）**：本切片平台侧全部实现置于 `//go:build plugaccess`。核心不含该源码时 `go build ./...` 仍通过，仅缺「代理 / 插件管理」与「插件接入」能力（`protocol=plugin` 不可选、`/agents` 不可见、MQTT 事件消费者不启动）。插件包本身另行用 `hik && cgo` 隔离（SDK 缺失时 stub 占位，`go build ./...` 无 tag 仍绿）。
>
> **插件环境变量（hik-ipc）**：`HIK_RTSP_PORT / HIK_RTSP_TEMPLATE / HIK_PTZ_TYPE / HIK_HAS_AUDIO / HIK_ISAPI_PORT / HIK_ISAPI_HTTPS / HIK_ISAPI_INSECURE / HIK_EVENT_DEDUP_SEC`（同「通道+类型」事件防抖窗口，默认 10s，0=关闭）。事件归一由插件按固定映射表给出标准码（与 `zws_event_type` 种子一致）。

**`zws_agent` 代理宿主** — agent 每次 register/heartbeat 上报 upsert：

- `id` BIGINT PK AI；`agent_id VARCHAR(128)` UK（agent 自报，缺省主机名）
- `hostname / ip VARCHAR(64)`；`version VARCHAR(32)`
- `endpoint VARCHAR(255)`：平台可达的 agent 地址（插件反代基址 `<endpoint>/plugins/<plugin_id>`）
- `status VARCHAR(16)`：online / offline；`last_seen BIGINT`（ms）
- `create_time / update_time VARCHAR(50)`

**`zws_plugin` 插件实例**（manifest + 运行态合一，较旧三表收敛）— 按 `(agent_id, plugin_id)` 唯一：

- `id` BIGINT PK AI；`instance_id VARCHAR(32)` UK（=`<agent_id>-<plugin_id>`，**约定最长 32 字符，超长截断**）；`agent_id / plugin_id VARCHAR(128)`
- `name / vendor / version`：manifest 静态信息
- `protocols / capabilities / stream_transports / event_types`：JSON 文本（capabilities ∈ login/logout/channels/live/playback/record_query/ptz/snapshot/arm/disarm/config/audio；transport ∈ rtsp_url/rtp_push/rtmp_push）。**capabilities 投影到通道能力**：live→play、ptz→ptz+preset、arm|disarm→event、record_query→record、playback→playback，与 `zws_protocol_operation` 的 plugin 行取交集后写入 `zws_capability`；manifest 未声明能力的老插件按矩阵全集处理。
- `config_schema TEXT`：插件配置表单 JSON Schema（敏感值由服务端脱敏）
- `enabled TINYINT(1)`：平台期望启用；`desired_state / actual_state VARCHAR(16)`：期望 / 实际运行态（stopped/running/error/unknown）。**unknown** = 平台无法确认：agent 心跳超时、本次心跳未上报该插件、agent 被吊销时统一置 unknown 并 `online=0`、清 endpoint。
- `source VARCHAR(16)`：插件来源（local）；`last_error VARCHAR(500)`
- `endpoint VARCHAR(255)`：运行期可调用基址（`<agent.endpoint>/plugins/<plugin_id>`），仅 running 时有效
- `online TINYINT(1)`；`last_seen BIGINT`（ms）
- `create_time / update_time VARCHAR(50)`

**关系与判定**

- 插件设备 → A 切片：`zws_device` + `zws_access_binding`（`protocol='plugin'`、`mode='active'`、`external_id=deviceUID`、`plugin_instance_id=<instance_id>`、`config_json={driverParams,protocol:厂商协议}`）+ `zws_channel`（`external_key=插件通道号`）。设备接入列表按协议 `plugin` 统一展示，**不另起设备表**。
- 平台 → 插件 RPC 端口：`domain/port.IPCClient`（`Login / Logout / ListChannels / StartLive / StopLive / EnableEventSubscription / DisableEventSubscription`），实现 `infrastructure/adapter/ipcplugin` 走 JSON-over-HTTP（经 agent 反代）。**预览取流**：平台经 `preview.PluginStreamer` 在在线 ZMS 上 `rtp/open` 开收流口，把 `{sdp_ip:hook_ip, rtp_port, mode:UDP}` 随 `/v1/live/start` 下发；插件用 SDK 私有协议取 PS 流打 RTP/PS 推给 ZMS（`transport=rtp_push`），或回退 `transport=rtsp_url` 由 ZMS `proxy/add` 拉流。插件通道与 GB/ONVIF 共用 `POST /channels/:id/live/start|stop` 与同一播放器，web 播放器不感知传输方式。
- 事件：**事件订阅**（术语与 GB/ONVIF 统一，不用「布防/撤防」）下发 MQTT / 对象存储凭据给插件；插件发布 `zws.event.v1` 到 `<prefix>/<deviceInternalCode>`；平台 `infrastructure/adapter/mqttbus` 订阅后由 `pluginaccess.EventHandler` 解析信封，交统一事件入库写入 `zws_event`（`source='plugin'`）+ 同事务投影 `zws_alarm`（`alarm_eligible`）。
- **会话保持与心跳**：插件进程只在内存里维护设备登录会话（`Login` 后才有），agent/server 重启即全部丢失；而插件设备没有协议层心跳。因此：
  - **周期探活**：平台每 30s 对启用中的插件设备发一次 `ListChannels` 探活，可达即刷新在线与 `zws_access_binding.last_seen`（设备列表「最近心跳」）；插件离线或探活失败置设备离线，杜绝「已下线仍显示在线」。
  - **补登录**：探活/订阅/预览等 RPC 返回 `DEVICE_UNREACHABLE: device not logged in`（= 插件重启丢会话）时，用绑定 `config_json.driverParams` 补一次 `Login` 后重试；只在「未登录」时补，其它探活错误（设备真正离线）直接置离线、不反复登录（避免相机账号锁定）。
  - **补订阅**：补登录成功后，把库里 `enabled` 的插件事件订阅置 `status=pending`（清 `remote_id`）并重新下发；下发失败保持 `pending`，每轮探活对账继续重试直至成功（状态落库，平台重启后仍能接上）。
  - **鉴权边界**：agent → 平台上报带 `X-Agent-Token`（该 agent 独占口令；首次接入可用全局接入口令换取/吊销后重换）；平台 → agent 出站调用（插件启停控制、插件 IPC 反代）同样携带该插件所属 agent 的独占口令，未签发时回退全局接入口令——入站与出站同一凭据口径。
  - 删除插件设备时先 `Logout` 释放插件侧会话（失败不影响删除）。

### 3. ER 图

```mermaid
erDiagram
    zws_device ||--o| zws_access_binding : "接入绑定1:1"
    zws_device ||--o{ zws_channel : "拥有通道"
    zws_device ||--o| zws_device_ext : "扩展"
    zws_channel ||--o| zws_channel_ext : "扩展"
    zws_channel ||--o{ zws_stream_profile : "码流"
    zws_channel ||--o{ zws_capability : "能力三态"

    zws_device {
        bigint id PK
        varchar internal_code UK
        varchar gb_code
        varchar name
        varchar device_type
        varchar storage_kind
        tinyint online
        tinyint enabled
        varchar status
    }
    zws_access_binding {
        bigint id PK
        bigint device_id UK
        varchar protocol
        varchar mode
        varchar external_id
        varchar endpoint
        longtext config_json
        bigint last_seen
    }
    zws_channel {
        bigint id PK
        bigint device_id
        varchar internal_code UK
        varchar gb_code
        varchar external_key
        varchar kind
        varchar name
        tinyint online
    }
    zws_stream_profile {
        bigint id PK
        bigint channel_id
        varchar role
        text selector_json
        tinyint is_default
    }
    zws_capability {
        bigint id PK
        bigint channel_id
        varchar operation
        tinyint supported
        tinyint configured
        tinyint available
    }
    zws_protocol_operation {
        varchar protocol PK
        varchar operation PK
        varchar label
    }
    zws_dict_type ||--o{ zws_dict_item : "类型下有项"
    zws_dict_type {
        bigint id PK
        varchar code UK
        varchar name
        tinyint builtin
    }
    zws_dict_item {
        bigint id PK
        varchar type_code
        varchar value
        varchar label
        tinyint enabled
    }
    zws_role ||--o{ zws_user : "角色"
    zws_role {
        bigint id PK
        varchar name UK
        varchar authority
        tinyint builtin
    }
    zws_user {
        bigint id PK
        varchar username UK
        bigint role_id
        tinyint enabled
    }
    zws_access_token {
        bigint id PK
        varchar token UK
        varchar name
        tinyint enabled
    }
    zws_region ||--o{ zws_region : "父/子"
    zws_group ||--o{ zws_group : "父/子"
    zws_region ||--o{ zws_catalog : "挂载"
    zws_group ||--o{ zws_catalog : "挂载"
    zws_device ||--o{ zws_catalog : "多态target_id"
    zws_region ||--o| zws_region_code_mapping : "对外码"
    zws_region {
        bigint id PK
        bigint parent_id
        varchar code UK
        varchar name
        int sort
    }
    zws_group {
        bigint id PK
        bigint parent_id
        varchar code UK
        varchar name
        int sort
    }
    zws_catalog {
        bigint id PK
        bigint region_id
        bigint group_id
        varchar target_type
        bigint target_id
        int sort
    }
    zws_region_code_mapping {
        bigint region_id PK
        varchar gb_code
    }
    zws_device ||--o{ zws_event : "产生事件"
    zws_channel ||--o{ zws_event : "通道事件"
    zws_event ||--o| zws_alarm : "报警投影1:1"
    zws_device ||--o{ zws_event_subscription : "订阅"
    zws_event_type ||--o{ zws_event : "类型"
    zws_event {
        bigint id PK
        bigint device_id
        bigint channel_id
        varchar event_type
        bigint occurred_at
    }
    zws_alarm {
        bigint id PK
        bigint event_ref UK
        bigint device_id
        varchar status
        bigint alarm_time
    }
    zws_event_subscription {
        bigint id PK
        bigint device_id
        varchar kind
        tinyint enabled
        varchar status
    }
    zws_event_type {
        varchar code PK
        varchar name
        varchar severity
        tinyint alarm_eligible
    }
```

---

## 2. 设备接入实施计划

> 范围：设备管理 → 设备接入。本期只做 **gb28181** 与 **onvif** 两种协议。
> 协议能力：**登录认证 / 事件订阅 / 心跳 / 预览 / 云台（控制 + 预置位）/ 设备侧录像（GB28181 P1a、ONVIF Profile G P1b）**。**不做** 国标级联；SDK 插件回放（P2）待重新设计。
> **云台与预置位供客户端播放器使用**；**web 播放器不接入云台**（协议层仍实现并对外提供接口）。
> 预览依赖**外部媒体服务器**（ZMS，已具备实例），平台只做客户端，不实现流媒体。

### 分批（每批独立验收，可真机验证）

| 批次 | 内容 | 真机 | 状态 |
|---|---|---|---|
| **1 地基** | 3rdparty 两库迁移 + A/B/G 表（设备/绑定/通道/扩展/码流/能力/协议矩阵/SIP配置）+ 分层骨架 + 控制协议驱动（`control.driver`） | 否 | **已完成** |
| **2 设备/通道管理** | 设备、通道、绑定 CRUD + 数据字典 + 前端 `/devices` 页（列表/新增/编辑/地图选点/删除/通道列表） | 否 | **已完成** |
| **3 GB28181 接入** | SIP 服务器（读 SIP 配置）+ REGISTER 鉴权 + 心跳保活 + MANSCDP 订阅（目录/位置/报警）+ 目录同步落通道；建 D 切片事件表并写 `zws_event/zws_alarm` | **是** | 进行中（待真机联调） |
| **4 ONVIF 接入** | 设备增删鉴权 + 媒体 profile 发现落通道 + 心跳探活 + PullPoint 事件订阅；事件进 D 切片 | **是** | **已完成（真机验证；ONVIF 预览已可用）** |
| **5 预览** | 媒体节点配置 + mediakit 客户端；GB: INVITE→RTP→ZMS；ONVIF: RTSP 拉流代理；**独立 web 播放器模块**（只播放，不带云台） | **是** | ONVIF 已通（RTSP 拉流代理）；GB 待真机联调 |
| **6 云台** | 协议层实现 PTZ 控制 + 预置位，**经接口提供给客户端播放器**；web 播放器不接入，web 不做云台 UI | **是** | 待做 |

> **5.5 录制与回放（E 切片，已实现）**：设备维度连续录制（复用预览取流→ZCS 拉流落 PS）+ 看护器对齐 + 云端录像按通道按天时间轴回放（ZCS HTTP-FLV 复用 Jessibuca）。录制统一 ZCS，不做 ZMS MP4。

> 播放器边界：**web 播放器**（本项目 `frontend/src/components/player/`，批次 5）只做播放；
> **客户端播放器**独立，经协议接口使用预览/云台/预置位。预览地址统一由 `application/playurl` 生成；云台/预置位/巡航经 `application/control` 的 `driver` 按协议分发。

### 扩展点与后续规划（国标级联 / 设备接入插件）

> 本节回答“后面加东西好不好加”。约定：新增**接入协议**算“设备接入插件”；**国标级联**是独立业务能力，不混入现有协议驱动。

**已有可复用的地基**
- 控制协议驱动：`application/control.driver`（PTZ / 预置位 / 状态 / 绝对-相对定位 / 巡航），`gb.go`、`onvif.go` 各自实现，`NewService` 按 `binding.protocol` 注册；新增协议的云台类能力只需实现该接口并注册，不改各业务方法。
- 预览扩展接口：`preview.Inviter`（GB SIP）、`preview.ONVIFStreamer`（ONVIF 取流地址）、`preview.PluginStreamer`（插件取流 IPC）经 `cmd/server` 注入，按协议组合调用。
- 存储来源回放抽象：`record.SegmentProvider`（cloud / device 两种来源，按 `zws_device.storage_kind` 分发）+ 协议 SPI `domain/port.PlaybackDriver`（设备本地录像查询/回放）+ `application/playback` 按协议注册驱动并管理回放会话（GB28181 P1a、ONVIF Profile G P1b 已实现；SDK 插件为 P2 后续扩展）。客户端契约不变，后端可独立扩展来源。ONVIF 回放媒体面经 ZMS 拉流代理（`proxy/add` 附加 `replay=1&range_from=<UTC yyyyMMddTHHmmss.SSSZ>&range_to=<同格式>&rate_control=no`，媒体节点按 ONVIF Replay 规范带 `Require: onvif-replay` + clock Range 起播；该扩展参数待 ZMS 侧支持，未支持前忽略附加参数、从录像起点拉流）。
- 接入侧扩展接口：`access.Sender`（SIP 发送）、`access.ONVIF`（同步/订阅）、`preview.ONVIFStreamer`（取流地址），均由 `cmd/server` 适配注入，可替换为其它协议适配器。
- 编码与目录：`domain/gbcode`（20 位国标码解析/生成/取号）+ `catalog.BuildCatalog()`（region/group/channel → 国标目录树视图），级联目录推送直接复用。
- 级联协议库：`3rdpart/gb28181-go` 自带 `cascade.Client`（向上级平台 REGISTER/Digest/Keepalive/Unregister、`SendCatalogNotify`）与 `manscdp` 目录/查询报文构建。

**加“设备接入插件”的步骤（按现状）**
1. `domain/device` 新增协议常量；`device` 创建入参按需扩展（参照 `ONVIFInput`）。
2. 云台/预置位/巡航：实现 `application/control` 的 `driver` 接口并在 `NewService` 注册；设备侧录像回放实现 `domain/port.PlaybackDriver`。若以插件方式接入（`protocol=plugin` + `port.IPCClient`）则无需新增 Go 协议与驱动。
3. 接入同步/订阅：实现与 `access.ONVIF` 对应的小接口，在 `main` 注入；`access.Sync/SetSubscription` 按协议分发。
4. 若取流方式不同：`preview.create` 增加分支（见下方“待收敛”），或把取流下沉到驱动。
5. 前端：`device_type`/协议下拉、能力矩阵种子（`zws_protocol_operation`）、必要的配置页；登记 §5 页面矩阵。

**待收敛的结构性缺口（加插件前建议先做，属于重构而非新功能）**
- `preview.create()` 仍用 `switch binding.Protocol` 分支（GB INVITE / ONVIF 代理 / 插件取流），新增协议必须改预览核心；建议后续把“取流地址/代理拉起”下沉为注册式分发（与 `control.driver` 同形态）。
- `access.Sync/SetSubscription` 用 `if 协议==ONVIF else GB`；建议提炼 `Connector` 接口（Sync/SetSubscription/OnDeviceDeleted），按协议注册，避免每个新协议改 access。
- 订阅状态表 `zws_event_subscription.protocol` 与能力矩阵目前只覆盖 GB/ONVIF/plugin；新协议需补种子与前端能力展示（通道能力由同步按矩阵推演写入，展示侧无需再改）。
- 预览会话结构体含 GB/ONVIF 专属字段（`gbDeviceID/profileToken/proxyKey`）；收敛到驱动后应改为驱动侧会话对象。

**客户端 API 契约（zplayer-base 桌面客户端）**
- **事实源**：`api/openapi.json`（只覆盖客户端需要的面，与管理后台 API 隔离）；`api/examples/*.json` 为 golden；生成器 `api/gen/gen.mjs`（Node，无依赖）。
- **生成物**（入库、禁止手改）：服务端 `internal/interfaces/http/clientapi/types_gen.go`；客户端 `zplayer-base/src/platform/api/zws_models.h`、`zws_endpoints.h`。改动流程：改 `openapi.json` → `node api/gen/gen.mjs` → 同步 examples → `node api/gen/gen.mjs --check`（漂移即失败）。
- **命名空间**：`/api/v1/client/*`（登录/登出仍用 `/api/v1/auth/*`）。鉴权统一 `Authorization: Bearer <token>`；登录 `POST /auth/login` 明文密码（bcrypt，生产必须 HTTPS）。
- **接口面**：统一目录懒加载 `GET /client/catalog/children`（region/group/device/channel，节点 id 带 `r:/g:/d:/c:` 前缀，通道带 `capabilities`）；目录概览 `GET /client/catalog/summary?scope=region|group`（客户端根节点徽标用：按 scope 统计去重后的通道总数 / 在线通道数，在线口径与树节点一致 = 通道在线且所属设备在线，不统计设备数）；直播 `POST /client/channels/{id}/live/start|heartbeat|stop`（`StreamResult.urls` map）；云台 `POST .../ptz`、`GET .../ptz/status`、`POST .../ptz/absolute|relative`；预置位 `GET/POST .../presets`、`POST .../presets/{pid}/goto`、`DELETE .../presets/{pid}`；巡航 `GET/POST .../cruise/tracks`、`DELETE .../cruise/tracks/{tid}`、`POST .../cruise/tracks/{tid}/points`、`DELETE .../cruise/tracks/{tid}/points/{pid}`、`POST .../cruise/tracks/{tid}/start`、`POST .../cruise/stop`（GB=巡航组、ONVIF=PresetTour；GB 无建/删路线，组号固定 0~255）；录像回放 `GET .../playback/segments`、`POST .../playback/start|stop`（服务端生成回放地址；云端封装 ZCS 细节，GB28181 / ONVIF Profile G 设备本地回放均已实现；来源对客户端透明）。
- **交互铁律**：**双击/选择通道起播只出画面，不调用任何云台/预置位接口**；云台与预置位只在用户显式打开云台面板或点击按钮时按需拉取，失败静默降级（面板置灰/轻提示），不得打断播放。通道是否支持云台以 `capabilities` 是否含 `ptz` 为准（由同步按 `channel_ext.ptz_type>0` 与协议矩阵推演写入 `zws_capability`，展示侧只读）。
- **协议分发**：`application/control` 经 `driver` 接口按 `binding.protocol` 从注册表取实现——GB 复用 `access.Service` 的 SIP 控制方法（`gb.go`），ONVIF 经 `onvif.Service`（`onvif.go`，本轮补齐 `Client`/`onvifdrv` 的 PTZ/预置位透传）。原未使用的 `channeldrv` 空壳包已删除。
- **存储来源与回放路由（客户端不感知存储类型）**：客户端回放只认**通道 + 时间**（`GET .../playback/segments?start=&end=`）与**不透明片段标识**（`POST .../playback/start {segmentId,startMs}`），从不传存储类型。服务端以通道所属设备的 `zws_device.storage_kind` 反查链路：
  - `cloud` → 平台云端录像（ZCS + `zws_cloud_record`，已实现）；
  - `device` → 设备本地存储（NVR 硬盘等），回放走设备接入协议：**GB28181 已实现**（RecordInfo 检索 + Playback INVITE，媒体经 ZMS 出 `*_playback` 流）；**ONVIF Profile G 已实现**（Recording Search `FindRecordings/GetRecordingSearchResults` 检索录像条目 + `GetReplayUri` 取设备回放 RTSP，媒体经 ZMS 拉流代理出 `*_playback` 流）；SDK 插件（P2）实现同一 `domain/port.PlaybackDriver`。设备片段不落平台库，`segmentId` 以片段结束时间（epoch 毫秒，正数）作不透明标识（客户端不解析、原样回传；通道已先行分发存储来源，不会与云端自增 id 混淆）。ONVIF 按时间起播依赖媒体节点在 RTSP PLAY 携带 `Require: onvif-replay` + `Range: clock=<UTC>`（本端已把 `replay=1&range_from/range_to` 传给 ZMS；ZMS 支持前从录像起点起播）。
  - 设备加入云端录制后 `storage_kind` 切为 `cloud`，**同一通道任一时刻只走一种来源**，客户端时间轴与片段语义不变；`segmentId` 由服务端生成/校验，客户端原样回传即可（无契约结构变更）。

**设备接入与控制能力矩阵（实现状态）**

> 状态口径：**✅** 已实现且真机验证；**🔧** 已实现、待真机验收；**⬜** 未实现（括号内注明协议库是否已有底层能力）。
> 本表是“协议层实际做到哪一步”的唯一清单；某能力是否对该通道开放，仍以 `zws_protocol_operation` + 通道 `capabilities` 为准。
> 云台/预置位只经 `/api/v1/client/*` 提供给桌面客户端，**web 播放器不接入**；**双击起播不触发任何云台/预置位调用**。

**接入与设备管理**

| 能力 | gb28181 | onvif |
|---|---|---|
| 注册与鉴权 | SIP REGISTER + Digest 鉴权，过期前重注册（🔧） | HTTP Digest 主动鉴权，每次请求带凭据（✅） |
| 心跳与离线 | SIP Keepalive；心跳周期默认 60s，180s 无心跳置离线（🔧） | GetDeviceInformation 探活：30s 心跳、15s 扫描启用设备、90s 窗口置离线（✅） |
| 设备信息补全 | DeviceInfo 查询回填厂商/型号/固件/序列号（🔧） | GetDeviceInformation 同（✅） |
| 目录与通道 | Catalog 订阅 → 目录/通道落库；通道扩展保存国标目录字段（🔧） | GetProfiles 归一化：一个视频源=一个通道，主/子/三码流（✅） |
| 事件订阅 | Catalog / Alarm / MobilePosition 订阅开关 + 到期续订（🔧） | PullPoint 订阅开关 / 周期拉取 / 续订（✅） |
| 报警与位置落库 | Alarm 落 `zws_alarm`；MobilePosition 落位置（🔧） | PullPoint 主题映射（motion / intrusion / linecross / loiter / tamper / videoloss 等）落 D 切片（✅） |

**媒体**

| 能力 | gb28181 | onvif |
|---|---|---|
| 实时预览 | SIP INVITE → RTP(PS) → ZMS（🔧） | GetStreamURI → ZMS RTSP 拉流代理（✅） |
| 预览看护 | 引用计数会话 + 5s 码率/I 帧巡检 + 异常自动重建（🔧） | 同（✅） |
| 连续录制 | 复用预览源 → ZCS 落 PS（🔧） | 同（✅） |

**云台（PTZ）**

| 能力 | gb28181 | onvif |
|---|---|---|
| 方向控制 | MANSCDP PTZ 指令：8 方向 + 变倍 + 停止（🔧） | SOAP ContinuousMove（同方向集）+ Stop（🔧） |
| 速度 | 客户端档位 1~10 → 水平/垂直 25~250、变倍 1~16（🔧） | 档位/10 → 归一化速度 0.1~1.0（pan/tilt/zoom 向量）（🔧） |
| 停止 | `direction=stop`，水平/垂直/变倍全停（🔧） | `Stop(panTilt=true, zoom=true)`（🔧） |
| 绝对/相对定位 | — 不适用（国标前端 PTZ 指令只有方向/变倍/停止，无坐标系定位语义） | AbsoluteMove / RelativeMove；请求三轴必填（相对定位 0=该轴不动），速度档位 1~10 归一化（🔧） |
| 位置/状态查询 | 2022 PTZPosition 查询（CmdType=PTZPosition，回 Pan/Tilt/Zoom）（🔧） | GetStatus：Position / MoveStatus(IDLE·MOVING·UNKNOWN) / UtcTime / Error（🔧） |
| 巡航 / 预置位巡游 | 前端控制 0x84 加点 / 0x85 删点 / 0x86 速度 / 0x87 停留秒 / 0x88 启动，停止=PTZ stop；路线列表/详情走 2022 CruiseTrackList / CruiseTrack 查询（🔧） | PresetTour：GetPresetTours / GetPresetTour / CreatePresetTour / ModifyPresetTour / OperatePresetTour(Start·Stop·Pause·Unpause) / RemovePresetTour；每点位独立速度与停留时长（🔧） |

**预置位**

| 能力 | gb28181 | onvif |
|---|---|---|
| 列表 | SIP PresetQuery，5s 超时（🔧） | GetPresets（🔧） |
| 设置 | 前端控制 0x81，编号 1~255（单字节；后端未强校验 >255）（🔧） | SetPreset（PresetToken=编号字符串、Name=名称）（🔧） |
| 调用 | 前端控制 0x82（🔧） | GotoPreset，使用设备默认速度（🔧） |
| 删除 | 前端控制 0x83（🔧） | RemovePreset（🔧） |
| 名称 | 由设备在查询时返回；设置时不下发名称（🔧） | 下发名称，设备分配/回传 token（🔧） |
| 编号语义 | 数字 1~255（客户端契约约束） | 字符串 token；本平台写入时用编号字符串作 token，严格设备对不存在的 token 可能拒绝，**待真机确认**（🔧） |

**设备侧录像（存储来源 `device`）**

| 能力 | gb28181 | onvif |
|---|---|---|
| 录像检索 | RecordInfo 查询（30s 超时）（🔧） | Recording Search：FindRecordings + 结果轮询 + EndSearch（6s 会话）（🔧） |
| 回放出流 | Playback INVITE → ZMS 出 `*_playback` 流（🔧） | GetReplayUri → ZMS 拉流代理出 `*_playback` 流（🔧；按时间起播待 ZMS 支持 Replay 参数） |
| 结束回收 | MediaStatus 121 自动回收（🔧） | 停止时按代理 key 精确删除（🔧） |

**底层已有、本期未接的控制能力（扩展清单，接入时按 §2 扩展点收敛）**

- gb28181（`3rdpart/gb28181-go` 已具备）：看守位设置、布防/撤防、远程重启、抓图、录像控制。
- onvif（`3rdpart/onvif-go` 已具备）：HomePosition（GotoHomePosition / SetHomePosition，未接客户端契约）。

> 实现位置：`application/control` 按 `binding.protocol` 分发；GB → `access.Service` → `gbsip.Manager` → `3rdpart/gb28181-go`；ONVIF → `onvif.Service` → `onvifdrv` → `3rdpart/onvif-go`。同一能力两端保持同一客户端契约（方向枚举、速度档位 1~10、预置位字符串 id）。

**国标级联（上级/下级平台）实施建议**
- 边界：**本期不做**，不改变现有“设备接入”协议驱动结构；级联是平台间信令，单独成批。
- 表（落实时按 SSOT 三处同步，建议 G 切片，独立表 `zws_gb_platform`）：方向（上级/下级）、平台国标 ID/域/IP/端口、本地身份 ID、鉴权账号密码、传输（UDP/TCP）、注册周期与心跳、状态与最近心跳时间、启停开关。
- 下级→本平台：复用现有 SIP 服务端 REGISTER 鉴权与心跳；目录查询（`session/query`）返回 `catalog.BuildCatalog()` 生成的 XML；订阅/位置/报警沿用现有 D 切片落库。
- 本平台→上级：用 `cascade.Client` REGISTER/Keepalive；目录变更（增删设备/通道、区划分组）触发 `SendCatalogNotify`；上级 INVITE 需转成本地预览（ZMS 取流）或转下级 INVITE。
- 媒体：级联不新增存储；点播仍走 ZMS，推送上级按对端要求（RTP/PS 或 RTSP 代理）。
- 目录范围：以 `zws_catalog` 挂载或 `channel_ext.gb_parent_id` 为准，允许按区划/分组子树选择上报范围；无码设备沿用 `zws_gb_code_seq` 自动分配。
- 前端：新增 `/cascade` 页（平台列表 + 启停 + 注册状态/最近心跳 + 目录范围），登记 §5 后再实现。



### 关键技术决策

- **协议库复用**：`3rdpart/gb28181-go`（独立 module，本地 replace）、`3rdpart/onvif-go`（包内路径已改为 `zweb-server/3rdpart/onvif-go`；批次 4 修正 PullMessages 对标准 `wsnt:Message > tt:Message` 嵌套形态的解析）。
- **ONVIF 通道归一化**：一个物理视频源（`videoSourceToken`）= 一个通道；同一源的多个 profile 落为通道码流（`zws_stream_profile` 的 main/sub/third），通道 `external_key` 用视频源 token，默认名 `<设备名称>_channel_<物理通道号>`；每次重连成功都做一次同步，旧形态（profile 即通道）自动收敛。
- **ONVIF 驱动分层**：业务接口在 `internal/application/onvif`（`Client`/`Factory` 接口 + 同步/心跳/事件用例），协议实现 `internal/infrastructure/onvifdrv`（包 3rdpart/onvif-go）；设备页「同步」与订阅开关经 `access` 按协议分发。云台/预置位经 `control` 的 `onvifDriver` 复用同一 Client。
- **驱动抽象**：云台/预置位/巡航由 `application/control.driver` 按协议注册（`gb.go` / `onvif.go`）；设备侧回放由 `domain/port.PlaybackDriver` 按协议注册并有 `application/playback` 统一会话管理。原未使用的 `channeldrv` 包已删除。
- **媒体**：外部 ZMS，经 `/index/api/*` 对接（批次 5 引入 mediakit 客户端 + `zws_media_server` 节点表）。
- **录制/存储**：统一由 **ZCS（zstorage）** 承担（MPEG-PS 落盘 `.zslot` + RTSP 回放，`/index/api/zstorage/*`）。**不做 ZMS 的 MP4 录制**；ZMS 仅负责实时预览转封装。平台录制契约为 **PS**：`record/start` 固定 `format=1`；录制片段封口经 ZCS `on_record_object` hook 登记 `zws_cloud_record`（`format=1`，槽位号从 `locator="slot:<id>"` 解析），看护器周期用 `record/query` 对账补录（兜底 webhook 丢失）。
- **预览取流生命周期（稳流，防“转圈/黑屏”）**：会话按**引用计数**管理（网页观看者 + 录制），预览关闭/录制停止只释放各自引用，**互不掐流**；观看者每 20s 心跳 `POST /channels/:id/live/heartbeat`，45s 无心跳自动释放（覆盖关页面/崩溃）。**取流看护器**每 5s 巡检 ZMS `media/list` 的码率与 `gopCount` 增长，判定“断流 / 长时间无 I 帧”，异常自动重建（GB：清理同名残留→重开 RTP→重新 INVITE；ONVIF：重拉代理），流名与播放地址保持不变，前端自愈；重建按指数退避（5s→60s），设备离线时暂停重试；媒体节点切换时心跳响应回带新地址，前端自动切播。
- **节点选路与故障切换（多 ZMS / 多 ZCS）**：
  - ZMS：仅在在线且 HTTP 端口有效的节点中选；优先本进程活动会话数最少，并列按 `(stream, 节点 id)` 哈希打散（同一路流稳定亲和）。会话期间固定节点；看护器巡检与 `AliveStreams` 汇总**全部**在线节点。自愈时当前节点离线/不可用，或同一会话连续失败达到 `nodeSwitchFails=3` 才换节点，旧节点残留尽力清理；`sess.node` 更新后心跳/起播返回新地址，前端自动切播。
  - ZCS：仅在在线且 HTTP 端口有效的节点中选；优先有空槽、容量利用率低，并列按 `(通道键, 节点 id)` 哈希打散。`Enable` 按通道选节点并落 `zws_record_plan_channel.storage_node_id`（重新启用沿用既有在线节点保持亲和）；`Disable`、对账、停录按各通道自己的节点路由。当前节点离线/不可用或录制连续失败达到 `nodeFailThreshold=3` 才迁到另一节点并落库。
- **播放地址统一出口**：直播 / 设备侧回放 / 云端回放的 URL 只在 `application/playurl` 拼装（`LiveURLs` / `StreamPlaybackURLs` / `CloudPlaybackURLs` / `CloudPlayBase`），模板不再散落在 preview/playback/record；RTSP 端口缺省 `8554`。**签名范围**：ZMS 出流的直播与设备侧回放按 `media.url_sign_enable` 追加 `token/exp`；**ZCS 云端回放不签名**（ZCS 源码无验签实现），地址不追加 token/exp，靠网络边界保护。**时间单位**：平台 API 一律毫秒；URL 参数按协议约定——RTSP `start=` 毫秒（ZCS），FLV `start=/end=` 秒（ZMS/ZCS FLV 路由）。
- **能力两层**：协议静态矩阵 `zws_protocol_operation`（种子=play/event/ptz/preset/record/playback，三协议）+ 通道三态 `zws_capability`。能力唯一推演入口为 `channel.DeriveCapabilities`，GB/ONVIF/插件同步各自写入；客户端目录与管理端只读该表。云台/预置位仅客户端播放器用。
- **事件与报警（D 切片）**：表结构契约见 §1 数据模型 §2.6，批次 3/4 落地时同步 DDL/GORM。订阅交互见 §5 页面业务矩阵「设备订阅开关」。
- **SSOT**：改表同步本文 §1 数据模型 → `sql/init_zws_mysql.sql` → GORM 模型。

---

## 3. 前端规范（视觉 / 布局 / 菜单）

> 前端**视觉**的唯一权威（交互契约见 §4）。所有页面按本规范产出，禁止临时造色/造布局。
> 技术栈：Vue 2.6 + Element UI 2.15 + vue-router 3 + vuex 3 + axios + Vite。

### 1. 设计令牌（颜色 / 字体 / 圆角 / 阴影）

唯一来源：`frontend/src/styles/variables.scss`。样式里**只引用变量**，不写字面量颜色。

#### 品牌色（Google Material）
| 令牌 | 值 | 用途 |
|---|---|---|
| `$brandBlue` | `#1A73E8` | 主色：按钮、选中态、链接、强调 |
| `$brandBlueDark` | `#174EA6` | 主色按下/深态 |
| `$brandGreen` | `#34A853` | 成功 / 在线 |
| `$brandRed` | `#EA4335` | 危险 / 告警 |
| `$brandYellow` | `#FBBC04` | 警告 |

#### 中性色
| 令牌 | 值 | 用途 |
|---|---|---|
| `$textMain` | `#202124` | 主文字 |
| `$textSub` | `#5F6368` | 次文字/菜单默认 |
| `$textHint` | `#80868B` | 提示/placeholder |
| `$borderColor` | `#E8EAED` | 常规边框/分割线 |
| `$borderStrong` | `#DADCE0` | 输入框边框 |
| `$surface` | `#FFFFFF` | 卡片/面板底 |
| `$pageBg` | `#F8F9FA` | 页面背景 |
| `$hoverBg` | `#F1F3F4` | hover 底色 |
| `$activeBg` | `#E8F0FE` | 选中浅蓝底 |

#### 字体 / 字号 / 圆角 / 阴影
- 字体栈 `$fontFamily`（系统字体优先，中英混排）。
- 字号：正文 14 / 控件 13 / 辅助 12。
- 圆角：`$radiusSm 6 / $radiusMd 8 / $radiusLg 12`。
- 阴影：`$shadowSm / $shadowMd / $shadowLg`（见 variables）。
- 间距：4 的倍数 `$space1..$space6`。

### 2. 布局骨架

`frontend/src/layout/`：

- **双列侧栏** `components/Sidebar`：一级图标栏（默认 84px，收起 64px）+ 二级文字面板（默认 176px，可拖拽 140–280）。
- **顶栏** `components/Navbar`：折叠按钮 + 面包屑 + 用户下拉（注销）。高 50px。
- **页签** `components/TagsView`：多标签页，右键菜单（刷新/关闭/关闭其他/关闭全部）。高 40px。
- **内容区** `components/AppMain`：页面切换过渡 `fade-transform`，KeepAlive 缓存。

#### 选中态规范
- 一级/二级菜单选中：底色 `$activeBg`、文字 `$brandBlue`、左侧 3px 蓝色强调条（`inset 3px 0 0 $brandBlue`）。
- 页签选中：同内容区底色，文字蓝、加粗。

### 3. 菜单规范（双列侧栏）

唯一来源：`frontend/src/layout/menu.js` 的 `primaryMenus`。

- 一级 = 能力域（无 path，点击跳到首个子项）。
- 二级 = 业务页（`path` 必须与 `vue-router` 路由一致）。
- 路由由菜单自动生成（`router/index.js` 的 `buildMenuRoutes`）：已实现页在 `implemented` 映射登记组件，其余落到 `PlaceholderPage`。
- **新增页面 = 在 menu.js 加二级项 + 在 implemented 映射挂组件**，两步即可，路由自动生效。

能力域 ↔ 业务切片（对应 CLAUDE.md §2）：应用/接入/媒体/存储/组织/运维/用户。

#### 菜单约束（迁移时不得加回）

以下菜单已明确删除，后续迁移/重写**不得恢复**：

- 应用管理 → 分屏监控 `/live`
- 接入管理 → 插件管理 `/plugins`
- 运维管理 → 资源监控 `/dashboard`、历史日志 `/operations/historyLog`、实时日志 `/operations/realLog`
- 一级「系统配置」整组删除；其「数据字典 `/dict`」移入**运维管理**。

登录后落地页为 `/devices`（不再有 `/dashboard` 欢迎页）。

### 4. 登录页

`frontend/src/views/Login.vue`：左品牌舞台（Logo + 文字）+ 右白色表单面板两栏布局。

- 账号密码默认预填 `admin / admin`。
- 登录成功 `store.commit('setAuth')` → 跳 `/dashboard`（或 `redirect`）。
- 默认账号在生产前必须修改。

### 5. Element UI 主题

`frontend/src/styles/element-ui.scss` 已把 Element 主色、圆角、字号、弹窗、表格等统一到本规范（主色 `#1A73E8`）。新页面直接用 Element 组件即自动符合规范，不要再局部覆盖主色。

### 6. 约定

- 页面根容器用 `.app-container`（内边距 20px），卡片用 `.app-card`。
- 页头统一用全局组件 `<page-header>`（`components/PageHeader.vue`）：一级页只给 `title`，子页面加 `back` + `@back`；页头不放操作按钮（见 §4.10）。
- 需要新字段/交互，先在 §5 页面业务矩阵 登记，再改前后端。
- 不在页面里硬编码后端没有的字段。

### 7. 独立前端模块

**原则：页面只做业务编排，播放与地图一律复用下列模块，禁止在页面里各写一套。**

- **播放器模块** `frontend/src/components/player/`（全局单例插件）
  - 入口：`this.$player.open({ id, name, role })` 播放通道实时流；`this.$player.openUrl(url, title, clip)` 播放直链（云端录像等点播；`clip` 为回放窗口元信息 `{ startMs, endMs, durationMs, eventMs, truncated }`，事件/报警回放必须传，用于时间刻度条）；`this.$player.close()`。
  - 结构：`index.js` 用 `Vue.observable` 维护唯一播放状态并注册为插件（`main.js` 中 `Vue.use`）；`PlayerHost.vue` 只挂一次（`layout/components/AppMain.vue`），负责把状态绑定到 `PlayerDialog`；`PlayerDialog.vue` 是唯一弹窗并负责**按编码编排引擎**；引擎有二：`Jessibuca.vue`（默认，MSE 原生解码，H264）与 `H265Player.vue`（封装 numberwolf/h265web.js，**WASM 软解 H265**，仅在有 H265 时按需加载内核 `frontend/public/static/js/h265web/`）。**引擎选择不改弹窗形态**：Jessibuca 从流里解析到 H265（浏览器 MSE 无 HEVC、抛 `mediaSourceH265NotSupport`）时不再当错误，而是 `$emit('needH265')` 告知 `PlayerDialog` 无感切换到 `H265Player` 用同一地址重播；两引擎只实现同一「props `videoUrl/showButton/vodDuration` + events `playStatusChange/playTimeChange/vodEnd`」契约，**互不 import、互不影响**，`h265webLoader.js` 负责内核按需加载。实时预览**统一走 HTTP-FLV（H264 走 MSE、H265 走 WASM 软解）**；**WS-FLV 已弃用**（ZMS ws 输出只发连接瞬间缓存 GOP 后断流，真机验证效果差）；点播/回放（云端录像、设备侧录像、事件/报警片段回放）同为 HTTP-FLV。
  - 页面**不得**再自带 `PlayerDialog`/播放状态（历史上各页各持一份，切换页面会丢弹窗、关不干净流）。
  - 弹窗已打开时可换通道（全局模块覆盖同一弹窗）：先 `live/stop` 旧通道，再起新流；换地址/换实例必须重建播放引擎（同一引擎直接 `play(newUrl)` 会留下“有数据无解码”的假死 MSE）。
  - **音频尽力而为（能解就放，绝不拖垮视频）**：两引擎默认开启音频，控制条提供一个**麦克风静音/取消静音按钮**（`toggleMute`，走各引擎原生音量 API：Jessibuca `setVolume`、h265web `setVoice`）。编解码能力：**AAC 两引擎都支持**；**G711A/G711U 仅 h265web（H265 引擎）内置解码**，H264/Jessibuca 路径遇到 G711 自动静默丢弃、**不影响视频**。故「H265+G711」在 web 可有图有声；「H264+G711」web 只有画面（要声音需该路用 AAC）。音频受浏览器自动播放策略影响，首次如无声点一下静音按钮即可恢复。
  - **加载态必须浅色**：与整体浅色界面一致（**中性灰**旋转环 + 呼吸条，**只放动画、不放任何文字**），**出首帧前一直保持加载态**；首帧渲染后加载态淡出、舞台才切深色（`.is-live`），视频层在首帧前隐藏，杜绝“加载动画 → 黑帧 → 画面”的闪烁。25s 未出画转错误卡片（可重试），不得无限转圈，也不得在地址拿到就把加载态收掉。
  - **配色与尺寸**：播放器与平台同一套字典——**黑白灰中性色**（令牌 `$player*`，取自 `$textMain/$textSub/$borderStrong/$pageBg`），LIVE 指示用近黑灰而非红色，加载环/控件悬停用灰不用品牌蓝；仅错误态保留语义红。弹窗默认宽 `880px`（面积较旧 1000px 缩约 1/4）且 `max-width:92vw`，舞台固定 **16:9**（`aspect-ratio`），禁止页面自定义尺寸。
  - **可拖动**：按住标题栏（`.zpd-header`，鼠标左键）可拖动弹窗位置，松开即停；拖动范围约束在视口内（左右至少保留 120px、标题栏始终可见），**位置仅当次打开有效**，关闭后复位居中。实现为对 `.el-dialog` 外壳加 `transform` 位移（偏移值在前端内存，不落库）。
  - **回放时间刻度条（片段点播，仅 `clip` 非空时显示）**：舞台下方时间轴，黑白灰令牌（`$playerTrackBg/$playerTrackFill`），显示播放头当前位置（墙钟 HH:MM:SS）、窗口 `起始 ~ 结束 · 总时长`、已播进度，**事件时刻一条语义红竖向标记**。点击时间轴 = 窗口内重定位（改 FLV `start=` 秒重新起播；ZCS 无会话内 seek，必须重建连接）。`clip.truncated=true` 时在轴下方提示“事件临近片段边界，窗口已截断”。
  - **片段播完即止**：点播以服务端在截止点关闭流为结束信号；播放器按“已播放时长到达窗口余量”判定播完，**播完不做自愈重连**（否则会无限重播），舞台内浮出“回放结束 + 重新播放”。直播的看门狗逻辑不受影响。
- **地图模块** `frontend/src/components/map/`
  - `MapCanvas.vue`：可复用 OpenLayers 画布。props `devices / selectedId / typeLabels / center / zoom`；emit `marker-click`；方法 `focus(dev) / fitAll() / setView(center, zoom) / getCenter() / getZoom() / updateSize()`；内置悬浮信息卡（名称/编号/类型/通道数/状态）。只负责打点与交互，**不做取流与页面布局**。
  - `/map` 页面组合“左侧目录树 + 工具栏 + 图例 + `MapCanvas`”，点位点击后自行取通道并调 `this.$player.open`。
  - 底图/坐标共享 `olMapBase.js`：默认**高德 XYZ 瓦片（免 key，GCJ02）**，可传 `tileUrl` 覆盖；设备坐标一律按 **WGS84 存储**，展示前 `wgs84→gcj02`、选点回填前 `gcj02→wgs84`。设备编辑「地图选点」(`MapPicker.vue`) 共用同一套底图与换算，**禁止各页各写一套地图**。
- **JSON 查看器** `frontend/src/components/JsonViewer.vue`（全局注册 `<json-viewer>`）
  - props `value / minHeight / maxHeight`；合法 JSON 自动缩进格式化（2 空格）、非法内容按原文展示；右上角「复制」。
  - **字符串值里的内嵌报文自动展开**：值以 `<` 开头按 XML 标签缩进美化（叶子 `<tag>text</tag>` 保持一行），值本身是 JSON 字符串再嵌套格式化——杜绝把整段 `alertXml` 转义成单行 `\r\n`。
  - **事件中心、报警管理的排障区（原始报文 / 目标框）一律用它**，禁止再手写 `<pre>` 条；长篇报文给足高度（原始报文 `min-height: 320px`），不得压成单行横条。
- **web 播放器只做播放**（批次 5）。**云台/预置位不做进 web 播放器**——由独立客户端播放器经后端协议接口使用。播放/停止对接外部 ZMS 媒体服务器。

### 8. 电子地图设备图标规范

设备在电子地图上的标记**必须按设备类型用对应图标**（让人看图即知是什么设备），**禁止用几何圆点/临时色块**。

#### 8.1 类型来源
图标类型以**数据字典 `device_type`** 为准（当前 9 类）。新增设备类型必须同时补齐对应图标映射，不得留空白。

#### 8.2 类型 → 图标（映射唯一来源）
| device_type | 中文 | 图标 id | 形态 |
|---|---|---|---|
| bullet | 枪机 | `gun` | 枪机（筒形） |
| dome | 半球 | `dome` | 半球（海螺） |
| ptz | 球机 | `ptz` | 球机 |
| remote_ptz | 遥控枪机 | `gun_remote` | 枪机+遥控标识 |
| remote_dome | 遥控半球 | `dome_remote` | 半球+遥控标识 |
| multi_panorama | 多目全景 | `panorama` | 多镜头全景 |
| multi_split | 多目分割 | `multi_split` | 多画面分割 |
| nvr | NVR | `nvr` | 硬盘录像机（机箱+硬盘位） |
| other | 其他 | `camera` | 通用摄像头 |

#### 8.3 状态（四态，纯矢量自绘）
图标唯一来源为 `frontend/src/components/map/deviceIcons.js`（`getDeviceIcon(rawType,{online,selected})`），运行时按 类型×状态 生成 SVG data URL，**不落 PNG 资源**。四态：
- **在线** `online`：主体深蓝 `#2B3A55`，镜头镂空白。
- **离线** `offline`：主体灰 `#9AA0A6`，镜头镂空白，`opacity .95`。
- **选中在线** `selected`：主体品牌蓝 `#1A73E8` + 品牌蓝 `feDropShadow` 辉光。
- **选中离线** `offline_selected`：主体灰蓝 `#94A3B8` + 灰蓝辉光。
> 高亮**必须**用图标自身集成辉光（`feDropShadow`），**禁止**在地理坐标上另画几何圆（锚点与图标不一致，必然错位）。
> 配色取设计令牌并适配高德浅色底图（规范演示 HTML 的深色预览「在线=白」在浅底图上不可用，故主体改深蓝/品牌蓝/灰）。

#### 8.4 画布与几何
- 画布：常规 `48×40`，`panorama`（多目全景）`56×40`，`viewBox` 同画布。
- 所有图形**底边严格对齐 `y=36`**（底部留 4px 辉光余量），保证四态切换零位移。
- 字典 `device_type` → 图形 id 映射见 `DICT_TYPE_MAP`（含数字/别名回落，未知回落 `camera`）。

#### 8.5 锚点与排布
- OpenLayers 用**分数锚点** `anchor: [0.5, 0.9]`（= 图形底边 y=36 / 画布高 40），即**底边中点对齐地理坐标**；设备名标签置于图标下方。
- 缩放：默认 `scale≈0.92`，选中 `1.05`；四态同一图形与锚点，切换不跳。

#### 8.6 交互（配合 §交互规范）
- 悬停点位：在图标正上方浮出信息浮层（名称/编号/类型/通道/状态），移开消失。
- 点击点位：直接弹播放器（取该设备首个视频通道）。
- 树中选中设备：对应点位切换为**高亮套装**并居中定位。

---

## 4. 前端交互规范（页面展示契约）

> 本节是**页面"展示什么、怎么交互"的唯一契约**，与 §3 前端规范（视觉/布局/配色）并列：
> §3 管"好不好看"，本节管"该不该露、怎么排、怎么删"。
> 新页面/改页面前：先在 §5 页面业务矩阵 按本规范的**页面模板**登记，再写前后端。禁止前端临时拼字段。

### 1. 字段三层（硬规则，全局适用，不可协商）

| 层 | 内容 | 展示策略 |
|---|---|---|
| **业务标识层** | 名称、国标编号(`gb_code`)、类型、状态、时间、位置、级别 | 列表可展示 |
| **系统层** | 内码(`internal_code`，D…/C…)、数据库 `id`、`create_time/update_time`、`raw_json/bbox_json` | **默认隐藏**；只进"排障详情"折叠区 |
| **敏感层** | 密码、`config_json` 凭据、token | **永不展示**；后端已 `json:"-"` 的字段不得再透出 |

铁律：
- **内码、DB id、原始 JSON 一律不进主表列**。用户认的是"国标编号 + 名称"。
- 需要展示"设备/通道"时，用**可读名称**（后端查询 join 补 `deviceName/channelName`），不得用内码顶替。
- 时间列展示用 `YYYY-MM-DD HH:mm:ss`；空值显示 `—`。

#### 1.1 国标码（`gb_code`）的特殊约束

- **只在国标（`protocol=gb28181`）对接场景暴露/展示**；**非国标（ONVIF 等）列表/详情不展示国标码**。
- 国标码是 20 位数字，**可读性弱**：仅作为"国标对接标识"出现，列名要写清（如"国标编号"），且**不作为用户主要识别手段**（主识别用名称）。
- 非国标协议下，代表接入地址的是 `endpoint`（`IP:端口`），**不要**用 `external_key`（ONVIF 的 profileToken 一类内部标识）冒充可读编码展示给用户。

### 2. 列表页模板（每页必须登记这些，缺一不许写 Vue）

写进 §5 页面业务矩阵 对应页面小节：

1. **谁用 / 做什么决策**：决定列顺序——按用户扫读任务排，不按数据字段顺序。
2. **列清单**：列名 · 所属层级(业务/系统/敏感) · 宽度 · 是否可排序。
3. **默认排序**（见 §3）。
4. **分页**（见 §4）。
5. **筛选**：哪些字段可筛。
6. **行操作**：按钮清单（含删除，见 §5）。
7. **空态 / 加载态 / 错误态**（见 §6）。

### 3. 排序

- **列表默认按"添加先后"排序（主键自增 `id`）**，不做逐列点击排序；不用 `update_time`（心跳会污染，重写已把心跳独立到 `last_seen`）。
- **事件/报警列表默认"最新在前"**（时间 DESC）；其中**事件列表提供"正排 / 倒排"切换**（最早在前 ↔ 最新在前），由用户在页面选择。
- 排序与分页都在**后端**完成，前端不对当前页排序。

### 4. 分页

- 默认每页 **15**，可选 **10 / 15 / 20 / 50**。
- 后端分页（`LIMIT/OFFSET`），返回 `{list,total}`；前端不得拉全量再切。
- 切换筛选/排序时回到第 1 页。

### 5. 删除规范

1. **二次确认弹窗显示对象名称**（不是 ID）；批量删除额外确认。
2. **级联按外键**：删设备 → 通道/扩展/绑定（DB `ON DELETE CASCADE`）。
3. **被引用则阻断**：对象被引用（如通道被路线/录像计划引用）→ 后端返回"使用中，请先解绑"，**禁止静默删/级联误删**。
4. **方式**：配置类可硬删；有历史价值的（事件/报警）不直接删，用状态处置（handled/ignored）或归档。
5. 成功/失败都要**明确反馈**；禁止 `.catch(()=>{})` 静默吞错（要么提示，要么记录）。

### 6. 状态

- **空态**：无数据时展示引导文案（如"暂无设备，点击右上角添加"），不是空白。
- **加载态**：`v-loading`；**错误态**：失败要有可读提示并允许重试。
- 危险操作按钮（删除）用危险色；不可用操作（离线时同步）置灰并给 tooltip 说明。

### 7. 页面文案边界（内部决策不上 UI）

- 页面**只展示对用户"操作/理解当前功能"有用的信息**；**不展示内部范围决策、路线图、未实现说明**（如"本次不做级联""暂不支持 X"这类话术）。
- 范围与能力边界写进**契约文档**（`CLAUDE.md` 范围契约、§2 设备接入实施计划），不写进页面。
- 允许出现在页面的提示类文案：操作后果（"删除后不可恢复"）、生效条件（"保存后需重启生效"）、必填/格式校验、空态引导。

### 8. 与 AI 的协作方式（避免"AI 猜列"跑偏）

AI 不擅长凭空猜业务语义，但擅长**按规则填表**。约定：

1. 我先按 §1/§2 规则**草拟**一版列（标注每列层级、排序、删除后果）。
2. 你只做 **删 / 改 / 挪序** 的判断。
3. 定稿写进 §5 页面业务矩阵 后**才写前端**。
4. 永远不让 AI 自己把列定死；凡涉及"露不露某字段"的争议，回到 §1 三层判定。

### 9. 已登记页面一览

见 §5 页面业务矩阵「字段/筛选/能力依赖」各节。新增页面同步在此矩阵登记。

### 10. 页头与页面操作位置（统一设计语言）

全站页头只有一个来源：`frontend/src/components/PageHeader.vue`（全局注册为 `<page-header>`，标题字号/颜色/间距由组件统一，页面不得再手写标题行样式）。

**原则：页头只表达"我在哪"，不承载操作。页头右侧永远不出现任何按钮。**

#### 页头用法

- **一级菜单页**：`<page-header title="与二级菜单同名的标题" />`，不放任何 slot 内容。
- **子页面（从列表钻取进入、非菜单项）**：加 `back` 属性并监听 `@back`，标题写「子页名称 · 父对象名称」，**返回箭头固定在页头左侧**（返回是导航，不是操作）。
  - 禁止把「返回」做成右上角的普通按钮，也禁止塞进工具栏/正文。
  - 返回目标为父列表页固定路由（不依赖浏览器历史）。
- 页头标题右侧只允许**只读标识**（`#extra` slot：协议标签、状态徽标），不得放可点击控件。
- 现存子页面：通道列表（`/devices` 内两态，返回设备列表）、录像计划配置（`/recordPlan/config/:deviceId`，返回 `/recordPlan`）、云端录像（带 `?from=recordPlan` 进入时显示返回）。
- 新增钻取页必须按本规范产出页头；全屏画布类页面（如 `/map`）不受页头约束。

#### 操作按钮位置（硬规则）

| 页面类型 | 操作 | 位置 |
|---|---|---|
| 列表页 | 搜索 / 筛选 / 刷新 / 批量操作 / 新增 | 页头之下的**正文顶部工具栏**（`.toolbar`，表格上方一行） |
| 表单 / 配置页 | 保存 / 提交等写操作 | 正文**底部操作栏**（`.form-actions`，内容最后一行，左对齐） |
| 任意页面 | 破坏性操作（批量删除等） | 工具栏内，danger 样式 + 文字说明作用范围，二次确认 |

- **禁止**把保存 / 返回 / 刷新 / 删除等按钮放在页面右上角（页头右侧），也禁止散落到正文里。
- `.toolbar`、`.form-actions` 的样式定义在 `frontend/src/styles/index.scss`，新页面直接复用，不得另造间距。
- 弹窗 / 抽屉内部按其自身 footer 规范（Element `slot="footer"`），不受本节约束。

### 11. 表格布局硬规范（列宽 / 弹性列 / 父子表）

> 对应典型问题：媒体/图标列虚胖、短文本列吃掉空间、展开子表列不对齐且中间大片留白、操作列挤压换行、整表撑满但无主次。
> **一句话原则：每列按内容定宽，全表只留一个弹性列（名称类长文本）吸收剩余宽度，不允许"谁空谁变宽"。**

**列宽分级（按数据类型，不按主观感觉）**

| 列类型 | 宽度 | 说明 |
|---|---|---|
| 缩略图/图片 | `width 100 ~ 120`，图 72×40 | 定宽，居中；点击放大 |
| 状态/级别/版本/端口 | `80 ~ 110` | 徽章/标签/短数字，居中 |
| IP / 容量 / 槽位 / 计数 | `120 ~ 150` | 定宽 |
| 时间（`YYYY-MM-DD HH:mm:ss`） | `165 ~ 180` | 定宽，禁止换行 |
| 操作列 | 2 项 `110 ~ 130`，3 项 `160 ~ 200` | 按按钮数预留；按钮文字 `nowrap` |
| 名称 / 描述 / 标识（长文本） | `min-width`，弹性 | **每表 1 个（最多 2 个）**，`show-overflow-tooltip` |

**硬规则**

1. **禁止弹性空列**：不得再用 `<el-table-column min-width="1" />` 之类"承接剩余宽度"的占位列——它会把剩余宽度全部吃掉，形成大块空白。剩余宽度交给唯一的弹性列。
2. **弹性列唯一**：多个 `min-width` 列并存时，Element 会把剩余宽度均分给它们（两列各吃一半），导致列与列之间出现"空一大块"。**只允许名称类列不设 `width`**，其余全部显式 `width`。
3. **定长列不撑宽**：图片、状态、端口、时间、版本、操作等列必须显式 `width`，不得依赖自动分配。
4. **长文本单行省略**：加 `show-overflow-tooltip`（Element）或 `overflow:hidden; text-overflow:ellipsis; white-space:nowrap` + tooltip，禁止撑破行高或畸形留白。
5. **父子表**：展开行**不用嵌套 `el-table`**（Element 表头与表体是两张独立表、列宽由 JS 分配，在展开行内易出现表头/表体错位、hover 高亮边界与分隔线对不上），改用**单一 CSS grid 的紧凑表**（表头行与数据行共用同一 `grid-template-columns`，天然对齐），如录制计划展开行的 `220px / 1fr / 100px / 110px`。展开区左右内边距用 `.expand-box`，不自造。
6. **自检**：写/改表后说明各列宽依据（固定列 → 值；弹性列 → 哪一列），并在页面的 §5 登记行里同步列宽。

---

## 5. 页面业务矩阵

> 每个业务页「展示哪些字段、筛什么、依赖哪些能力」的唯一登记处。
> 需要新字段/筛选先去这里登记，再改后端 DTO 与页面。前端禁止临时拼后端不存在的字段。
>
> 下列页面均已在菜单规范登记；标注「实现」的为已落地页面，其余未挂组件的菜单项走 PlaceholderPage。字段 / 筛选 / 能力依赖以本节登记为准。

### 页面清单（对应前端 menu.js）

| 业务域 | 页面 | 路由 | 状态 | 主实体 | 涉及表 |
|---|---|---|---|---|---|
| 应用 | 电子地图 | /map | **实现（设备打点 + 预览）** | device + device_ext | device / channel / device_ext |
| 应用 | 报警管理 | /alarm | **实现** | alarm | alarm / event / event_type |
| 应用 | 事件中心 | /events | **实现** | event | event / event_type / event_subscription |
| 接入 | 设备接入 | /devices | **实现** | device | device / access_binding / channel / device_ext / channel_ext / dict |
| 接入 | 插件管理 | /agents | **实现（受 plugaccess 编译开关门控）** | plugin | agent / plugin |
| 接入 | 国标配置 | /gbConfig | 实现 | gb_sip_config | gb_sip_config |
| 媒体 | 媒体节点 | /mediaServer | **实现（自注册展示）** | media_server | media_server |
| 媒体 | 媒体会话 | /mediaSession | **实现（活动会话排障）** | stream session | 内存会话 |
| 存储 | 基础设施 | /infra | **实现（配置页）** | config.yaml（mysql/redis）/ object_store_config / mqtt_config | config.yaml（mysql/redis）/ object_store_config / mqtt_config |
| 存储 | 存储节点 | /storageNode | **实现（自注册展示）** | storage_node | storage_node |
| 存储 | 录制计划 | /recordPlan | **实现（设备维度连续录制）** | device + record_plan | record_plan / record_plan_channel |
| 存储 | 云端录像 | /cloudRecord | **实现（按通道按天时间轴回放 + 片段删除/不可恢复）** | channel + cloud_record | cloud_record |
| 组织 | 行政区划 | /region | **实现（C 切片）** | region | region / catalog / region_code_mapping |
| 组织 | 业务分组 | /group | **实现（C 切片）** | group | group / catalog |
| 运维 | 接入鉴权 | /accessToken | **实现** | access_token | access_token |
| 运维 | 数据字典 | /dict | **实现** | dict | dict_type / dict_item |
| 用户 | 用户列表 | /user | **实现** | user | user / role |
| 用户 | 角色管理 | /role | **实现** | role | role / user |

> **已移除的菜单（不再迁回）**：分屏监控 `/live`、插件管理 `/plugins`、资源监控 `/dashboard`、历史日志 `/operations/historyLog`、实时日志 `/operations/realLog`、系统配置一级（数据字典并入运维管理）。登录后落地页为 `/devices`。

### 字段 / 筛选 / 能力依赖

> 每个页面实现时在此补充：列表展示列、可筛字段、行内操作、依赖的通道能力项（见 B 切片 `protocol_operation` / `capability`）。

#### /gbConfig 国标 SIP 配置（切片 G，实现）

单行配置（`zws_gb_sip_config` id=1），表单页，**不涉及级联**（本次明确不做上级/下级平台级联）。

- 字段：本机对外 IP / SIP 端口 / 国标域 / 平台国标编号 / 注册密码（留空不改）/ SIP 传输(UDP/TCP) / RTP 传输(UDP/TCP) / 订阅告警 / 预注册 / **自动按区划挂载**（设备上报目录时按区划建树并挂载，**即时生效、无需重启**）。
- 保存后**需重启服务生效**（SIP 服务器在启动时读库装配；自动挂载开关除外）。
- 接口：`GET /api/v1/gb-config`、`PUT /api/v1/gb-config`（密码不回填，留空表示不修改）。

#### /devices 设备接入（第 2 批）

单页两态：设备列表 ↔ 该设备通道列表（页头返回），不新开菜单。

**设备列表态**

- 筛选：关键字（名称 / 国标编号 / 内码）、协议（gb28181 / onvif / plugin[受 plugaccess 门控]）、在线状态（online / offline）、设备类型（字典 `device_type`）。
- 列表列：设备名称 / 厂商（字典 `manufacturer`）/ 型号 / 设备类型（字典 `device_type`）/ 协议（圆点+文字）/ 接入标识（GB 国标编号；ONVIF `IP:端口`；插件 deviceUID；非国标不展示国标码）/ 状态（在线、离线）/ 通道数 / 最近心跳 / 订阅。
- 行内操作：同步（GB/ONVIF/插件；GB 离线禁用；ONVIF 同步即主动连接、发现 profile 落通道；插件同步即经反代重新登录插件并同步通道）、通道、编辑、删除（二次确认含级联说明）。
- 顶部：添加设备（两步向导）、刷新。
- 说明：ONVIF 设备由后台每 15s 扫描启用设备自动连接/发现通道；同步 / 订阅 / 心跳统计依赖真机协议（订阅交互见下「设备订阅开关」）。

**添加设备（两步向导）**

- 第 1 步基础信息含**存储类型**下拉（`cloud` 云端存储 / `device` 设备本地存储）：选择设备类型 `nvr` 时默认 `device`，其它类型默认 `cloud`，用户可改。存储来源是回放链路的唯一判定依据（见 §2「存储来源与回放路由」）。
- 编辑设备可修改存储类型。

- 第 1 步：协议（GB28181 / ONVIF / 插件[受 plugaccess 门控]，卡片选择）、设备名称、厂商（字典）、设备类型（字典）。
- 第 2 步 GB28181：国标编号（20 位，必填、唯一）、注册密码（可空用平台默认）、字符集（GB2312 / UTF-8）、流媒体节点（暂 auto，批次 5）。
- 第 2 步 ONVIF：IP（必填）、端口（默认 80）、用户名、密码；`IP:端口` 唯一。
- 第 2 步 插件：选择在线插件、IP/端口/用户名/密码（作为 `params` 下发插件登录；插件侧设备标识 deviceUID 前端自动取 `IP:端口`，不再单独填写）；经 agent 反代登录插件后落设备/通道。
- GB 第 2 步顶部展示上级平台接入提示（读 `zws_gb_sip_config`）。

**编辑设备（右侧抽屉）**

- 基本信息：设备名称、设备类型（字典）、厂商（字典）、型号、序列号、启用开关。
- 接入信息（只读）：协议、编号/地址。
- 扩展信息：安装位置、经度、纬度、坐标系（字典 `coordinate_system`）、地图选点（OpenLayers，WGS84 回填）、备注、标签。
- 通道列表（内联编辑）：通道名称、通道类型（字典 `channel_type`）、监视方位（GB 方位枚举）、种类、状态、编码列（GB=国标编号 / ONVIF=码流）。
- 提示：设备经纬度保存后同步到该设备全部通道（后续批次落地）。

**通道列表态**

- 列：通道号（物理通道号）/ 名称 / 通道类型（字典）/ 监视方位 / 种类 / 状态 / **编码列** / 操作。**列宽与列位两种协议一致**：GB 的编码列=「国标编号」，ONVIF 的编码列=「码流」，均位于**状态之后**，列宽同为 `min-width 150`。
- 归一化：**一个物理视频源 = 一个通道**；ONVIF 主/子/第三码流不再是多行通道，而是该通道的码流（`zws_stream_profile.role`）。默认通道名 `<设备名称>_channel_<物理通道号>`。
- 码流列（ONVIF，即编码列）：下拉选择主码流 / 子码流 / 第三码流（选项来自通道 profiles，带分辨率），选择结果用于该行「播放」；不同码流各自独立起流/播放地址。
- 操作：编辑名称·类型·方位（批次 2）；**播放**（视频通道）：**弹窗播放**（Jessibuca，纯播放，不带云台/预置位）。插件通道与 GB28181 / ONVIF 走**同一入口、同一列位、同一播放器**，不另起页面、不展示「不支持预览」「云台」等内部范围话术。
  - GB28181：SIP INVITE → ZMS 收流；
  - ONVIF：按所选码流的 profileToken → GetStreamURI（含设备凭据）→ ZMS `proxy/add` 拉流代理，统一返回 flv/ws-flv/hls/rtsp 地址；停止即删除代理。
  - **插件（`protocol=plugin`）**：平台先向在线 ZMS 申请 RTP 收流口（`rtp/open`），经 agent 反代调插件 `/v1/live/start` 下发 `{device_uid, channel_id, stream, rtp:{sdp_ip,rtp_port,mode}}`；插件用 SDK 私有协议取 PS 流打成 RTP/PS 推给 ZMS（不占 RTSP 会话）。插件若回退 `rtsp_url`，由 ZMS `proxy/add` 拉流。`stream`（main/sub）是码流选择，ZMS 流名仍是 `<设备内码>_<通道内码>[_<role>]`。停止预览调插件 `/v1/live/stop` 并关 RTP 口/代理。网页只拿统一的 `urls.flv` 播放，不感知传输方式。
  - 接口：`POST /api/v1/channels/:id/live/start|stop`，body 可选 `{"role":"main|sub|third"}`（缺省主码流）；`GET /api/v1/devices/:id/channels` 每行回带 `profiles`。
- 能力依赖：预览 / 事件订阅 / 云台 / 预置位由协议矩阵提供；**云台与预置位仅客户端播放器使用，web 不展示**。

**依赖字典**：`device_type`、`channel_type`、`coordinate_system`、`manufacturer`（只读接口 `GET /api/v1/dict/items`）。

#### 设备订阅开关（批次 3/4，已实现）

设备列表新增「订阅」列，按协议渲染开关（数据落 `zws_event_subscription`，见 ER §2.6）：

- GB28181：目录 `catalog`、位置 `mobile_position`、报警 `alarm` 三个开关。
- ONVIF：事件 `event` 一个开关。
- 插件：事件订阅 `event`（经插件 IPC，术语统一为「事件订阅」，不再用「布防/撤防」）；开关态与设备离线禁用规则同 GB/ONVIF。
- 开关态来自后端订阅状态；**设备离线时禁用**（需在线才能订阅）。
- 勾选 → 后端 `SubscribeEvents` 并写回 `status=active`；取消 → `UnsubscribeEvents`，`status` 置 ended。
- 失败不改勾选态，提示后端 `last_error`。
- 设备上线后，`enabled=1` 的 kind 自动重订；到期前自动刷新（周期见 `cycle_sec`）。
- 接口（规划）：`GET /api/v1/devices/:id/subscriptions`、`PUT /api/v1/devices/:id/subscriptions/:kind`（body `{enabled}`）。

#### /agents 插件管理（切片 H，受 plugaccess 门控）

> 列表页：展示代理宿主与插件实例，提供插件**启停/重启（插件实例级）**——内嵌形态（builtin）即在 agent 进程内关闭/重建该插件的 HTTP server，**不重启/不停用 agent 进程本身**；事件相关不在此页（事件订阅在 /devices 设备行）。仅当后端 `/api/v1/server/capabilities` 返回 `pluginAccess=true` 时显示菜单与 `plugin` 协议入口。

- 筛选：代理（选择宿主，带主机名/IP 副标）。
- 列表列（插件维度）：插件名称 / 厂商 / 版本 / 协议 / 所属代理（主机名）/ 运行状态（运行中·异常·已停止）/ 最近心跳 / 操作。
- 行内操作：启用（期望态非 enabled 时显示）、停用、重启（停用/重启二次确认）；经 `POST /api/v1/agents/:agentId/plugins/:pluginId/{enable|disable|restart}` 下发 agent。**均作用于插件实例**，与 agent 进程生命周期无关。
- 顶部：刷新。
- 接口：`GET /api/v1/agents`、`GET /api/v1/agents/:agentId/plugins`（`:agentId=all` 表示全部）。
- 空态：提示在宿主插件目录放置含 `plugin.yaml` 的插件，由 agent 自动发现并上报。
- 能力位：`GET /api/v1/server/capabilities → {pluginAccess}`；为 false 时菜单项与 `plugin` 协议选项均隐藏（商业模块未编入）。

#### /events 事件中心（批次 3/4，交互约定见 §4 前端交互规范）

> 定位：**只读的全量事件流**，按时间排序；状态/处置属于报警管理，本页不展示状态、不参与处置。

- 列表列（定宽 + **设备为唯一弹性列**，见 §4.11）：发生时间 165 / 设备 min-width 150 / 通道 160 / 事件类型 130 / 级别 90 / **图片 110**（72×40 缩略图，点击大图）/ 操作 110（详情、回放）。**不设"来源"列**（设备+通道已表明来源），**不设弹性空列**。
- **设备、通道展示可读名称（后端 `deviceName/channelName`），不展示内码。**
- 级别：事件类型的静态属性（`zws_event_type.severity`，入库时以字典为准），不是人工填写。
- 排序：默认最新在前；提供"正排 / 倒排"切换。
- 筛选：时间范围、设备、通道、事件类型、级别（**无状态筛选**）。
- 行内操作：**详情**（抽屉：图片大图；排障区 `bbox`/原始报文用全局 `JsonViewer` **格式化展示**——合法 JSON 缩进美化、等宽字体、一键复制，非法内容按原文显示；报文区高度自适应，不压成单行横条）；**回放**（按 通道 + 事件时刻**前 10s 至后 10s**（20s 窗口），窗口受片段边界收裁并以 `truncated` 标记；返回 `{supported,url,startMs,endMs,durationMs,truncated,reason}`，前端用 `clip` 元信息渲染时间刻度条；录像仍在写入/未封存时返回原因提示；无录像时置灰/提示原因；接口 `POST /api/v1/events/:id/playback`——会打开回放源，属有副作用操作故用 POST）。
- 工具栏：**删除记录**——按时间段删除 / 全部清空（二次确认，删除事件时关联报警级联删除），接口 `POST /api/v1/events/purge`。
- 数据源：`zws_event` join `zws_event_type`；图片来自事件的 `image_url`。

#### /alarm 报警管理（批次 3/4，交互约定见 §4 前端交互规范）

- 列表列（定宽 + **设备为唯一弹性列**，见 §4.11）：报警时间 165 / 级别 90 / 设备 min-width 150 / 通道 160 / 报警类型 130 / **图片 110**（取自关联事件，72×40）/ 处置状态 90 / 处置人 110 / 操作 170（详情、回放、处置）。
- **设备、通道展示可读名称（后端 `deviceName/channelName`），不展示内码。**
- "报警类型"与事件中心的"事件类型"是**同一套字典**（`alarm_code = event_type`）。
- 筛选：时间范围、设备、通道、级别、处置状态。
- 行内：**详情**（抽屉：图片大图 + 处置信息；排障区 `bbox`/原始报文用全局 `JsonViewer` 格式化展示，原始报文取自关联事件 `event_ref`，接口 `GET /api/v1/alarms/:id` 返回 `{alarm,rawJson}`）；**回放**（同事件回放链路：报警时刻前 10s 至后 10s、受片段边界收裁，接口 `POST /api/v1/alarms/:id/playback`）；**处置**（处置结果 handled/ignored + 备注；**处置人取当前登录态**，后端以 JWT username 落库，接口不接受前端传值；已处置行展示"查看处置"只读）。
- 工具栏：**删除记录**——按时间段删除 / 全部清空（仅删报警，事件保留），接口 `POST /api/v1/alarms/purge`。
- 数据源：`zws_alarm`（`zws_event` 中 `alarm_eligible` 事件的投影），图片按 `event_ref` 从事件表补全。

#### /mediaServer 媒体节点 与 /storageNode 存储节点（E 切片，自注册展示）

> ZMS（媒体）与 ZCS（存储）通过 **hook 启动注册 + 心跳** 自动 upsert 入库；页面**只做改名 + 查看状态 + 删除离线节点**，不提供启停/远程控制。
> 删除仅针对**离线节点**（清理脏数据，如旧实例/错误注册），**在线节点删除置灰不可点**，后端同样拒绝。
> hook 入口为公开的 `POST /index/hook/:event`（无鉴权）；ZMS 用 `on_server_started/keepalive`，ZCS 用 `on_storage_started/keepalive`。
> 在线态：心跳刷新 `online=1`；后台巡检 `last_hb` 超窗口（90s）置离线。

**/mediaServer 媒体节点**

- 列表列：节点名称（可改名）/ IP / HTTP端口 / RTSP端口 / RTMP端口 / 状态（在线·离线）/ 最近心跳 / 版本。
- 行操作：改名（就地编辑 + 保存）；**删除**（仅离线可点，二次确认，删除后刷新列表）。顶部：刷新。
- 不展示：`id`、`secret`、`hook_index` 等系统/敏感层。
- 接口：`GET /api/v1/media-servers`、`PUT /api/v1/media-servers/:id`（body `{name}`）、`DELETE /api/v1/media-servers/:id`（在线节点返回失败）。

**/storageNode 存储节点**（存储管理下，`基础设施` 之后）

- 列表列（定宽 + **节点名称为唯一弹性列**，见 §4.11）：节点名称 min-width 180（可改名）/ IP 140 / HTTP端口 95 / 回放RTSP端口 115 / 容量(已用/总 GB) 135 / 槽位(空闲/总) 130 / 状态 90 / 最近心跳 170 / 版本 95 / 操作 130。
- 行操作：改名（就地编辑 + 保存）；**删除**（仅离线可点，二次确认；**连带删除该节点名下云端录像片段记录**，删除后刷新列表）。顶部：刷新。
- 接口：`GET /api/v1/storage-nodes`、`PUT /api/v1/storage-nodes/:id`（body `{name}`）、`DELETE /api/v1/storage-nodes/:id`（在线节点返回失败）。

#### /infra 基础设施（切片 G，配置页）

四个页签：MySQL / Redis / 对象存储 / 消息队列（MQTT）。对象存储与 MQTT 为入库单行配置（`id=1`）；MySQL / Redis 为部署配置（`configs/config.yaml`），页面保存写回配置文件、**重启后生效**。页面只做**配置编辑 + 状态检查**；存储节点与媒体节点的运行状态在 `/storageNode`、`/mediaServer`，本页不重复展示。

**页面版式（四个页签统一）**

- 页签顶部状态行：状态点（在线·绿 / 离线·红 / 未启用·灰 / 待重启·黄）+ 状态文字 + 地址摘要 + 失败原因（灰字）+「刷新」。
- 表单两列分组（短字段并排），底部「保存 / 重置」，不在页面重复写操作说明；MySQL/Redis 保存后仅以页级提示出现一次「重启服务后生效」。

**MySQL**（`configs/config.yaml` → `mysql` 段）

- 字段：Host / Port / User / Password（留空不改）/ Database。
- 必填：Host、Port、User、Database。字符集固定 `utf8mb4`、连接池用 `database/sql` 缺省值，不开放配置。
- 状态：运行时连接 `Ping`（成功=在线，失败回显错误）。
- 接口：`GET /api/v1/infra/database`（MySQL+Redis 配置与状态）、`PUT /api/v1/infra/mysql`。

**Redis**（`configs/config.yaml` → `redis` 段）

- 字段：Host / Port / Password（留空不改）。单库（db 0），不开放库号/连接池配置。
- 必填：Host、Port；Host 为空视为未配置，状态显示「未配置」。
- 状态：按已保存配置做 RESP `PING`（支持 `AUTH`），回显错误。
- 接口：`PUT /api/v1/infra/redis`。
- 保存 MySQL/Redis 后页面提示「需重启服务生效」（服务内存标记，重新进入页面仍提示直到重启）。

**对象存储**（`zws_object_store_config`）

- 字段：启用 / Endpoint / Bucket / AccessKey / SecretKey（留空不改）/ HTTPS / 公网前缀。
- 启用时：Endpoint、Bucket、AccessKey 必填。驱动恒为 MinIO / S3 兼容（固定 path-style），不提供 noop/s3 选择。
- 状态行：启用后对已保存配置的 Endpoint 做 TCP 端口探测（`useSSL` 缺省端口 443 / 否则 80；不校验凭据），结果显示在页签顶部状态行。
- 接口：`GET /api/v1/infra/object-store`、`PUT /api/v1/infra/object-store`、`POST /api/v1/infra/object-store/check`。

**消息队列（MQTT）**（`zws_mqtt_config`）

- 字段：启用 / Broker / 用户名 / 密码（留空不改）/ Topic 前缀。ClientID 前缀、QoS、KeepAlive、TLS 证书用固定合理值，不开放配置。
- 启用时 Broker 必填；Topic 前缀缺省 `zws/events`（须与插件侧一致）。
- 状态行：启用后对已保存配置的 Broker 做 TCP 端口探测（`tcp://` 缺省 1883，`ssl://` 缺省 8883；不校验凭据）。
- 接口：`GET /api/v1/infra/mqtt`、`PUT /api/v1/infra/mqtt`、`POST /api/v1/infra/mqtt/check`。

#### 弹窗播放器（web，纯播放）与 /mediaSession 媒体会话

> 通道列表「播放」→ **页面内弹窗播放**（不再新标签）。播放器为**全局单例模块**（见 §3.7）：页面统一 `this.$player.open({id,name,role})` 调起（点播直链用 `openUrl`），全站只有一个 `PlayerDialog` 实例。引擎 **Jessibuca**：**实时预览统一走 HTTP-FLV（MSE 原生解码，真机验证 WS-FLV 效果差已弃用，换地址直接重建）**；点播/回放（云端录像 ZCS）同为 HTTP-FLV。沿用旧平台成熟的首帧/卡死看门狗与缓冲逻辑。**只播放，不含云台/预置位**（这些仅 zplayer）。
> 取流链路：`POST /api/v1/channels/:id/live/start` → 选在线媒体节点→`rtp/open`→SIP INVITE→返回 `urls`（`flv/hls/rtsp/whep/ws`）；实时预览取 `flv`（`http://<节点IP>:<httpPort>/live/<设备内码>_<通道内码>.flv`），`ws`（WS-FLV）已弃用。关闭弹窗 → `POST /api/v1/channels/:id/live/stop`（BYE + 关 RTP + 关流）。
> 依赖：在线媒体节点（ZMS）、GB28181 设备在线、`gb_sip_config` 已配置。

- 组件：`index.js`（`$player` 插件 + 状态）+ `PlayerHost.vue`（挂在 AppMain）+ `PlayerDialog.vue`（唯一弹窗）+ `Jessibuca.vue`（唯一引擎）。页面不得自带弹窗/播放状态。
- 弹窗头：LIVE/IDLE 状态 + 通道名 + 码率；播放区 16:9，**浅色加载态**（品牌色旋转环 + 呼吸条，纯动画无文字）持续到首帧渲染，随后淡出并切深色舞台；错误态为浅色卡片（说明 + 重新连接）。
- 弹窗已打开时可换通道/换片段：先停旧直播会话，再重建播放引擎起新流；地址切换不得复用旧 MSE 实例。

**/mediaSession 媒体会话（排障）**

- 列：设备/通道（可读名）/ 流标识 `app/stream` / 媒体节点（名 + IP:HTTP端口）/ 状态 / 开始时间 / 播放地址(HTTP-FLV)。
- 行操作：播放（弹窗）、复制播放地址、停止。
- 数据源：预览服务内存中的活动会话（`GET /api/v1/media-sessions`）；空态「当前没有活动会话」。

#### /recordPlan 录制计划（E 切片，设备维度连续录制，实现）

> 交互按**设备**（不是通道）：一台设备一条录制配置，对其**全部视频通道连续录制**（无时段），保留天数由 ZCS 全局配置决定。
> 开启录制链路：对设备每个视频通道，先把 GB 流常驻推入 ZMS（复用预览 `live/start`），再 `ZCS zstorage/record/start?channel=<设备内码>_<通道内码>&url=<ZMS RTSP>`。后台看护器（20s）按 ZCS `record/list` 对齐任务并回写录像状态，断流补推、ZCS 重启重下 start。

- 顶部：搜索（设备名/编号）、状态筛选（全部/录制中/已停止/未添加）、批量开启/停止、刷新。
- 列表列（定宽 + **设备名称为唯一弹性列**，见 §4.11）：展开 │ 设备名称 min-width 180 │ 设备编号 200 │ 在线 90 │ 通道数 80 │ **录像状态** 140（`录制中 N/M` / `已停止` / `未添加`）│ 操作 200。展开行为**CSS grid 紧凑表**（非嵌套 el-table）：通道 220 / 流标识 1fr / 通道在线 100 / 录像状态 110。
- 行操作：未添加 → `开启录制`；已添加 → `查看录像`（跳 `/cloudRecord?deviceId=&from=recordPlan`，云端录像页页头显示「返回」回到本页）+ `停止录制`；另有 `计划配置`（跳 `/recordPlan/config/:deviceId` 录像计划配置子页）。
- 展开行：该设备各视频通道的 `通道名 / 流标识 / 通道在线 / 录像状态`。**未开启录制也列出**（录像状态=`未录制`，流标识为 `<设备内码>_<通道内码>`，与开启后一致）；已开启时以录制计划通道为准。
- 数据源：`GET /api/v1/record/plans`（总览）、`GET /api/v1/record/plans/:deviceId/channels`（展开）、`POST .../enable|disable`。
- **NVR 与云端录制**：NVR 也可开启云端录制；一旦开启，设备 `storage_kind` 自动切为 `cloud`（不再走设备本地录像属性），回放统一走云端。停止录制**不回切**（历史云端片段需继续可回放），如需回到设备本地存储在设备编辑中手动改。

#### /cloudRecord 云端录像（E 切片，按通道 + 按天时间轴回放，实现）

> 不放大列表：选设备→通道→某一天，画**24h 时间轴**（蓝块=有录像）+ **当日片段小列表**；点片段/块一律**弹窗播放**，复用 `PlayerDialog`（Jessibuca）。
> 回放走 HTTP-FLV，但**不能直连**：新 ZCS 下 FLV 路由只在回放 VOD 源已打开时出流，未打开直连会 404。故网页点「播放」先调后端 `POST /api/v1/cloud-records/:id/play`（内部先 `zstorage/playback/start` 打开源，再返回可用 `<app>/<stream>.flv?start=&end=` 地址），前端拿到 `url` 再 `$player.openUrl(url)`。ZCS 无会话内 seek，换片段即再次调用重开（同 zplayer）。

- 左侧：设备 / 通道两态懒加载树（可搜索，仅 video_sensor 通道）。**默认态自动展开第一个设备并选中其第一个视频通道**（进入即可看到时间轴，用户再自行切换）；从录制计划「查看录像」钻取（`?deviceId=`）时改为展开并选中该设备的第一个通道；目标设备无视频通道时退回默认选择。右侧：选中摘要（设备 › 通道）、日期选择 + 快捷「今天/昨天/前天」。从录制计划「查看录像」钻取进入（`?from=recordPlan`）时，页头左侧显示返回箭头（回 `/recordPlan`）；从菜单直接进入则只显示标题。
- 主体：24h 轨道（每 6 小时刻度，录像片段着色块，hover 显示时间范围）+ 当日片段列表（时间范围/时长/大小/播放/**删除**）。
- 删除片段：**不可恢复**（二次确认）。后端以**对象身份**删除：先用 `record/query?channel=&start=&end=` 按“通道 + 段时间”解析该段当前 `object`（对象 id），再调 ZCS `GET /index/api/zstorage/record/delete?objects=<object>` 释放存储，**真正删成功后再删 `zws_cloud_record` 记录**；若片段正在回放或尚未封口（ZCS 只对已封口且无读者的对象生效）则失败保留并提示稍后重试。若 `record/query` 已查不到该段（数据已被覆盖/删除，如数据目录重置、槽位回收复用），视为已删除，直接清理记录、不再报错。接口：`DELETE /api/v1/cloud-records/:id`。
  - 对象身份说明：ZCS 槽号会回收复用、删库会重置，**不能缓存对象 id**（重置后旧 id 可能指向别的段）。故每次删除/回放都实时向 ZCS（盘上权威数据）解析对象 id，按 `start_ms` 精确匹配；复用后的新段起始毫秒必然不同，不会误删/误播到新段。
  - 说明：ZCS 删除是把槽 `reset→FREE`（槽复用后覆盖），非安全擦除，但片段从系统内不再可访问/回放。
- 保留天数说明：由 ZCS 存储节点全局配置决定，本页不单独设置。
- 数据源：`GET /api/v1/cloud-records?channelId=&start=&end=`（查 `zws_cloud_record`，按 `channel_id+start_ms` 索引）；片段由 ZCS `on_record_object` 封口回调登记（`POST /index/hook/on_record_object`，`format=1`、`locator="slot:<id>"`），看护器另以 `record/query` 周期对账补录漏收片段。
- 空态：`请选择设备与通道`、`该日暂无录像`。
- **存储来源**：本页固定查平台云端录像（`zws_cloud_record`），不按设备存储来源分发；设备 `storage_kind=device` 时本页显示“该日暂无录像”（设备侧录像仅经客户端 API 查询/回放，GB28181 / ONVIF Profile G 均已支持）。

#### /region 行政区划 与 /group 业务分组（C 切片，实现）

> 单页两栏：左 = 自关联目录树（懒加载），右 = 所选节点下**已挂载设备**列表。归属唯一事实源为 `zws_catalog`（target_type=device；自动挂载用 channel，见 §2.9）。
> 两页共用组件 `frontend/src/views/org/CatalogPage.vue`（`kind=region|group`），差异仅：区划额外有「一键建树」「编码映射」「国标目录预览」。
> 展示原则：**名称优先、编码折叠**——树节点主显名称，编码作副文本（超长省略、悬浮可见），用户无需记忆国标码。

**目录树（左栏）**

- 懒加载（`GET /regions|/groups/children?parentId=`）；节点显示：名称 · 编码（副文本）· 挂载设备数（角标）。
- 操作：新建根节点 / 新建子节点 / 编辑 / 移动 / 删除（均针对当前选中节点）。
  - 新建/编辑字段：编码、名称（必填）、排序。
  - 区划编码：2/4/6/8 位数字，根 2 位、逐级 +2 且以父码为前缀；新建时按层级自动带入（省级选省、市级选市、区县选区县、基层选 2 位单位序号），也允许手填。
  - 业务分组编码：20 位国标节点码，留空自动生成（根 215 / 子 216），高级可覆盖（须为 215/216 类型）。
  - 移动：弹窗选新上级（懒加载同树，当前节点不可选；不能移到自身或下级）；编码不随移动改变，移动后提示。
  - 删除：二次确认含「下级节点一并删除；仅解除设备挂载，不删除设备」。删除区划节点时 catalog 挂载与编码映射由外键级联清除。

**节点下设备（右栏）**

- 面包屑：当前节点路径（按 parentId 回溯）。
- 筛选：关键字（名称/国标编号）、协议（gb28181/onvif）、在线状态。
- 列表列：设备名称 / 厂商（字典 `manufacturer`）/ 协议 / 设备类型（字典 `device_type`）/ 状态（在线·离线）/ 通道数 / 最近心跳。**不展示内码、DB id**。
- 行操作/顶部：**添加设备**（弹窗多选未挂载设备 → 挂载）、**移除设备**（选中行 → 解除挂载，不删设备）、刷新。
- 空态：未选节点「请选择左侧节点」；已选无设备「该节点暂无设备，点击右上角添加」。

**区划专属**

- 一键建树：省/市/区县三级联选（`GET /regions/civil-codes?parent=`），确认后按区划编码自动补齐上级链路（已存在跳过，`POST /regions/from-civil-code`）。
- 编码映射：维护「区划编码 → 对外 20 位国标码」（`GET/PUT /api/v1/regions/code-mappings`、`DELETE /regions/code-mappings/:id`）。未配置则按 `gbcode.RegionNode` 推导；供级联使用（页面不写级联范围说明）。
- 国标目录预览：`GET /api/v1/catalog/preview` 展示区划 / 业务分组（215/216）/ 区划下挂载通道三类条目（类型、名称、20 位国标编号、上级 20 位国标编号、区划原始码字段 `civilCode`、业务分组根）。

**接口**

- 通用：`GET /{regions|groups}/children`、`POST /{regions|groups}`、`PUT/DELETE /{regions|groups}/:id`、`PUT /{regions|groups}/:id/parent`（移动，body `{parentId}`，空=根）、
  `GET /{regions|groups}/:id/devices`（分页）、`POST/DELETE /{regions|groups}/:id/devices`（挂载/解除，body `{deviceIds}`）。
- 区划专属：`POST /regions/from-civil-code`、`GET /regions/civil-codes`、`GET/PUT /regions/code-mappings`、`DELETE /regions/code-mappings/:id`、`GET /catalog/preview`。
- 删除设备时的 catalog 清理：`DeviceRepository.DeleteDevice` 事务内删除 `target_type=device` 及其通道的 `target_type=channel` 行；删除通道（含目录同步收敛删通道）时在事务内清理该通道的 `target_type=channel` 行（target 多态无外键，须应用层清理）。

#### /user 用户列表（切片 G，实现）

- 列表列：用户名 / 昵称 / 角色 / 状态（启用·禁用）/ 最后登录。**不展示 DB id、create_time/update_time**。
- 排序：id 升序；分页默认 15（10/15/20/50）。
- 筛选：关键字（用户名 / 昵称）、角色、状态；切换筛选回第 1 页。
- 顶部：添加用户、刷新。
- 行操作：编辑（昵称 / 角色 / 启用）、重置密码、删除（二次确认带用户名；**内置管理员与当前登录用户不可删除/禁用**）。
- 新增弹窗：用户名（3–32 位，字母数字 `._-`，唯一）、初始密码（≥6）、昵称、角色、启用。
- 接口：`GET /api/v1/users`（`page/count/query/roleId/status`）、`POST /api/v1/users`、`PUT /api/v1/users/:id`、`PUT /api/v1/users/:id/password`、`DELETE /api/v1/users/:id`。

#### /role 角色管理（切片 G，实现）

- 列表列：角色名称（内置角色带「系统」标记）/ 菜单权限（一级菜单名 tag，`*` 显示全部）/ 用户数。**不展示 DB id、时间列**。
- 顶部：添加角色、刷新。
- 行操作：编辑（名称 + 一级菜单勾选；**内置管理员角色权限固定不可改**）、删除（内置不可删；**仍有用户引用时阻断**并提示用户数）。
- 权限码：与 `layout/menu.js` 一级菜单 `id` 对齐（app/access/media/storage/org/ops/user）；全选存 `*`。
- 生效方式：保存后，相关用户**重新登录**即按新权限渲染侧栏。
- 接口：`GET /api/v1/roles`、`GET /api/v1/roles/menus`（可勾选菜单定义）、`POST /api/v1/roles`、`PUT /api/v1/roles/:id`、`DELETE /api/v1/roles/:id`。

#### /accessToken 接入鉴权（切片 G，实现）

- 列表列：名称 / Token（**掩码**，如 `abcd****wxyz`）/ 状态（启用·停用）/ 备注。**Token 原文不在列表展示**（敏感层）。
- 顶部：添加接入密钥、刷新。
- 行操作：启用 / 停用、重置（换发新 Token，二次确认，成功后弹窗展示完整串**仅此一次**）、编辑（名称 / 备注 / 启用）、删除（二次确认）。
- 新增弹窗：名称（必填）、Token（留空自动生成 32 位十六进制）、备注、启用；保存成功后弹窗展示完整 Token。
- 接口：`GET /api/v1/access-tokens`、`POST /api/v1/access-tokens`、`PUT /api/v1/access-tokens/:id`、`PUT /api/v1/access-tokens/:id/enabled`、`POST /api/v1/access-tokens/:id/reset`、`DELETE /api/v1/access-tokens/:id`。

#### /map 电子地图（应用管理，实现）

> OpenLayers 实现。地图画布为可复用模块 `components/map/MapCanvas.vue`（与 `MapPicker.vue` 共用 `olMapBase.js`，禁止各页各写地图）。底图为**高德 XYZ 瓦片（免 key）**，坐标系 GCJ02；设备坐标按 WGS84 存储，展示前 `wgs84→gcj02` 纠偏。
> 数据来源：`GET /api/v1/map/devices`（device ⋈ device_ext 中有经纬度的设备：id/名称/编号/类型/在线/经纬度/地址/通道数）。

- 布局：左侧目录树（行政区划 / 业务分组，懒加载，点设备定位）+ 右侧地图画布；右上工具条（搜索名称/编号、只看在线、刷新、设为默认中心、已定位/显示计数）+ 左下图例（在线/离线）。
- 交互：有经纬度的设备按类型图标打点（在线/离线/选中四态）；**hover 显示设备信息卡**（名称/编号/类型/通道数/状态）；**点击点位** → 取该设备视频通道（多通道优先在线通道、主码流）→ 调起全局播放器 `this.$player.open`；离线设备直接提示不打开播放器；加载后自动缩放到全部标记范围（已保存默认中心时优先用默认中心）。
- 空态：无定位设备时地图为空，工具栏计数显示 0（不额外弹提示）。
- 说明：设备经纬度在「设备接入」新增/编辑的地图选点回填后即可在地图显示。

---

