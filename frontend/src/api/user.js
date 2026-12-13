import request from '@/utils/request'

// 用户列表（page/count/query/roleId/status）
export function listUsers(params) {
  return request.get('/users', { params })
}

// 新建用户
export function createUser(data) {
  return request.post('/users', data)
}

// 编辑用户（昵称 / 角色 / 启用）
export function updateUser(id, data) {
  return request.put(`/users/${id}`, data)
}

// 重置密码
export function resetUserPassword(id, password) {
  return request.put(`/users/${id}/password`, { password })
}

// 删除用户
export function deleteUser(id) {
  return request.delete(`/users/${id}`)
}
