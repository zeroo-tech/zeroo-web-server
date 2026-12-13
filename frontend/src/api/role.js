import request from '@/utils/request'

// 角色列表（含菜单码与用户数）
export function listRoles() {
  return request.get('/roles')
}

// 可勾选的一级菜单定义
export function listRoleMenus() {
  return request.get('/roles/menus')
}

// 新建角色（body: {name, codes})
export function createRole(data) {
  return request.post('/roles', data)
}

// 编辑角色（body: {name, codes})
export function updateRole(id, data) {
  return request.put(`/roles/${id}`, data)
}

// 删除角色
export function deleteRole(id) {
  return request.delete(`/roles/${id}`)
}
