-- ============================================================================
-- zws-web-base 初始化 SQL —— 当前仅登录所需：用户表 zws_user（全库唯一表）
-- 空库直接执行本脚本即可；库名需与 configs/config.yaml 的 mysql.database 一致。
-- 契约：表前缀 zws_；时间字段 VARCHAR(50)（格式 2006-01-02 15:04:05）。
-- ============================================================================

CREATE DATABASE IF NOT EXISTS `zws_base` DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_unicode_ci;
USE `zws_base`;

DROP TABLE IF EXISTS `zws_user`;

-- G. 角色（用户归属；权限码 = 前端一级菜单 id，'*' 表示全部）
DROP TABLE IF EXISTS `zws_role`;
CREATE TABLE `zws_role`
(
    `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `name`        VARCHAR(50)  NOT NULL COMMENT '角色名称',
    `authority`   VARCHAR(512) NOT NULL DEFAULT '[]' COMMENT '权限：* 或 JSON 数组（一级菜单码）',
    `builtin`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '内置管理员角色：权限固定、不可删',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_role_name` (`name`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='角色';

INSERT INTO `zws_role` (`id`, `name`, `authority`, `builtin`, `create_time`, `update_time`)
VALUES (1, '管理员', '*', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

CREATE TABLE `zws_user`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `username`    VARCHAR(64) NOT NULL COMMENT '登录名',
    `password`    VARCHAR(100) NOT NULL COMMENT '密码哈希（bcrypt，60 字节）',
    `role_id`     BIGINT      NOT NULL DEFAULT 1 COMMENT '角色 id（zws_role）',
    `nickname`    VARCHAR(64) NOT NULL DEFAULT '' COMMENT '昵称',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '是否启用：1 启用 0 禁用',
    `last_login`  VARCHAR(50) NOT NULL DEFAULT '' COMMENT '最后登录时间',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_user_username` (`username`),
    KEY `idx_user_role` (`role_id`),
    CONSTRAINT `fk_user_role` FOREIGN KEY (`role_id`) REFERENCES `zws_role` (`id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='用户';

-- 默认管理员 admin / admin（bcrypt cost=10，内置管理员角色 role_id=1）。
-- 如需重置密码：`go run ./cmd/hashpass 新密码` 生成新哈希替换 password 列。
INSERT INTO `zws_user` (`username`, `password`, `role_id`, `nickname`, `enabled`, `create_time`, `update_time`)
VALUES ('admin', '$2a$10$59EFZVSdX8L0MrhbTEccfO4lCAHu.i0HCFcbkVRnDyyA.Px3v/DJO', 1, '管理员', 1,
        DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- G. 对外接入密钥（外部集成方携带 ?token=；列表只回显掩码）
DROP TABLE IF EXISTS `zws_access_token`;
CREATE TABLE `zws_access_token`
(
    `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `name`        VARCHAR(128) NOT NULL COMMENT '集成方名称',
    `token`       VARCHAR(128) NOT NULL COMMENT '密钥串（敏感，列表掩码）',
    `enabled`     TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '是否启用：1 启用 0 停用',
    `remark`      VARCHAR(255) NOT NULL DEFAULT '' COMMENT '备注',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_access_token_token` (`token`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='对外接入密钥';


-- ===========================================================================
-- A. 物模型与接入 —— 设备 / 接入绑定 / 通道 / 扩展 / 码流
--    （本期实现 gb28181 + onvif 接入）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_device`;
CREATE TABLE `zws_device`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `internal_code` VARCHAR(32)  NOT NULL COMMENT '平台内码 D…（对外身份/流名/事件）',
    `gb_code`       VARCHAR(20)  DEFAULT NULL COMMENT '国标设备码（国标接入；其它协议可空）',
    `name`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '设备名称',
    `manufacturer`  VARCHAR(255) DEFAULT NULL COMMENT '厂商',
    `model`         VARCHAR(255) DEFAULT NULL COMMENT '型号',
    `firmware`      VARCHAR(255) DEFAULT NULL COMMENT '固件版本',
    `serial_number` VARCHAR(255) DEFAULT NULL COMMENT '序列号',
    `device_type`   VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备类型（字典 device_type）',
    `storage_kind`  VARCHAR(16)  NOT NULL DEFAULT 'cloud' COMMENT '存储来源（cloud 云端 ZCS / device 设备本地 NVR）',
    `online`        TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '运行时在线',
    `enabled`       TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '是否启用（停用不参与调度）',
    `status`        VARCHAR(32)  NOT NULL DEFAULT 'OFF' COMMENT '注册状态',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_internal_code` (`internal_code`),
    -- 空串不进唯一键：NULLIF 让多台无国标码设备并存，真实码仍唯一（MySQL 8 函数索引）
    UNIQUE KEY `uk_device_gb_code` ((NULLIF(`gb_code`, '')))
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备（物理资产，稳定信息）';

DROP TABLE IF EXISTS `zws_access_binding`;
CREATE TABLE `zws_access_binding`
(
    `id`                 BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`          BIGINT       NOT NULL COMMENT '所属设备',
    `protocol`           VARCHAR(16)  NOT NULL COMMENT 'gb28181 | onvif | plugin',
    `mode`               VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'passive | active',
    `external_id`        VARCHAR(255) NOT NULL DEFAULT '' COMMENT '协议侧设备号（GB码/ONVIF地址/插件deviceUID）',
    `endpoint`           VARCHAR(255) DEFAULT NULL COMMENT 'ip:port',
    `plugin_instance_id` VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '插件实例ID（protocol=plugin 时关联 zws_plugin.instance_id，约定最长32）',
    `config_json`        LONGTEXT COMMENT '协议凭据/参数（GB密码/ONVIF用户名密码等）',
    `status`             VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '接入状态',
    `last_seen`          BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(unix ms)',
    `create_time`        VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`        VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_binding_device` (`device_id`),
    UNIQUE KEY `uk_binding_external` (`protocol`, (NULLIF(`external_id`, ''))),
    KEY `idx_binding_plugin` (`plugin_instance_id`),
    CONSTRAINT `fk_binding_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备接入绑定(1:1)';

DROP TABLE IF EXISTS `zws_channel`;
CREATE TABLE `zws_channel`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`     BIGINT       NOT NULL COMMENT '所属设备',
    `internal_code` VARCHAR(32)  NOT NULL COMMENT '平台内码 C…（对外身份/流名/事件）',
    `gb_code`       VARCHAR(20)  DEFAULT NULL COMMENT '国标通道码（国标接入；其它协议可空）',
    `external_key`  VARCHAR(255) NOT NULL DEFAULT '' COMMENT '协议侧通道标识（GB通道码/ONVIF token）',
    `kind`          VARCHAR(32)  NOT NULL DEFAULT 'video_sensor' COMMENT 'video_sensor|audio_input|alarm_input|metadata_source',
    `channel_type`  VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '通道类型（字典 channel_type）',
    `name`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '通道名称',
    `online`        TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '在线',
    `status`        VARCHAR(32)  NOT NULL DEFAULT 'OFF' COMMENT '状态',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_channel_internal_code` (`internal_code`),
    UNIQUE KEY `uk_channel_gb_code` ((NULLIF(`gb_code`, ''))),
    UNIQUE KEY `uk_channel_device_ext` (`device_id`, (NULLIF(`external_key`, ''))),
    KEY `idx_channel_device` (`device_id`),
    CONSTRAINT `fk_channel_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道（业务唯一事实来源）';

DROP TABLE IF EXISTS `zws_device_ext`;
CREATE TABLE `zws_device_ext`
(
    `id`            BIGINT         NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`     BIGINT         NOT NULL COMMENT '设备',
    `longitude`     DECIMAL(10, 7) DEFAULT NULL COMMENT '经度',
    `latitude`      DECIMAL(10, 7) DEFAULT NULL COMMENT '纬度',
    `address`       VARCHAR(255)   DEFAULT NULL COMMENT '地址',
    `geo_coord_sys` VARCHAR(50)    DEFAULT NULL COMMENT '坐标系',
    `remark`        VARCHAR(255)   DEFAULT NULL COMMENT '备注',
    `tags`          VARCHAR(255)   DEFAULT NULL COMMENT '标签',
    `extra_json`    LONGTEXT COMMENT '协议长尾',
    `create_time`   VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_ext_device` (`device_id`),
    CONSTRAINT `fk_device_ext_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='设备扩展信息（易变）';

DROP TABLE IF EXISTS `zws_channel_ext`;
CREATE TABLE `zws_channel_ext`
(
    `id`              BIGINT         NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`      BIGINT         NOT NULL COMMENT '通道',
    `longitude`       DECIMAL(10, 7) DEFAULT NULL COMMENT '经度',
    `latitude`        DECIMAL(10, 7) DEFAULT NULL COMMENT '纬度',
    `map_level`       INT            NOT NULL DEFAULT 0 COMMENT '地图层级',
    `ptz_type`        INT            NOT NULL DEFAULT 0 COMMENT '云台类型',
    `direction`       INT            NOT NULL DEFAULT 0 COMMENT '监视方位(GB方位枚举,0=未设)',
    `has_audio`       TINYINT(1)     NOT NULL DEFAULT 0 COMMENT '是否有音频',
    `enabled`         TINYINT(1)     NOT NULL DEFAULT 1 COMMENT '是否启用',
    `tags`            VARCHAR(255)   DEFAULT NULL COMMENT '标签',
    `gb_json`         LONGTEXT COMMENT '国标原始属性存档（禁止用于归属/查询，归属走 zws_catalog）',
    `civil_code`      VARCHAR(16)    NOT NULL DEFAULT '' COMMENT '设备上报国标区划码（目录 CivilCode，仅自动挂载/级联推导）',
    `gb_parent_id`    VARCHAR(160)   NOT NULL DEFAULT '' COMMENT '设备上报父节点编码（目录 ParentID，可 / 分隔多值）',
    `gb_business_group` VARCHAR(20)  NOT NULL DEFAULT '' COMMENT '设备上报业务分组码（目录 BusinessGroupID）',
    `extra_json`      LONGTEXT COMMENT '协议长尾（profileToken/resolution/codec…）',
    `create_time`     VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`     VARCHAR(50)    NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_channel_ext_channel` (`channel_id`),
    KEY `idx_channel_ext_geo` (`longitude`, `latitude`),
    CONSTRAINT `fk_channel_ext_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道扩展信息（易变：经纬度/PTZ/标签）';

DROP TABLE IF EXISTS `zws_stream_profile`;
CREATE TABLE `zws_stream_profile`
(
    `id`            BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`    BIGINT       NOT NULL COMMENT '通道',
    `role`          VARCHAR(16)  NOT NULL DEFAULT 'main' COMMENT 'main|sub|third',
    `name`          VARCHAR(128) NOT NULL DEFAULT '' COMMENT '名称',
    `selector_json` TEXT COMMENT '协议选择器（ONVIF profileToken 等）',
    `codec`         VARCHAR(64)  DEFAULT NULL COMMENT '编码',
    `resolution`    VARCHAR(64)  DEFAULT NULL COMMENT '分辨率',
    `is_default`    TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否默认码流',
    `create_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`   VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_profile_channel_role` (`channel_id`, `role`),
    CONSTRAINT `fk_profile_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='视频通道码流';

-- ===========================================================================
-- B. 能力体系 —— 协议能力矩阵（静态）+ 通道实例能力（三态）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_protocol_operation`;
CREATE TABLE `zws_protocol_operation`
(
    `protocol`    VARCHAR(16) NOT NULL COMMENT 'gb28181 | onvif | plugin',
    `operation`   VARCHAR(64) NOT NULL COMMENT 'play|ptz|preset|event|snapshot…',
    `label`       VARCHAR(64) NOT NULL DEFAULT '' COMMENT '展示名',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '启用',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`protocol`, `operation`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='协议能力矩阵（静态：协议实现了哪些操作）';

DROP TABLE IF EXISTS `zws_capability`;
CREATE TABLE `zws_capability`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `channel_id`  BIGINT      NOT NULL COMMENT '通道',
    `operation`   VARCHAR(64) NOT NULL COMMENT 'play|ptz|preset|event|snapshot…',
    `supported`   TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '设备/协议声明支持',
    `configured`  TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '平台侧已启用（可关闭）',
    `available`   TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '运行时探测当前可用',
    `params_json` TEXT COMMENT '参数',
    `source`      VARCHAR(32) DEFAULT NULL COMMENT '探测来源',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_cap_channel_op` (`channel_id`, `operation`),
    CONSTRAINT `fk_cap_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='通道实例能力（三态制约操作：supported∩configured∩available）';

-- 协议能力矩阵种子：本期 gb28181/onvif/plugin 实现 预览/事件订阅/云台/预置位。
-- 云台与预置位供客户端播放器使用，web 播放器不接入。不做录像查询/回放。
-- 通道能力由同步时经 channel.DeriveCapabilities（矩阵 ∩ 设备/插件声明 ∩ PTZType ∩ 设备本地存储）写入 zws_capability。
INSERT INTO `zws_protocol_operation` (`protocol`, `operation`, `label`, `enabled`, `update_time`) VALUES
('gb28181', 'play',    '预览',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'event',   '事件订阅', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'ptz',     '云台',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'preset',  '预置位',  1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'record',  '设备录像检索', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('gb28181', 'playback','设备录像回放', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'play',    '预览',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'event',   '事件订阅', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'ptz',     '云台',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'preset',  '预置位',  1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'record',  '设备录像检索', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('onvif',   'playback','设备录像回放', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'play',    '预览',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'event',   '事件订阅', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'ptz',     '云台',    1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'preset',  '预置位',  1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'record',  '设备录像检索', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plugin',  'playback','设备录像回放', 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- ===========================================================================
-- C. 目录与归属 —— 行政区划 / 业务分组 / 目录挂载 / 区划编码映射
--    归属唯一事实源 = zws_catalog（多态多挂载）；删设备须应用层清理 target 行。
-- ===========================================================================

DROP TABLE IF EXISTS `zws_region`;
CREATE TABLE `zws_region`
(
    `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `parent_id`   BIGINT       DEFAULT NULL COMMENT '上级区划（自关联）',
    `code`        VARCHAR(20)  NOT NULL COMMENT '区划码（如 110101）',
    `name`        VARCHAR(128) NOT NULL DEFAULT '' COMMENT '区划名称',
    `sort`        INT          NOT NULL DEFAULT 0 COMMENT '排序',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_region_code` (`code`),
    KEY `idx_region_parent` (`parent_id`),
    CONSTRAINT `fk_region_parent` FOREIGN KEY (`parent_id`) REFERENCES `zws_region` (`id`) ON DELETE SET NULL
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='行政区划（自关联树）';

DROP TABLE IF EXISTS `zws_group`;
CREATE TABLE `zws_group`
(
    `id`          BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `parent_id`   BIGINT       DEFAULT NULL COMMENT '上级分组（自关联）',
    `code`        VARCHAR(20)  NOT NULL COMMENT '业务分组码（20 位国标节点码：根 215 / 子 216）',
    `name`        VARCHAR(128) NOT NULL DEFAULT '' COMMENT '分组名称',
    `sort`        INT          NOT NULL DEFAULT 0 COMMENT '排序',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_group_code` (`code`),
    KEY `idx_group_parent` (`parent_id`),
    CONSTRAINT `fk_group_parent` FOREIGN KEY (`parent_id`) REFERENCES `zws_group` (`id`) ON DELETE SET NULL
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='业务分组（自关联树）';

DROP TABLE IF EXISTS `zws_catalog`;
CREATE TABLE `zws_catalog`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `region_id`   BIGINT      DEFAULT NULL COMMENT '所属区划节点（与 group_id 恰一个非空）',
    `group_id`    BIGINT      DEFAULT NULL COMMENT '所属分组节点（与 region_id 恰一个非空）',
    `target_type` VARCHAR(16) NOT NULL COMMENT '挂载对象类型 device|channel',
    `target_id`   BIGINT      NOT NULL COMMENT '挂载对象 id（多态，应用层保证存在）',
    `sort`        INT         NOT NULL DEFAULT 0 COMMENT '排序',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_catalog_region` (`region_id`, `target_type`, `target_id`),
    UNIQUE KEY `uk_catalog_group` (`group_id`, `target_type`, `target_id`),
    KEY `idx_catalog_target` (`target_type`, `target_id`),
    CONSTRAINT `fk_catalog_region` FOREIGN KEY (`region_id`) REFERENCES `zws_region` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_catalog_group` FOREIGN KEY (`group_id`) REFERENCES `zws_group` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='目录挂载（多态多挂载）';

DROP TABLE IF EXISTS `zws_region_code_mapping`;
CREATE TABLE `zws_region_code_mapping`
(
    `region_id`   BIGINT      NOT NULL COMMENT '区划节点',
    `gb_code`     VARCHAR(20) NOT NULL COMMENT '对外国标码（20 位数字）',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`region_id`),
    CONSTRAINT `fk_region_code_mapping_region` FOREIGN KEY (`region_id`) REFERENCES `zws_region` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='区划→对外国标码映射';

-- ===========================================================================
-- D. 事件与报警 —— 事件类型 / 事件信封 / 报警投影 / 事件来源 / 订阅状态
--    （批次 3/4 起由 gb28181 / onvif 驱动写入）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_event_type`;
CREATE TABLE `zws_event_type`
(
    `code`           VARCHAR(64)  NOT NULL PRIMARY KEY COMMENT '事件类型码',
    `name`           VARCHAR(128) NOT NULL DEFAULT '' COMMENT '显示名',
    `category`       VARCHAR(32)  DEFAULT NULL COMMENT 'alarm/info',
    `severity`       VARCHAR(32)  DEFAULT NULL COMMENT 'critical/major/warning/info',
    `alarm_eligible` TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否投影为报警',
    `requires_video` TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否需视频',
    `sort`           INT          NOT NULL DEFAULT 0 COMMENT '排序',
    `enabled`        TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '是否启用',
    `create_time`    VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`    VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间'
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='事件类型（静态注册表）';

DROP TABLE IF EXISTS `zws_event`;
CREATE TABLE `zws_event`
(
    `id`                    BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`             BIGINT       NOT NULL COMMENT '设备',
    `channel_id`            BIGINT       DEFAULT NULL COMMENT '通道（可空）',
    `event_type`            VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '事件类型码（可为未注册值）',
    `severity`              VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '级别',
    `status`                VARCHAR(16)  NOT NULL DEFAULT 'new' COMMENT 'new/handled/ignored',
    `occurred_at`           BIGINT       NOT NULL DEFAULT 0 COMMENT '发生时间(unix ms)',
    `received_at`           BIGINT       NOT NULL DEFAULT 0 COMMENT '接收时间(unix ms)',
    `device_internal_code`  VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备内码（冗余检索）',
    `channel_internal_code` VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '通道内码（冗余检索）',
    `bbox_json`             TEXT COMMENT '目标框',
    `image_url`             VARCHAR(1024) DEFAULT NULL COMMENT '图片地址',
    `raw_json`              LONGTEXT COMMENT '原始报文',
    `source`                VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'gb28181/onvif',
    `create_time`           VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_event_dedup` (`source`, `device_internal_code`, `channel_internal_code`, `event_type`, `occurred_at`),
    KEY `idx_event_device_time` (`device_id`, `occurred_at`),
    KEY `idx_event_channel_time` (`channel_id`, `occurred_at`),
    KEY `idx_event_type_time` (`event_type`, `occurred_at`),
    CONSTRAINT `fk_event_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_event_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE SET NULL
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='事件（统一信封）';

DROP TABLE IF EXISTS `zws_alarm`;
CREATE TABLE `zws_alarm`
(
    `id`                    BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `event_ref`             BIGINT      NOT NULL COMMENT '关联事件 id（zws_event.id）',
    `device_id`             BIGINT      NOT NULL COMMENT '设备',
    `channel_id`            BIGINT      DEFAULT NULL COMMENT '通道',
    `alarm_code`            VARCHAR(64) NOT NULL DEFAULT '' COMMENT '事件类型码',
    `severity`              VARCHAR(32) DEFAULT NULL COMMENT '级别',
    `alarm_time`            BIGINT      NOT NULL DEFAULT 0 COMMENT '发生时间(unix ms)',
    `device_internal_code`  VARCHAR(64) NOT NULL DEFAULT '' COMMENT '设备内码',
    `channel_internal_code` VARCHAR(64) NOT NULL DEFAULT '' COMMENT '通道内码',
    `longitude`             DECIMAL(10, 7) DEFAULT NULL COMMENT '经度',
    `latitude`              DECIMAL(10, 7) DEFAULT NULL COMMENT '纬度',
    `bbox_json`             TEXT COMMENT '目标框',
    `status`                VARCHAR(32) NOT NULL DEFAULT 'unhandled' COMMENT 'unhandled/handled/ignored',
    `handled_by`            VARCHAR(128) DEFAULT NULL COMMENT '处置人',
    `handled_at`            BIGINT      DEFAULT NULL COMMENT '处置时间(unix ms)',
    `remark`                VARCHAR(255) DEFAULT NULL COMMENT '备注',
    `create_time`           VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_alarm_event` (`event_ref`),
    KEY `idx_alarm_time` (`alarm_time`),
    KEY `idx_alarm_status` (`status`),
    KEY `idx_alarm_device` (`device_id`),
    CONSTRAINT `fk_alarm_event` FOREIGN KEY (`event_ref`) REFERENCES `zws_event` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='报警（事件投影 + 处置状态）';

DROP TABLE IF EXISTS `zws_event_source`;
CREATE TABLE `zws_event_source`
(
    `id`           BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`    BIGINT       NOT NULL COMMENT '设备',
    `channel_id`   BIGINT       DEFAULT NULL COMMENT '通道（可空）',
    `kind`         VARCHAR(32)  DEFAULT NULL COMMENT 'gb_alarm/onvif_pullpoint',
    `external_key` VARCHAR(255) DEFAULT NULL COMMENT '协议侧标识',
    `enabled`      TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否启用',
    `config_json`  TEXT COMMENT '配置',
    `create_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    KEY `idx_evsrc_device` (`device_id`),
    CONSTRAINT `fk_evsrc_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE,
    CONSTRAINT `fk_evsrc_channel` FOREIGN KEY (`channel_id`) REFERENCES `zws_channel` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='事件来源';

DROP TABLE IF EXISTS `zws_event_subscription`;
CREATE TABLE `zws_event_subscription`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`   BIGINT      NOT NULL COMMENT '设备',
    `protocol`    VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'gb28181/onvif',
    `kind`        VARCHAR(32) NOT NULL COMMENT 'catalog/mobile_position/alarm/event',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '是否启用订阅',
    `cycle_sec`   INT         NOT NULL DEFAULT 60 COMMENT '订阅周期/刷新(s)',
    `interval_sec` INT        NOT NULL DEFAULT 0 COMMENT '上报间隔(s)',
    `remote_id`   VARCHAR(128) DEFAULT NULL COMMENT '协议侧订阅标识',
    `status`      VARCHAR(16) NOT NULL DEFAULT '' COMMENT 'active/pending/ended/expired/error',
    `last_error`  VARCHAR(500) DEFAULT NULL COMMENT '最近错误',
    `last_notify` BIGINT      NOT NULL DEFAULT 0 COMMENT '最近通知(unix ms)',
    `expire_at`   BIGINT      NOT NULL DEFAULT 0 COMMENT '过期(unix ms)',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_sub_device_kind` (`device_id`, `kind`),
    KEY `idx_evsub_device` (`device_id`),
    CONSTRAINT `fk_evsub_device` FOREIGN KEY (`device_id`) REFERENCES `zws_device` (`id`) ON DELETE CASCADE
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='事件订阅/布防状态';

INSERT INTO `zws_event_type` (`code`, `name`, `category`, `severity`, `alarm_eligible`, `requires_video`, `sort`, `enabled`, `create_time`, `update_time`) VALUES
('motion',         '移动侦测',   'alarm', 'info',    1, 0, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('line_crossing',  '越界侦测',   'alarm', 'major',   1, 1, 2, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('intrusion',      '区域入侵',   'alarm', 'major',   1, 1, 3, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('region_entrance','进入区域',   'alarm', 'major',   1, 1, 4, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('region_exiting', '离开区域',   'alarm', 'warning', 1, 1, 5, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('loitering',      '徘徊',       'alarm', 'warning', 1, 1, 6, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('video_loss',     '视频丢失',   'alarm', 'major',   1, 0, 7, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('tamper',         '遮挡/破坏',  'alarm', 'warning', 1, 1, 8, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('audio_abnormal', '音频异常',   'alarm', 'info',    1, 0, 9, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('face',           '人脸侦测',   'alarm', 'warning', 1, 1, 10, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('plate',          '车牌/车辆',  'alarm', 'info',    1, 1, 11, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('scene_change',   '场景变更',   'alarm', 'info',    1, 1, 12, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('defocus',        '虚焦侦测',   'alarm', 'warning', 1, 1, 13, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('alarm_input',    '报警输入',   'alarm', 'major',   1, 0, 14, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('alarm',          '其它报警',   'alarm', 'major',   1, 0, 15, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('other',          '其它事件',   'info',  'info',    0, 0, 99, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- ===========================================================================
-- G. 国标 SIP 配置（单行，id 固定 1）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_gb_sip_config`;
CREATE TABLE `zws_gb_sip_config`
(
    `id`                   BIGINT      NOT NULL PRIMARY KEY COMMENT '固定为1',
    `ip`                   VARCHAR(64) NOT NULL COMMENT '本平台 SIP 对外 IP',
    `port`                 INT         NOT NULL COMMENT 'SIP 端口',
    `domain`               VARCHAR(32) NOT NULL COMMENT '国标域',
    `device_id`            VARCHAR(32) NOT NULL COMMENT '本平台国标编号',
    `password`             VARCHAR(64) NOT NULL DEFAULT '' COMMENT '注册密码',
    `alarm`                TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '是否订阅告警',
    `require_pre_register` TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '是否要求预注册',
    `transport`            VARCHAR(16) NOT NULL DEFAULT 'UDP' COMMENT 'SIP 传输 UDP|TCP',
    `stream_mode`          VARCHAR(16) NOT NULL DEFAULT 'UDP' COMMENT 'RTP 传输 UDP|TCP',
    `auto_mount_catalog`   TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '设备上报目录时按区划自动建树并挂载',
    `create_time`          VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`          VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间'
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='国标SIP配置';

DROP TABLE IF EXISTS `zws_gb_code_seq`;
CREATE TABLE `zws_gb_code_seq`
(
    `prefix`      VARCHAR(14) NOT NULL COMMENT '编码前缀（中心8+行业2+类型3+网络1）',
    `next_seq`    BIGINT      NOT NULL DEFAULT 0 COMMENT '下一个可用序号',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`prefix`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='国标编码序号分配（本地设备/通道编码生成）';

-- ===========================================================================
-- G. 基础设施配置 —— 对象存储 / MQTT（单行，id 固定 1）
--    页面 /infra 只做配置编辑与连通性检查；敏感字段不出参。
-- ===========================================================================

DROP TABLE IF EXISTS `zws_object_store_config`;
CREATE TABLE `zws_object_store_config`
(
    `id`          BIGINT       NOT NULL PRIMARY KEY COMMENT '固定为1',
    `enabled`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否启用',
    `endpoint`    VARCHAR(255) NOT NULL DEFAULT '' COMMENT '访问地址 host:port 或带 scheme',
    `bucket`      VARCHAR(128) NOT NULL DEFAULT '' COMMENT 'Bucket',
    `access_key`  VARCHAR(128) NOT NULL DEFAULT '' COMMENT 'AccessKey',
    `secret_key`  VARCHAR(256) NOT NULL DEFAULT '' COMMENT 'SecretKey（敏感，不出参）',
    `use_ssl`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'HTTPS',
    `public_base` VARCHAR(255) NOT NULL DEFAULT '' COMMENT '公网直链前缀（可空）',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间'
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='对象存储配置（MinIO / S3 兼容）';

DROP TABLE IF EXISTS `zws_mqtt_config`;
CREATE TABLE `zws_mqtt_config`
(
    `id`           BIGINT       NOT NULL PRIMARY KEY COMMENT '固定为1',
    `enabled`      TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否启用',
    `broker`       VARCHAR(255) NOT NULL DEFAULT '' COMMENT 'tcp://host:1883 / ssl://host:8883',
    `username`     VARCHAR(128) NOT NULL DEFAULT '' COMMENT '用户名',
    `password`     VARCHAR(256) NOT NULL DEFAULT '' COMMENT '密码（敏感，不出参）',
    `topic_prefix` VARCHAR(128) NOT NULL DEFAULT 'zws/events' COMMENT 'Topic 前缀',
    `create_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间'
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='MQTT 配置';

-- ===========================================================================
-- G. 数据字典 —— 设备类型/通道类型/坐标系/厂商等可维护枚举
--    builtin=1 的类型/项可停用不可删；用户可自行扩展。
-- ===========================================================================

DROP TABLE IF EXISTS `zws_dict_type`;
CREATE TABLE `zws_dict_type`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `code`        VARCHAR(64) NOT NULL COMMENT '类型码 device_type/channel_type/coordinate_system/manufacturer',
    `name`        VARCHAR(128) NOT NULL DEFAULT '' COMMENT '显示名',
    `remark`      VARCHAR(255) DEFAULT NULL COMMENT '备注',
    `builtin`     TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '内置类型不可删',
    `sort`        INT         NOT NULL DEFAULT 0 COMMENT '排序',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_dict_type_code` (`code`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='数据字典类型';

DROP TABLE IF EXISTS `zws_dict_item`;
CREATE TABLE `zws_dict_item`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `type_code`   VARCHAR(64) NOT NULL COMMENT '关联 zws_dict_type.code',
    `value`       VARCHAR(64) NOT NULL COMMENT '存库值',
    `label`       VARCHAR(128) NOT NULL DEFAULT '' COMMENT '显示文本',
    `sort`        INT         NOT NULL DEFAULT 0 COMMENT '排序',
    `enabled`     TINYINT(1)  NOT NULL DEFAULT 1 COMMENT '是否启用',
    `builtin`     TINYINT(1)  NOT NULL DEFAULT 0 COMMENT '内置项可停用不可删',
    `remark`      VARCHAR(255) DEFAULT NULL COMMENT '备注',
    `create_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_dict_item` (`type_code`, `value`),
    KEY `idx_dict_item_type` (`type_code`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='数据字典项';

INSERT INTO `zws_dict_type` (`code`, `name`, `builtin`, `sort`, `create_time`, `update_time`) VALUES
('device_type',       '设备类型', 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type',      '通道类型', 1, 2, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('coordinate_system', '坐标系',   1, 3, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer',      '厂商',     1, 4, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

INSERT INTO `zws_dict_item` (`type_code`, `value`, `label`, `sort`, `enabled`, `builtin`, `create_time`, `update_time`) VALUES
('device_type', 'bullet',          '枪机',    1, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'dome',            '半球',    2, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'ptz',             '球机',    3, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'remote_ptz',      '遥控枪机', 4, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'remote_dome',     '遥控半球', 5, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'multi_panorama',  '多目全景', 6, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'multi_split',     '多目分割', 7, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'nvr',             'NVR',    8, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('device_type', 'other',           '其他',    99, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type', 'visible',        '可见光',  1, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type', 'thermal',        '热成像',  2, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type', 'infrared',       '红外',    3, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type', 'temperature',    '测温',    4, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('channel_type', 'other',          '其他',    99, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('coordinate_system', 'WGS84',     'WGS84',   1, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('coordinate_system', 'CGCS2000',  'CGCS2000', 2, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('coordinate_system', 'GCJ02',     'GCJ02',   3, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('coordinate_system', 'BD09',      'BD09',    4, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer', 'hikvision',      '海康',    1, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer', 'dahua',          '大华',    2, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer', 'uniview',        '宇视',    3, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer', 'huawei',         '华为',    4, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s')),
('manufacturer', 'other',          '其他',    99, 1, 1, DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'), DATE_FORMAT(NOW(), '%Y-%m-%d %H:%i:%s'));

-- ===========================================================================
-- E. 媒体与存储 —— 节点（ZMS/ZCS 通过 hook 自注册 upsert；页面只改名+看状态）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_media_server`;
CREATE TABLE `zws_media_server`
(
    `id`              BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `media_server_id` VARCHAR(64)  NOT NULL COMMENT 'ZMS 节点标识（自注册上报 mediaServerId）',
    `name`            VARCHAR(128) NOT NULL DEFAULT '' COMMENT '节点名称（可改名）',
    `ip`              VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '对外 IP',
    `hook_ip`         VARCHAR(64)  NOT NULL DEFAULT '' COMMENT 'hook 来源 IP',
    `secret`          VARCHAR(128) NOT NULL DEFAULT '' COMMENT 'API 密钥（敏感，不出参）',
    `http_port`       INT          NOT NULL DEFAULT 0 COMMENT 'HTTP/WebAPI 端口',
    `http_ssl_port`   INT          NOT NULL DEFAULT 0 COMMENT 'HTTPS 端口',
    `rtsp_port`       INT          NOT NULL DEFAULT 0 COMMENT 'RTSP 端口',
    `rtsp_ssl_port`   INT          NOT NULL DEFAULT 0 COMMENT 'RTSPS 端口',
    `rtmp_port`       INT          NOT NULL DEFAULT 0 COMMENT 'RTMP 端口',
    `rtmp_ssl_port`   INT          NOT NULL DEFAULT 0 COMMENT 'RTMPS 端口',
    `srt_port`        INT          NOT NULL DEFAULT 0 COMMENT 'SRT 端口',
    `webrtc_port_min` INT          NOT NULL DEFAULT 0 COMMENT 'WebRTC ICE 端口下界',
    `webrtc_port_max` INT          NOT NULL DEFAULT 0 COMMENT 'WebRTC ICE 端口上界',
    `enable_rtsp`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'RTSP 能力',
    `enable_rtmp`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'RTMP 能力',
    `enable_hls`      TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'HLS 能力',
    `enable_srt`      TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'SRT 能力',
    `enable_webrtc`   TINYINT(1)   NOT NULL DEFAULT 0 COMMENT 'WebRTC 能力',
    `version`         VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '服务版本',
    `online`          TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '心跳在线',
    `last_hb`         BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(ms)',
    `create_time`     VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`     VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_media_server_id` (`media_server_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='媒体节点（ZMS 自注册）';

DROP TABLE IF EXISTS `zws_storage_node`;
CREATE TABLE `zws_storage_node`
(
    `id`           BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `node_id`      VARCHAR(128) NOT NULL COMMENT '存储节点标识=<ip>_<server_id>（ZCS 上报的对外 IP + 自报 mediaServerId）',
    `name`         VARCHAR(128) NOT NULL DEFAULT '' COMMENT '节点名称（可改名）',
    `ip`           VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '对外 IP',
    `hook_ip`      VARCHAR(64)  NOT NULL DEFAULT '' COMMENT 'hook 来源 IP',
    `secret`       VARCHAR(128) NOT NULL DEFAULT '' COMMENT 'API 密钥（敏感，不出参）',
    `http_port`    INT          NOT NULL DEFAULT 0 COMMENT '控制/WebAPI 端口',
    `rtsp_port`    INT          NOT NULL DEFAULT 0 COMMENT 'RTSP 回放端口',
    `capacity_gb`  BIGINT       NOT NULL DEFAULT 0 COMMENT '总容量(GB)',
    `used_gb`      BIGINT       NOT NULL DEFAULT 0 COMMENT '已用(GB)',
    `slots`        INT          NOT NULL DEFAULT 0 COMMENT '槽位总数',
    `free_slots`   INT          NOT NULL DEFAULT 0 COMMENT '空闲槽位',
    `playback_app` VARCHAR(32)  NOT NULL DEFAULT 'playback' COMMENT 'RTSP 回放 app',
    `version`      VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '服务版本',
    `online`       TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '心跳在线',
    `last_hb`      BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(ms)',
    `create_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_storage_node_id` (`node_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='存储节点（ZCS 自注册）';

-- ===========================================================================
-- G. 电子地图配置 —— 单行（id=1）：默认中心点 + 缩放；center_lng/lat 为高德底图显示坐标(GCJ02)
-- ===========================================================================

DROP TABLE IF EXISTS `zws_map_config`;
CREATE TABLE `zws_map_config`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键（固定 1）',
    `center_lng`  DOUBLE      NULL COMMENT '默认中心经度（GCJ02，未配置为空）',
    `center_lat`  DOUBLE      NULL COMMENT '默认中心纬度（GCJ02，未配置为空）',
    `zoom`        INT         NOT NULL DEFAULT 12 COMMENT '默认缩放级别',
    `update_time` VARCHAR(50) NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='电子地图配置（默认中心点/缩放）';

-- ===========================================================================

-- ===========================================================================
-- E. 录制与云端录像 —— 录像计划(time range) / 录像记录(运行态) / 云端录像片段，三层解耦
--   计划=配置（何时录/保留/格式）；记录=每通道运行态（应录 vs 实录）；片段=封口数据（format 无关，以 locator 为身份）
-- ===========================================================================

DROP TABLE IF EXISTS `zws_record_plan`;
CREATE TABLE `zws_record_plan`
(
    `id`              BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`       BIGINT       NOT NULL COMMENT '设备 ID（一台设备一条计划）',
    `device_internal` VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备内码（快照）',
    `device_gb_code`  VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备国标编码（快照）',
    `mode`            TINYINT      NOT NULL DEFAULT 0 COMMENT '0 连续录制 / 1 按时段',
    `time_zone`       VARCHAR(64)  NOT NULL DEFAULT 'Asia/Shanghai' COMMENT '时段判定的时区',
    `retention_days`  INT          NOT NULL DEFAULT 0 COMMENT '保留天数，0=用全局默认（重点通道可独立）',
    `record_format`   TINYINT      NOT NULL DEFAULT 1 COMMENT '录制格式 1 PS / 2 MP4 / 3 fMP4',
    `enabled`         TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '1 计划启用 / 0 停止',
    `remark`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '备注',
    `create_time`     VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`     VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_device_id` (`device_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='录像计划（配置层：何时录/保留/格式）';

DROP TABLE IF EXISTS `zws_record_schedule`;
CREATE TABLE `zws_record_schedule`
(
    `id`           BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `plan_id`      BIGINT       NOT NULL COMMENT '录像计划 ID',
    `days_of_week` VARCHAR(20)  NOT NULL DEFAULT '' COMMENT '生效周几，CSV 0=周日..6=周六；空=每天',
    `start_min`    INT          NOT NULL DEFAULT 0 COMMENT '起始分钟 0..1439',
    `end_min`      INT          NOT NULL DEFAULT 1440 COMMENT '结束分钟 1..1440（1440=次日00:00）',
    `enabled`      TINYINT(1)   NOT NULL DEFAULT 1 COMMENT '规则开关',
    `create_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`  VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    KEY `idx_plan_id` (`plan_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='录像时段规则（计划子表，多规则取并集）';

DROP TABLE IF EXISTS `zws_record_plan_channel`;
CREATE TABLE `zws_record_plan_channel`
(
    `id`               BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `plan_id`          BIGINT       NOT NULL COMMENT '录像计划 ID',
    `device_id`        BIGINT       NOT NULL COMMENT '设备 ID',
    `channel_id`       BIGINT       NOT NULL COMMENT '通道 ID',
    `channel_internal` VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '通道内码',
    `channel_key`      VARCHAR(160) NOT NULL COMMENT '设备内码_通道内码（= ZCS channel）',
    `active_state`     TINYINT      NOT NULL DEFAULT 0 COMMENT '计划应录 0 不应录 / 1 应录（调度器按时段算）',
    `rec_state`        TINYINT      NOT NULL DEFAULT 0 COMMENT '实际录制 0 未录制 / 1 录制中 / 2 异常（看护器回写）',
    `storage_node_id`  VARCHAR(128) NOT NULL DEFAULT '' COMMENT '承载该通道录制的存储节点标识（<ip>_<server_id>）',
    `last_start_ms`    BIGINT       NOT NULL DEFAULT 0 COMMENT '最近一次下发起录的时间(ms)',
    `create_time`      VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`      VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_channel_key` (`channel_key`),
    KEY `idx_plan_id` (`plan_id`),
    KEY `idx_device_id` (`device_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='录像记录（运行态：每通道应录/实录状态）';

DROP TABLE IF EXISTS `zws_cloud_record`;
CREATE TABLE `zws_cloud_record`
(
    `id`               BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `device_id`        BIGINT       NOT NULL DEFAULT 0 COMMENT '设备 ID（由 channel_key 回填）',
    `channel_id`       BIGINT       NOT NULL DEFAULT 0 COMMENT '通道 ID（由 channel_key 回填）',
    `device_internal`  VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '设备内码',
    `channel_internal` VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '通道内码',
    `channel_key`      VARCHAR(160) NOT NULL COMMENT '设备内码_通道内码（ZCS channel）',
    `format`           TINYINT      NOT NULL DEFAULT 1 COMMENT '1 PS / 2 MP4 / 3 fMP4',
    `locator`          VARCHAR(512) NOT NULL DEFAULT '' COMMENT '存储定位：PS=slot:<id>，MP4/fMP4=对象路径（片段唯一身份）',
    `slot_id`          BIGINT       NOT NULL DEFAULT 0 COMMENT 'ZCS 槽位号（PS 专用，非 PS 为 0）',
    `period_key`       VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '归属日 YYYY-MM-DD（本地时区，目录/按天聚合）',
    `start_ms`         BIGINT       NOT NULL DEFAULT 0 COMMENT '段起(ms, UTC)',
    `end_ms`           BIGINT       NOT NULL DEFAULT 0 COMMENT '段止(ms, UTC)',
    `duration_ms`      BIGINT       NOT NULL DEFAULT 0 COMMENT '时长(ms)',
    `size_bytes`       BIGINT       NOT NULL DEFAULT 0 COMMENT '文件字节数',
    `storage_node_id`  VARCHAR(128) NOT NULL DEFAULT '' COMMENT '所属存储节点标识（<ip>_<server_id>）',
    `status`           TINYINT      NOT NULL DEFAULT 2 COMMENT '1 录制中 / 2 正常 / 3 残片',
    `create_time`      VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_node_channel_locator` (`storage_node_id`, `channel_key`, `locator`),
    KEY `idx_channel_time` (`channel_id`, `start_ms`),
    KEY `idx_channel_period` (`channel_id`, `period_key`),
    KEY `idx_start_ms` (`start_ms`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='云端录像片段（格式无关，locator 为身份）';

-- ===========================================================================
-- H. 插件与代理接入（Agent / Plugin）—— 受 plugaccess 编译开关门控
--    插件随 agent 本地目录提供；不再支持网页上传安装包。
-- ===========================================================================
DROP TABLE IF EXISTS `zws_agent`;
CREATE TABLE `zws_agent`
(
    `id`          BIGINT      NOT NULL AUTO_INCREMENT COMMENT '主键',
    `agent_id`    VARCHAR(128) NOT NULL COMMENT 'agent 自报标识（缺省主机名）',
    `hostname`    VARCHAR(64)  NOT NULL DEFAULT '' COMMENT '主机名',
    `ip`          VARCHAR(64)  NOT NULL DEFAULT '' COMMENT 'IP',
    `version`     VARCHAR(32)  NOT NULL DEFAULT '' COMMENT 'agent 版本',
    `endpoint`    VARCHAR(255) NOT NULL DEFAULT '' COMMENT '平台可达的 agent 地址（插件反代基址 <endpoint>/plugins/<id>）',
    `status`      VARCHAR(16)  NOT NULL DEFAULT 'offline' COMMENT 'online/offline',
    `token`       VARCHAR(128) NOT NULL DEFAULT '' COMMENT '该 agent 独占的接入口令（空=未签发，首连时下发）',
    `revoked`     TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '是否已吊销：1=拒绝上报与再接入',
    `last_seen`   BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(unix ms)',
    `create_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time` VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_agent_id` (`agent_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='代理宿主（agent）';

-- 存量库升级（agent 独占口令 + 可吊销）：
--   ALTER TABLE `zws_agent`
--     ADD COLUMN `token`   VARCHAR(128) NOT NULL DEFAULT '' COMMENT '该 agent 独占的接入口令（空=未签发，首连时下发）' AFTER `status`,
--     ADD COLUMN `revoked` TINYINT(1)   NOT NULL DEFAULT 0  COMMENT '是否已吊销：1=拒绝上报与再接入' AFTER `token`;

DROP TABLE IF EXISTS `zws_plugin`;
CREATE TABLE `zws_plugin`
(
    `id`                BIGINT       NOT NULL AUTO_INCREMENT COMMENT '主键',
    `instance_id`       VARCHAR(32)  NOT NULL COMMENT '实例ID（=<agent_id>-<plugin_id>，约定最长32，超长截断）',
    `agent_id`          VARCHAR(128) NOT NULL DEFAULT '' COMMENT '所属 agent',
    `plugin_id`         VARCHAR(128) NOT NULL DEFAULT '' COMMENT '插件标识',
    `name`              VARCHAR(128) NOT NULL DEFAULT '' COMMENT '插件名称',
    `vendor`            VARCHAR(128) NOT NULL DEFAULT '' COMMENT '厂商',
    `version`           VARCHAR(32)  NOT NULL DEFAULT '' COMMENT '版本',
    `protocols`         TEXT COMMENT '协议列表 JSON',
    `capabilities`      TEXT COMMENT '能力列表 JSON（login/…/arm/disarm/config/audio）',
    `stream_transports` TEXT COMMENT '取流方式 JSON（rtsp_url/rtp_push/rtmp_push）',
    `event_types`       TEXT COMMENT '事件类型列表 JSON',
    `config_schema`     TEXT COMMENT '配置表单 JSON Schema（敏感值服务端脱敏）',
    `enabled`           TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '平台期望启用',
    `desired_state`     VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '期望运行态 kept/stopped',
    `actual_state`      VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '实际运行态 stopped/running/error/unknown（agent 离线或本次未上报置 unknown）',
    `source`            VARCHAR(16)  NOT NULL DEFAULT '' COMMENT '来源(local)',
    `last_error`        VARCHAR(500) DEFAULT NULL COMMENT '最近错误',
    `endpoint`          VARCHAR(255) NOT NULL DEFAULT '' COMMENT '运行期可调用基址（agent.endpoint+/plugins/<plugin_id>），仅 running 有效',
    `online`            TINYINT(1)   NOT NULL DEFAULT 0 COMMENT '可调用',
    `last_seen`         BIGINT       NOT NULL DEFAULT 0 COMMENT '最近心跳(unix ms)',
    `create_time`       VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '创建时间',
    `update_time`       VARCHAR(50)  NOT NULL DEFAULT '' COMMENT '更新时间',
    PRIMARY KEY (`id`),
    UNIQUE KEY `uk_plugin_instance` (`instance_id`),
    UNIQUE KEY `uk_plugin_agent_plugin` (`agent_id`, `plugin_id`),
    KEY `idx_plugin_agent` (`agent_id`)
) ENGINE = InnoDB
  DEFAULT CHARSET = utf8mb4 COMMENT ='插件实例（manifest + 运行态合一）';
