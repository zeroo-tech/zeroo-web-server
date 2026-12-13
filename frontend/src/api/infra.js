import request from '@/utils/request'

// 读取 MySQL / Redis 配置与运行时状态（密码不回填）
export function getDatabaseOverview() {
  return request.get('/infra/database')
}

// 保存 MySQL 配置（写回 config.yaml，密码留空=不修改，重启生效）
export function saveMySQLConfig(data) {
  return request.put('/infra/mysql', data)
}

// 保存 Redis 配置（写回 config.yaml，密码留空=不修改，重启生效）
export function saveRedisConfig(data) {
  return request.put('/infra/redis', data)
}

// 读取对象存储配置
export function getObjectStoreConfig() {
  return request.get('/infra/object-store')
}

// 保存对象存储配置（SecretKey 留空=不修改）
export function saveObjectStoreConfig(data) {
  return request.put('/infra/object-store', data)
}

// 对象存储连通性检查（对已保存配置做 TCP 端口探测）
export function checkObjectStore() {
  return request.post('/infra/object-store/check')
}

// 读取 MQTT 配置
export function getMQTTConfig() {
  return request.get('/infra/mqtt')
}

// 保存 MQTT 配置（密码留空=不修改）
export function saveMQTTConfig(data) {
  return request.put('/infra/mqtt', data)
}

// MQTT 连通性检查（对已保存配置做 TCP 端口探测）
export function checkMQTT() {
  return request.post('/infra/mqtt/check')
}
