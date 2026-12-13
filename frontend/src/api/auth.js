import request from '@/utils/request'

export function login(data) {
  return request.post('/auth/login', data)
}

export function profile() {
  return request.get('/auth/profile')
}
