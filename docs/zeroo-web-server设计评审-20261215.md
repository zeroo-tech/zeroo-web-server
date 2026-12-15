# zws 设计评审记录（2026-12-15）

> 评审范围：`zeroo-web-server设计契约.md` §1 数据模型 + §2 设备接入实施计划，对照 `sql/init_zws_mysql.sql` 与 `internal/` 代码。
> 按四个域（设备与接入 / 目录与归属 / 事件与报警 / 媒体与存储），每条按「场景 → 现在怎么做 → 什么时候会坏 → 怎么改」记录。
> 状态：**已修** / **待办** / **待拍板**。

## 一、会写坏数据 / 误删数据（优先）

### 1. 通道重复入库 —— 已修
- **场景**：同一设备同时触发两次通道同步（如 GB 重注册自动同步 + 人工点「同步」，或 ONVIF 重连同步与人工同步重叠）。
- **现在**：`UpsertChannel` 靠 `(device_id, external_key)` 先查后插做幂等，但 `zws_channel` 没有这个唯一键，只有普通索引 `idx_channel_device`。
- **会坏**：两次 `SELECT` 都查不到，都走 `INSERT`，同一路通道出现两行；之后反查只命中其中一行，另一行成为僵行，流名/事件归属各算各的。
- **改法**：加 `UNIQUE KEY uk_channel_device_ext (device_id, (NULLIF(external_key,'')))`；`UpsertChannel` 插入撞键时回查已有行按更新处理。
- **落地**：`sql/init_zws_mysql.sql` 已加唯一键；`docs/zeroo-web-server设计契约.md` §2.2 已补说明；`channel_repository.go` `UpsertChannel` 已加撞键回查。

### 2. 插件设备字段截断（唯一键不改）—— 已修
- **场景**：一个 agent 下挂多个插件；agent_id / plugin_id 偏长时拼接出的实例 ID 超列宽。
- **现在**：`plugin_instance_id VARCHAR(128)` 比 `zws_plugin.instance_id VARCHAR(160)` 还短（实际 `<agent_id>-<plugin_id>` 最长 257）。
- **会坏**：长实例 ID 写入时报 `Data too long` / 截断，agent 上报或设备接入失败。
- **改法（拍板结论）**：`instance_id` / `plugin_instance_id` 统一 `VARCHAR(32)`，代码侧超长截断（`plugin.ClipInstanceID`）；绑定唯一键 `(protocol, external_id)` **保持不变**——deviceUID = `ip:port` 是设备唯一值，跨实例同 `ip:port` 视为同一设备，撞车即拒绝。
- **落地**：`sql/init_zws_mysql.sql` 两列改 32；`domain/plugin` 增 `ClipInstanceID`；`agent/service.go` 拼 instance_id 时截断；`pluginaccess/service.go` 写绑定/回填时截断；GORM 模型与契约 §2.2/§2.12 同步。

### 3. 通道重同步级联删除历史事件/报警 —— 已修
- **场景**：GB 目录同步 / ONVIF 码流同步 / 插件同步通道时，NVR 等设备某次上报的通道列表暂缺一路（临时通道不全），平台按“不在本次列表里的通道”执行 `DeleteChannelsNotIn`。
- **现在**：`zws_event.channel_id` 外键是 `ON DELETE CASCADE`；`zws_alarm` 经 `fk_alarm_event → zws_event` 级联。
- **会坏**：删通道一行，该通道所有历史事件和报警一起被级联删掉。
- **改法（拍板结论）**：`fk_event_channel` 改 `ON DELETE SET NULL`，保留历史事件/报警（展示靠冗余 `channel_internal_code`）。`fk_event_device` 维持 `ON DELETE CASCADE`（删设备同步删事件是原设计，设备不在了留事件无意义）。（原 `zws_event_source` 表已按待拍板结论删除。）

### 4. 事件图片 24 小时后全部失效 —— 已修
- **场景**：隔几天回看报警列表里的抓拍图。
- **现在**：事件入库时生成 24 小时有效的预签名链接，直接把链接存进 `zws_event.image_url`，查询原样返回。
- **会坏**：超过 24 小时所有历史报警图片都打不开。
- **改法**：表只存对象 key，读路径按对象存储配置现生成链接（配了 `public_base` 给直链，否则短时预签名，每次查询重新生成）。
- **落地**：`eventingest` 入库只存 key（`url` 仅无 key 时兜底）；`application/event` 查询出参统一转换（`http(s)` 开头原样返回，兼容历史数据）；`objectstore.AccessURL` 生成地址；`cmd/server` plugaccess 装配注入 resolver。旧数据不处理。

### 4-补. 删事件/删设备同步清理图片 —— 已修
- **场景**：清空事件记录（全量或按时间范围），或删除设备（其事件随外键级联删除）。
- **现在（改前）**：只删数据库行，对象存储里的图片无任何删除入口，成为孤儿一直占盘。
- **改法**：对象存储加 `RemoveObject`；`PurgeEvents` 删前收集满足条件的图片 key、库删成功后逐个删对象（尽力而为，失败记日志）；删设备前收集该设备事件图片 key，删除成功后清理；`PurgeAlarms` 只删报警不删图片。MQTT 消息不持久化（clean session + retained=false），无需清理。

### 5. 事件号撞号导致报警挂错设备 —— 已修
- **场景**：插件 MQTT QoS1 重复投递，或 GB 报警重发；旧实现里 GB/ONVIF 的 event_id 是纳秒随机拼的，既不能去重、又可能撞号。
- **现在**：`event_id` 全局唯一；写入冲突时静默忽略，但流程继续写报警，报警可能指向别的设备的同号事件。
- **会坏**：事件没入库，报警却挂到别的事件的 event_id 上，显示错设备/错时间。
- **改法（拍板结论）**：**删掉 `event_id`，事件身份就用自增 `id`**；报警改为 `event_ref BIGINT` 外键指向 `zws_event.id`。幂等改为自然键唯一键 `uk_event_dedup(source, device_internal_code, channel_internal_code, event_type, occurred_at)`，冲突即视为重复，跳过报警投影。GB/ONVIF 不再自己编号。

### 6. 删除设备/通道后录像记录孤儿 —— 已修（仅设备删除）
- **场景**：删掉一台设备（用户操作）。通道重同步导致的通道行删除不在此列（通道可能只是临时未上报）。
- **现在**：四张录像表无外键，删设备只清目录挂载，不动录像表；ZCS 上已封口片段继续占磁盘。
- **改法（拍板结论）**：删设备前调用录像清理：停止该设备各通道的 ZCS 录制任务并释放预览引用 → 删除云端录像片段（按所属存储节点删槽位/对象，物理尽力而为）→ 清空计划/时段/通道记录。清理失败则中止删设备（可重试）。

### 7. 录像片段互相覆盖丢历史 —— 非问题（复核 ZCS 源码后确认）
- **场景**：ZCS 回收旧片段槽位后，新片段复用同一槽号。
- **复核结论**：查 ZCS 源码（`zeroo-media-fusion/closed/storage`）：槽位是预分配定长文件，一槽一段，回收即原地覆盖；ZCS 自己的 SQLite `record_object` 也是 `UNIQUE(locator)` 按 locator upsert。平台按 locator 覆盖写入与其语义一致；槽位复用=旧数据物理消失，覆盖记录即正确收敛（ZCS 录制中每 ~3s 上报滚动 end，复用后 3s 内平台行即被新段接管）。**不改**。

### 8. 多节点/多盘位下片段身份与路由 —— 已修
- **场景**：分布式部署多台 ZCS；单节点多盘位。
- **现在（改前）**：① 片段唯一键 `(channel_key, locator)` 缺节点维度——各节点槽位号独立编号（`slot:5` 每台都有），跨节点撞键互相覆盖；② `storage_node_id` 写的是 NodeID/IP 二义值、无索引，ZCS 缺省 `server_id` 全是 `zcs_server`；③ 回放/删除/对账都用 `pickStorageNode()`（第一台在线节点）；④ `record_plan_channel.storage_node_id` 从不落库；⑤ 批量删除按槽号盲删，多盘不安全。
- **改法（拍板结论）**：
  - 节点标识统一 `<ip>_<server_id>`（`domain/media.StorageNodeID`），存储节点注册与片段回调同一口径；ZCS `on_record_object` 回调增加 `ip` 字段。
  - 片段唯一键改 `(storage_node_id, channel_key, locator)`；`storage_node_id` 统一存节点标识，回放/删除/对账按片段所属节点路由（`storageNodeByID`）。
  - 起录时把选中节点写入 `record_plan_channel.storage_node_id`；对账/看护按通道各自节点执行。
  - 批量删除改为按 `record/query` 解析 object id 后按对象删除，不再按槽号盲删；locator 由 ZCS 保证节点内唯一，平台当不透明字符串。

### 9. 设备离线，通道仍显示在线 —— 已修
- **场景**：设备断网超过离线窗口（GB 心跳超时 / ONVIF 探活失败 / 插件探活失败 / 巡检超时）。
- **现在**：置离线只改 `zws_device.online`；`zws_channel.online` 有 setter 但全仓无调用。
- **会坏**：设备详情离线、通道列表和目录树仍显示“在线”，目录在线计数错误。
- **改法**：设备置离线统一联动通道置离线——`DeviceRepository.SetOnline(false)` 与 `MarkStaleOffline` 在同一事务内把该设备通道更新为 `online=0/status=OFF`；设备上线不代填通道状态（由协议同步回填）。

### 10. 插件状态不随 agent 掉线/插件消失收敛 —— 已修
- **场景**：agent 进程挂了，或 agent 上报的插件列表少了一个插件。
- **现在**：agent 心跳超时只清插件 `online/endpoint`，`actual_state` 仍 `running`；插件从上报列表消失时旧行不清理。
- **会坏**：管理页显示运行中但实际调不通。
- **改法**：新增 `actual_state=unknown`（平台无法确认）。agent 心跳超时、被吊销、本次心跳未上报的插件统一置 `online=0 / endpoint 清空 / actual_state=unknown`；插件列表按全量语义处理（字段缺省不清，显式空数组则全部置离线）。

## 二、规则散落 / 抽象未接线（影响后续加协议、插件）

### 11. 能力组合有四套来源，互相打架 —— 已修
- **场景**：前端/客户端判断某路通道能不能云台、能不能回放。
- **现在**：
  - `zws_protocol_operation` 有表有种子，但没有代码读它；
  - `zws_capability` 只有 ONVIF 同步写，GB 同步不写；
  - 展示侧（`clientcatalog`）自行计算：`play` 恒定给、只看 `supported`、看 `channel_ext.ptz_type>0` 补云台、看 `storage_kind` 补回放；
  - 插件 manifest 能力不投影到通道。
- **会坏**：同一通道不同端显示能力不一致；GB 能力永远缺；新插件要改展示代码。
- **改法**：唯一推演入口 `channel.DeriveCapabilities(协议矩阵 ∩ 设备/插件声明, PTZType, 是否设备本地存储)`。协议矩阵从 `zws_protocol_operation` 读（新增 `ListProtocolOperations`），种子补 `plugin` 行；GB 目录同步、ONVIF 同步、插件通道同步各自整表覆盖写入 `zws_capability`；插件 manifest 能力映射后与矩阵取交集。展示侧 `clientcatalog` 改为只读三态全真的能力行，删掉自行拼装。

### 12. 播放 URL 规则散在四处 —— 已修
- **场景**：web 播放器与桌面客户端播同一个通道（直播/回放）。
- **现在**：只有一套防盗链签名，没有流层/按端加密之分；URL 模板散在 `preview`、`playback`、`record` 4 处（RTSP 端口兜底三处各不相同：无兜底/554/8554）；云端回放地址还调用签名但 ZCS 无验签实现。
- **会坏**：地址格式不匹配、链接泄露可直接看云端回放（签名形同虚设）、加协议改多处。
- **改法**：统一收进 `playurl` 单出口：`LiveURLs` / `StreamPlaybackURLs` / `CloudPlaybackURLs` / `CloudPlayBase`，RTSP 端口缺省统一 8554。签名只作用于 ZMS 出流的直播与设备回放；**云端回放明确不签名**（ZCS 源码无鉴权），删掉云端地址上的无效 token/exp。时间单位定死：API 毫秒，RTSP `start=` 毫秒、FLV `start=/end=` 秒。

### 13. 多节点负载均衡：目前没做 —— 已修
- **场景**：部署两台 ZMS 或两台 ZCS。
- **现在**：选节点 = 在线节点按 id 排序取第一个；空闲槽位、已用容量不参与选择；看护器只查一台 ZMS；`Disable` 停止录制只打第一台；选中节点不落库；会话不迁移。
- **会坏**：第一台扛全部流量、第二台闲置；第一台挂了自愈仍打向旧节点，新请求落第二台，同一路流两节点并存、地址漂移；多节点时其他节点的会话被误判断流反复自愈。
- **改法**：
  - ZMS：按活动会话数最少 + `(stream, 节点 id)` 哈希亲和选节点；巡检与 `AliveStreams` 汇总全部在线节点；当前节点离线或连续自愈失败 3 次才换节点并清旧节点残留，新地址随心跳返回。
  - ZCS：按空槽 + 容量利用率 + `(通道键, 节点 id)` 哈希选节点；`Enable` 按通道选节点落库（重新启用沿用在线节点），`Disable`/对账按各通道节点路由；离线或连续失败 3 次才迁节点并落库。

### 14. 加一个新协议要改十几处 —— 已修（云台/预置位/巡航）
- **场景**：未来接入新协议或插件协议。
- **现在**：`channeldrv.Driver` 接口定义了但全仓零引用；实际分发是 `control` 15 处 `switch 协议`、`preview` 几处 switch、`access` 的 if 判断。
- **会坏**：加协议要翻遍 switch 逐个改，漏一处某功能不通。
- **改法**：`control` 抽 `driver` 接口（PTZ/预置位/状态/绝对-相对定位/巡航），GB 与 ONVIF 实现分到 `gb.go`/`onvif.go`，`NewService` 按协议注册，15 处 switch 收敛为一次注册表分发；删除零引用的 `channeldrv` 空壳包。预览侧 `create` 仍保留一处按协议 switch（GB/ONVIF/插件取流形态不同），已列为后续收敛项；`access` 的协议判断由可注入的 `ONVIF`/`PluginSyncer`/`PluginSubscriber` 接口承接。

### 15. 事件入库/投影三套实现已漂移 —— 已修
- **场景**：GB 报警、ONVIF 事件、插件 MQTT 事件分别进入。
- **现在**：三条路径各写一套“归一 → 查字典 → 是否投影报警 → 写事件/报警”，细节已分叉（ONVIF 级别/投影硬编码，GB 不看字典）；事件和报警两次独立写，报警失败仅日志。
- **会坏**：同类型事件不同协议表现不同；事件成功报警失败永远补不回来。
- **改法**：统一 `event.IngestInput` + `eventingest.Service.Ingest`：协议侧只负责解析与转换；字典归一（未注册→other、级别取字典、按 `alarm_eligible` 投影）集中一处；仓储新增 `SaveEventWithAlarm` 在同一事务写事件与报警（幂等命中自然键则都不写，任一失败回滚）。插件信封解析移到 `pluginaccess.EventHandler`；字典补 `alarm` 种子（GB 未识别报警兜底码，投影报警）。

### 16. 区划树：移动后不能改名；自动挂载只加不删 —— 已修
- **场景一**：区划节点移动后改名。
- **现在**：移动不改编码，更新时又强制校验“子码=父码前缀+2位”。
- **会坏**：改名直接被拒。
- **场景二**：设备上报的 `civil_code` 变化或被清空。
- **现在**：自动挂载只插入新挂载，旧区划挂载不清。
- **会坏**：通道同时挂在旧、新区划下；清空区划码后仍残留旧挂载。
- **改法**：移动策略定死为**只允许同父级内调序**（跨级移动拒绝 `ErrRegionMoveParent`）；编辑时编码留空/未改动保留原码，仅改编码才校验父前缀。自动挂载 `EnsureMountChannel` 先清该通道旧区划挂载再挂新值（`RemoveChannelRegionMounts`），区划码清空/无法识别只清不挂；`OnCatalog` 对空区划码也回调清理。

### 17. 区划树对外输出断链 —— 已修
- **场景**：生成国标目录树（级联/客户端懒加载）。
- **现在**：区划节点自身编号输出原始区划码（如 `110101`），但其子节点/挂载通道的父编号输出 20 位国标码。
- **会坏**：子节点父编号指向不存在的节点，目录树接不上。
- **改法**：契约定死对外编号一律 20 位国标码（映射优先、否则规则推导）：`BuildCatalog` 区划条目 `DeviceID` 改用 `regionGB`（映射/推导），原始区划码只放 `CivilCode` 字段；节点自身编号与子节点/通道的父编号同口径。

### 18. agent 与主程序接口边界不一致 —— 已修
- **场景**：平台调插件；插件进程重启丢会话。
- **现在**：平台出站调插件用全局口令而不是该 agent 的独占口令；探活不区分错误类型都补登录（`IsNotLoggedIn` 已实现未用）；补订阅异步发出、失败仅日志、下轮不补。
- **会坏**：凭据不对称；真离线时反复登录有锁号风险；插件重启后订阅丢失找不回。
- **改法**：出站统一用 agent 独占口令；探活只对“未登录”补登录；补订阅可重试/落状态由探活对账。
- **落地**：`port.IPCClientFactory.For(endpoint, agentToken)` 带所属 agent 独占口令（`plugin.AgentAccessToken`，未签发回退接入口令），插件接入/事件订阅/预览取流所有出站调用统一；`agent.SetState` 控制调用改用 `ag.Token`。探活 `probeDevice` 仅在 `port.IsNotLoggedIn` 时补登录，其它错误直接置离线。补订阅新增 `event.SubStatusPending`：会话恢复把订阅置 `pending` 并清 `remote_id` 后尝试下发，失败保留 `pending`，每轮在线探活经 `eventsub.ReconcileDevice` 重试（状态落库，平台重启可接上）。

### 19. 边缘网关：一 agent 多插件三个卡点 —— 已修（②拍板维持 1:1）
- **场景**：一个 agent 挂多个设备接入插件；或同一设备既被插件管又走 GB 上报。
- **现在**：agent→插件→设备两层关系正确（复用统一资产表），但：① 绑定唯一键未带插件实例（第 2 条）；② 设备↔绑定 1:1，不能多协议接入并存；③ 插件能力不投影统一能力表（第 11 条）。
- **改法**：先修 2、11；第 ② 点待拍板。
- **落地**：① 已按第 2 条拍板收敛（`instance_id/plugin_instance_id` 统一 32 位截断，绑定唯一键保持 `(protocol, external_id)`、`deviceUID=ip:port` 跨实例撞车即拒）；③ 已按第 11 条落地（插件 manifest 能力 ∩ 协议矩阵推演后写 `zws_capability`）；② 拍板维持设备↔绑定 1:1（一台设备只走一种协议接入），契约 §2.2 已写明。

## 三、已拍板

- **设备与接入绑定**：已定——**维持 1:1**（一台设备只走一种协议接入）；契约 §2.2 已写明，第 19 条收尾。
- **`zws_event_source` 表**：已定——**删表**（全链路无读写，ONVIF 来源映射内置在驱动里）；已从 `sql/init_zws_mysql.sql`、GORM 模型与契约移除。
- **云端回放签名**：已定——**云端回放不签名**（ZCS 源码无鉴权实现，推送密钥无法生效），删除云端地址上的 token/exp，靠网络边界保护；如后续需要，先给 ZCS 补验签再开。

## 建议先修顺序

**第一梯队（会真出错的）**：1（已修）→ 2（已修）→ 3（已修）→ 7（复核非问题）→ 4（已修）→ 6（已修）→ 5（已修）→ 8（已修）
**第二梯队（收敛抽象）**：11 能力 `Resolve`（已修）→ 14 接入 Driver（已修）→ 12 播放 URL 收敛（已修）→ 13 选节点策略（已修）→ 15 统一事件 Ingest（已修）
**第三梯队（已拍板）**：16/17 区划树（已修）、18 agent 边界（已修）、19 边缘网关（已修）
