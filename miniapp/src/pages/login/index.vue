<template>
  <view class="login">
    <view class="login__title">客户全生命周期管理系统</view>
    <view class="login__subtitle">微信小程序端</view>

    <!-- 常规微信登录（openid 已绑定的老客户走这条直接登入） -->
    <button
      v-if="!needPhone"
      class="login__btn"
      :loading="loading"
      :disabled="loading"
      @tap="handleLogin"
    >
      微信登录
    </button>

    <!-- 登录返回 2001（openid 未绑定）：切换为手机号授权按钮完成绑定 -->
    <button
      v-else
      class="login__btn"
      :loading="loading"
      :disabled="loading"
      open-type="getPhoneNumber"
      @getphonenumber="handleGetPhone"
    >
      授权手机号完成绑定
    </button>

    <view v-if="msg" class="login__msg">{{ msg }}</view>
  </view>
</template>

<script lang="ts">
import { ref } from 'vue'
import Taro from '@tarojs/taro'
import { request, setToken, API_BASE } from '../../utils/request'
import type { ApiBody } from '../../utils/request'
import './index.scss'

// 登录响应体（POST /api/client/login，六分支契约）：
// code 200 → token/contactId/customerId；2001 → 引导手机号授权；
// 2002 手机号未登记；2003 手机号已绑其他微信；500 微信侧/内部故障（固定文案）。
interface LoginBody extends ApiBody {
  token?: string
  contactId?: number
  customerId?: number
}

// 手机号授权按钮回执（open-type="getPhoneNumber"）：
// 同意时 errMsg 为 getPhoneNumber:ok 且带 code（即 phoneCode）。
interface PhoneAuthEvent {
  detail: {
    errMsg?: string
    code?: string
  }
}

export default {
  setup () {
    const loading = ref(false)
    // 登录返回 2001 后置真：展示手机号授权按钮
    const needPhone = ref(false)
    // 页面级提示信息（如「请授权手机号完成绑定」、API base 未配置预警）
    const msg = ref(API_BASE ? '' : '未配置服务端地址（TARO_APP_API_BASE），请检查构建环境变量')

    // wx.login 取登录 code：失败或空 code 返回空串
    //（jscode2session 的 code 单次有效，重发请求需换新 code）
    async function wxLoginCode (): Promise<string> {
      try {
        const { code } = await Taro.login()
        return code || ''
      } catch (err) {
        console.error('Taro.login 失败', err)
        return ''
      }
    }

    // 登录六分支的统一收口（首登与带 phoneCode 重发共用）：
    // 200 存 token 跳首页；2001 引导授权；其余 toast 后端 msg 并停留登录页。
    function applyLoginResult (body: LoginBody): void {
      if (body.code === 200 && body.token) {
        setToken(body.token)
        Taro.showToast({ title: '登录成功', icon: 'success' })
        Taro.reLaunch({ url: '/pages/projects/index' })
        return
      }
      if (body.code === 2001) {
        needPhone.value = true
        msg.value = body.msg || '请授权手机号完成绑定'
        return
      }
      // 2002 未登记 / 2003 已绑其他微信 / 500 微信侧或内部故障：
      // 后端文案即接口契约，直接透传展示
      Taro.showToast({ title: body.msg || `登录失败（code ${body.code}）`, icon: 'none' })
    }

    // 发登录请求（raw：六分支业务码由本页收口，request 只管网络失败与 401）
    async function postLogin (data: Record<string, unknown>): Promise<void> {
      try {
        const body = await request<LoginBody>({
          url: '/api/client/login',
          method: 'POST',
          data,
          raw: true
        })
        applyLoginResult(body)
      } catch {
        // 网络失败等已由 request 统一 toast，这里只复位按钮状态
      }
    }

    async function handleLogin (): Promise<void> {
      if (loading.value) return
      if (!API_BASE) {
        Taro.showToast({ title: '未配置服务端地址', icon: 'none' })
        return
      }
      loading.value = true
      msg.value = ''
      try {
        const code = await wxLoginCode()
        if (!code) {
          // 无真实微信凭据（如开发者工具）时走到的错误路径
          Taro.showToast({ title: '微信登录失败，请稍后重试', icon: 'none' })
          return
        }
        await postLogin({ code })
      } finally {
        loading.value = false
      }
    }

    async function handleGetPhone (e: PhoneAuthEvent): Promise<void> {
      if (loading.value) return
      const detail = (e && e.detail) || {}
      // 用户拒绝授权（errMsg 非 ok）或未取到 code：toast 引导后停留本页
      if (detail.errMsg !== 'getPhoneNumber:ok' || !detail.code) {
        Taro.showToast({ title: '需要授权手机号才能完成登录', icon: 'none' })
        return
      }
      loading.value = true
      try {
        // code 单次有效：重发请求前换新的微信登录 code
        const code = await wxLoginCode()
        if (!code) {
          Taro.showToast({ title: '微信登录失败，请稍后重试', icon: 'none' })
          return
        }
        await postLogin({ code, phoneCode: detail.code })
      } finally {
        loading.value = false
      }
    }

    return {
      loading,
      needPhone,
      msg,
      handleLogin,
      handleGetPhone
    }
  }
}
</script>
