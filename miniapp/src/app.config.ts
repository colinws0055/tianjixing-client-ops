export default defineAppConfig({
  pages: [
    // projects 为登录后首页（计划裁决）；未登录访问时由 request 封装
    // 的 401 拦截清 token 跳登录页
    'pages/projects/index',
    'pages/login/index',
    'pages/project-detail/index',
    'pages/costs/index',
    'pages/tickets/index',
    'pages/ticket-detail/index'
  ],
  window: {
    backgroundTextStyle: 'light',
    navigationBarBackgroundColor: '#fff',
    navigationBarTitleText: '客户全生命周期',
    navigationBarTextStyle: 'black'
  }
})
