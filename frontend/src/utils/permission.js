/**
 * 菜单权限过滤（RBAC 菜单可见性）。
 * menus: primaryMenus 结构；perms: 用户拥有的权限 id 数组。
 * - perms 为 null/undefined（未接入权限，或旧登录态）→ 放行全部；
 * - perms 为空数组 → 无任何菜单权限（不放行）。
 */
export function filterMenusByPerm(menus, perms) {
  if (perms === null || perms === undefined) return menus
  if (!Array.isArray(perms)) return menus
  return menus.filter((m) => perms.includes(m.id))
}
