import axios from 'axios'
import { Message } from 'element-ui'
import store from '@/store'
import router from '@/router'

const request = axios.create({
  baseURL: '/api/v1',
  timeout: 10000
})

// 请求拦截：附带 token
request.interceptors.request.use((config) => {
  const token = store.state.token
  if (token) {
    config.headers.Authorization = `Bearer ${token}`
  }
  return config
})

// 响应拦截：统一拆包与错误处理
request.interceptors.response.use(
  (resp) => {
    const body = resp.data
    if (body && body.code === 0) {
      return body.data
    }
    const msg = (body && body.msg) || '请求失败'
    Message.error(msg)
    return Promise.reject(new Error(msg))
  },
  (error) => {
    const status = error.response && error.response.status
    if (status === 401) {
      store.commit('clearAuth')
      if (router.currentRoute.path !== '/login') {
        router.replace('/login')
      }
    }
    const body = error.response && error.response.data
    Message.error((body && body.msg) || '网络异常，请稍后再试')
    return Promise.reject(error)
  }
)

export default request
