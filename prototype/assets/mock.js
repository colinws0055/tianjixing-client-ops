/* ============================================================
   客户全生命周期系统 · 高保真原型 · Mock 数据层
   说明：
   - 数据种子存于 localStorage（key: clientops_db_v1），跨页面共享，
     小程序/收集页的操作会实时反映到后台页面（同一浏览器）。
   - DB.seed() 重新灌入；入口页提供「重置演示数据」。
   - 演示基准日：2026-11-12（周四）
   ============================================================ */

const DB_KEY = 'clientops_db_v1';
const TODAY = '2026-11-12';

const ROLES = {
  admin:  { id: 'admin',  name: '超级管理员', desc: '全部功能 + 系统设置' },
  sales:  { id: 'sales',  name: '销售',       desc: '线索/客户/合同、来源统计' },
  pm:     { id: 'pm',     name: '项目经理',   desc: '项目/清单/云资源/外发链接' },
  support:{ id: 'support',name: '售后支持',   desc: '工单处理，客户/项目只读' },
};

/* ---------------- 种子数据 ---------------- */

function seedData() {
  return {
    session: { role: 'admin' },

    leads: [
      { id: 'L1', company: '杭州锦绣餐饮集团有限公司', contact: '周建国', phone: '13857102233',
        source: '老客户转介绍', level: 'A', status: 'follow', owner: '王雪',
        createdAt: '2026-10-28', lastFollowAt: '2026-11-10',
        notes: [
          { date: '2026-11-10', by: '王雪', content: '第二次电话，确认预算区间 15–20 万，倾向「官网改版 + 点单小程序」打包。下周约上门谈方案。' },
          { date: '2026-10-28', by: '王雪', content: '老客户茶里网络介绍来询，初步沟通：官网老化、想要堂食扫码点单。' },
        ] },
      { id: 'L2', company: '绍兴明辉纺织有限公司', contact: '金志强', phone: '13958587766',
        source: '百度搜索', level: 'B', status: 'converted', owner: '王雪',
        createdAt: '2026-09-15', lastFollowAt: '2026-10-09', convertedCustomerId: 'C5',
        notes: [
          { date: '2026-10-09', by: '王雪', content: '合同已签，转为客户。项目：外贸展示站。' },
          { date: '2026-09-22', by: '王雪', content: '报价单已发，等待外贸部确认。' },
        ] },
      { id: 'L3', company: '苏州河马教育科技有限公司', contact: '刘芸', phone: '13616229977',
        source: '抖音私信', level: 'B', status: 'converted', owner: '李达',
        createdAt: '2026-08-30', lastFollowAt: '2026-09-26', convertedCustomerId: 'C4',
        notes: [{ date: '2026-09-26', by: '李达', content: '签约：教务管理小程序，含一年维护。' }] },
      { id: 'L4', company: '杭州临安竹韵民宿', contact: '郑雅琴', phone: '15867103322',
        source: '朋友介绍', level: 'C', status: 'follow', owner: '李达',
        createdAt: '2026-11-05', lastFollowAt: '2026-11-08',
        notes: [{ date: '2026-11-08', by: '李达', content: '微信沟通中，只想做预约小程序，预算偏低，观望。' }] },
      { id: 'L5', company: '杭州锦绣餐饮管理有限公司', contact: '周建国', phone: '13857102233',
        source: '官网留言', level: 'B', status: 'follow', owner: '王雪',
        createdAt: '2026-11-01', lastFollowAt: '2026-11-01',
        notes: [{ date: '2026-11-01', by: '王雪', content: '留言咨询小程序。⚠ 与 L1 疑似同主体（公司名近似 + 手机号一致），待确认合并。' }] },
      { id: 'L6', company: '宁波蓝湾物流有限公司', contact: '陈敏', phone: '13857216688',
        source: '行业展会', level: 'A', status: 'converted', owner: '李达',
        createdAt: '2026-03-02', lastFollowAt: '2026-03-12', convertedCustomerId: 'C1',
        notes: [{ date: '2026-03-12', by: '李达', content: '签约 TMS 查件小程序 + 云资源托管。' }] },
      { id: 'L7', company: '嘉兴恒通商贸有限公司', contact: '孙浩', phone: '13732335544',
        source: '百度搜索', level: 'C', status: 'merged', owner: '王雪',
        createdAt: '2026-09-02', lastFollowAt: '2026-09-05', mergedInto: 'L2',
        notes: [{ date: '2026-09-05', by: '王雪', content: '查重命中：与明辉纺织同手机号（客户一人多公司），合并至 L2。' }] },
      { id: 'L8', company: '杭州茶里网络科技有限公司', contact: '吴倩', phone: '13588112244',
        source: '老客户转介绍', level: 'A', status: 'converted', owner: '王雪',
        createdAt: '2026-01-10', lastFollowAt: '2026-01-20', convertedCustomerId: 'C3',
        notes: [{ date: '2026-01-20', by: '王雪', content: '续约客户，OSS 电商图床托管 + 运维。' }] },
    ],

    customers: [
      { id: 'C1', name: '宁波蓝湾物流有限公司', industry: '物流货运', level: '重点客户', owner: '李达',
        createdAt: '2026-03-12', status: '维护期',
        contacts: [
          { name: '陈敏', phone: '13857216688', role: '信息部经理', bound: true, boundAt: '2026-03-20' },
          { name: '张卫东', phone: '13905748899', role: '副总', bound: false, boundAt: null },
        ],
        timeline: [
          { date: '2026-11-02', content: '工单 #T1024「司机端小程序定位偏移」已关闭', tone: 'green' },
          { date: '2026-09-18', content: '云资源例行巡检，OSS 用量 61%', tone: 'blue' },
          { date: '2026-06-30', content: '年费续缴提醒已认领并跟进完成', tone: 'blue' },
          { date: '2026-03-20', content: '联系人陈敏经小程序授权绑定', tone: 'green' },
          { date: '2026-03-12', content: '线索转化建户，签约 TMS 查件小程序', tone: 'blue' },
        ] },
      { id: 'C3', name: '杭州茶里网络科技有限公司', industry: '电商零售', level: '重点客户', owner: '王雪',
        createdAt: '2026-01-20', status: '维护期',
        contacts: [
          { name: '吴倩', phone: '13588112244', role: '运营负责人', bound: true, boundAt: '2026-01-26' },
        ],
        timeline: [
          { date: '2026-10-11', content: 'OSS 用量超 80% 阈值提醒，扩容方案已发送', tone: 'red' },
          { date: '2026-01-26', content: '联系人吴倩经小程序授权绑定', tone: 'green' },
          { date: '2026-01-20', content: '老客户续约，OSS 图床托管', tone: 'blue' },
        ] },
      { id: 'C4', name: '苏州河马教育科技有限公司', industry: '教育培训', level: '普通客户', owner: '李达',
        createdAt: '2026-09-26', status: '进行中',
        contacts: [
          { name: '刘芸', phone: '13616229977', role: '行政主管', bound: false, boundAt: null },
        ],
        timeline: [
          { date: '2026-11-08', content: '小程序进入验收测试阶段', tone: 'blue' },
          { date: '2026-09-26', content: '线索转化建户，签约教务管理小程序', tone: 'blue' },
        ] },
      { id: 'C5', name: '绍兴明辉纺织有限公司', industry: '纺织外贸', level: '普通客户', owner: '王雪',
        createdAt: '2026-10-09', status: '进行中',
        contacts: [
          { name: '金志强', phone: '13958587766', role: '外贸部经理', bound: false, boundAt: null },
        ],
        timeline: [
          { date: '2026-11-06', content: '外发收集链接已创建（凭码 H7K2M9PX）', tone: 'blue' },
          { date: '2026-10-09', content: '线索转化建户，签约外贸展示站', tone: 'blue' },
        ] },
      { id: 'C6', name: '杭州锦绣餐饮集团有限公司', industry: '餐饮连锁', level: '重点客户', owner: '王雪',
        createdAt: '2026-11-11', status: '进行中',
        contacts: [
          { name: '周建国', phone: '13857102233', role: '信息中心主任', bound: true, boundAt: '2026-11-12' },
        ],
        timeline: [
          { date: '2026-11-12', content: '联系人周建国经小程序授权绑定', tone: 'green' },
          { date: '2026-11-11', content: '线索 L1 转化建户，签约「官网改版 + 点单小程序」', tone: 'blue' },
        ] },
    ],

    contracts: [
      { id: 'CT1', customerId: 'C1', no: 'HT-2026-0312', name: 'TMS 查件小程序开发合同', amount: 168000,
        signDate: '2026-03-12', serviceStart: '2026-03-15', serviceEnd: '2027-03-14',
        annualFee: 12000, annualFeeDue: '2026-12-10', status: '履行中' },
      { id: 'CT2', customerId: 'C3', no: 'HT-2026-0120', name: 'OSS 图床托管与运维服务', amount: 36000,
        signDate: '2026-01-20', serviceStart: '2026-01-20', serviceEnd: '2027-01-19',
        annualFee: 36000, annualFeeDue: '2027-01-20', status: '履行中' },
      { id: 'CT3', customerId: 'C4', no: 'HT-2026-0926', name: '教务管理小程序开发合同', amount: 98000,
        signDate: '2026-09-26', serviceStart: '2026-09-28', serviceEnd: '2027-09-27',
        annualFee: 8000, annualFeeDue: '2027-09-28', status: '履行中' },
      { id: 'CT4', customerId: 'C5', no: 'HT-2026-1009', name: '外贸展示站建设合同', amount: 42000,
        signDate: '2026-10-09', serviceStart: '2026-10-12', serviceEnd: '2027-10-11',
        annualFee: 6000, annualFeeDue: '2027-10-12', status: '履行中' },
      { id: 'CT5', customerId: 'C6', no: 'HT-2026-1111', name: '官网改版 + 点单小程序合同', amount: 186000,
        signDate: '2026-11-11', serviceStart: '2026-11-16', serviceEnd: '2027-11-15',
        annualFee: 15000, annualFeeDue: '2027-11-16', status: '履行中' },
    ],

    projects: [
      { id: 'P1', customerId: 'C1', contractId: 'CT1', name: '蓝湾 TMS 查件小程序', shapes: ['miniapp'],
        status: '维护期', owner: '李达', startDate: '2026-03-15', deliveryDate: '2026-06-20',
        desc: '司机/客户扫码查件，已交付进入维护期。',
        repos: [{ name: 'lanwan-tms-miniapp', url: 'https://gitee.com/tianjixing/lanwan-tms-miniapp.git', branch: 'release', note: '交付分支' }],
        checklist: [],
        collectLinks: [] },
      { id: 'P2', customerId: 'C3', contractId: 'CT2', name: '茶里 OSS 图床托管', shapes: ['cloud'],
        status: '维护期', owner: '李达', startDate: '2026-01-20', deliveryDate: '2026-01-25',
        desc: '电商商品图床，OSS + CDN。',
        repos: [],
        checklist: [
          { id: 'CK1', name: '阿里云主账号归属确认', status: '已确认', files: [{ name: '账号归属确认函.pdf', channel: '内部代录', by: '李达', date: '2026-01-21' }] },
          { id: 'CK2', name: 'RAM 只读子账号 AK/SK', status: '已确认', files: [{ name: 'AK交接记录.pdf', channel: '内部代录', by: '李达', date: '2026-01-21' }] },
        ],
        collectLinks: [] },
      { id: 'P3', customerId: 'C4', contractId: 'CT3', name: '河马教务管理小程序', shapes: ['miniapp'],
        status: '进行中', owner: '李达', startDate: '2026-09-28', deliveryDate: null,
        desc: '排课 / 学员 / 家端通知。',
        repos: [{ name: 'hema-edu-miniapp', url: 'https://gitee.com/tianjixing/hema-edu-miniapp.git', branch: 'develop', note: '' }],
        checklist: [
          { id: 'CK3', name: '域名 + ICP 备案', status: '已收集', files: [{ name: '备案截图.png', channel: '小程序', by: '刘芸', date: '2026-10-15' }] },
          { id: 'CK4', name: '小程序账号（AppID/管理员）', status: '已收集', files: [{ name: '小程序账号信息.docx', channel: '小程序', by: '刘芸', date: '2026-10-18' }] },
          { id: 'CK5', name: '小程序备案', status: '已确认', files: [{ name: '备案通过通知.png', channel: '小程序', by: '刘芸', date: '2026-10-22' }] },
          { id: 'CK6', name: '类目前置许可（教育类目承诺函）', status: '未收集', files: [] },
          { id: 'CK7', name: '企业认证材料', status: '已确认', files: [{ name: '营业执照+开户许可.pdf', channel: '小程序', by: '刘芸', date: '2026-10-12' }] },
        ],
        collectLinks: [] },
      { id: 'P4', customerId: 'C5', contractId: 'CT4', name: '明辉外贸展示站', shapes: ['web'],
        status: '进行中', owner: '王雪', startDate: '2026-10-12', deliveryDate: null,
        desc: '英文外贸展示站，含产品目录下载。',
        repos: [{ name: 'minghui-trade-site', url: 'https://gitee.com/tianjixing/minghui-trade-site.git', branch: 'main', note: '' }],
        checklist: [
          { id: 'CK8',  name: '域名（及实名信息）', status: '已确认', files: [{ name: '域名实名信息.xlsx', channel: '内部代录', by: '王雪', date: '2026-10-13' }] },
          { id: 'CK9',  name: 'ICP 备案（主体+网站）', status: '已收集', files: [{ name: '备案初审截图.png', channel: '外发链接', by: '金志强', date: '2026-11-08' }] },
          { id: 'CK10', name: '服务器/云资源归属', status: '已确认', files: [{ name: '资源归属说明.docx', channel: '内部代录', by: '王雪', date: '2026-10-14' }] },
          { id: 'CK11', name: 'SSL 证书', status: '未收集', files: [] },
          { id: 'CK12', name: '网站负责人（实名手机/邮箱）', status: '未收集', files: [] },
        ],
        collectLinks: [
          { id: 'CL1', code: 'H7K2M9PX', expiresAt: '2026-11-20', status: 'active', createdAt: '2026-11-06', createdNote: '首轮资料收集' },
        ] },
      { id: 'P5', customerId: 'C6', contractId: 'CT5', name: '锦绣官网改版 + 点单小程序', shapes: ['web', 'miniapp'],
        status: '进行中', owner: '王雪', startDate: '2026-11-16', deliveryDate: null,
        desc: '官网改版 + 堂食扫码点单小程序，一期连 8 家门店。',
        repos: [],
        checklist: [
          { id: 'CK13', name: '域名（及实名信息）', status: '未收集', files: [] },
          { id: 'CK14', name: 'ICP 备案（主体+网站）', status: '未收集', files: [] },
          { id: 'CK15', name: '服务器/云资源归属', status: '已收集', files: [{ name: '现有服务器清单.xlsx', channel: '小程序', by: '周建国', date: '2026-11-12' }] },
          { id: 'CK16', name: 'SSL 证书', status: '未收集', files: [] },
          { id: 'CK17', name: '网站负责人（实名手机/邮箱）', status: '未收集', files: [] },
          { id: 'CK18', name: '小程序账号（AppID/管理员）', status: '已收集', files: [{ name: '小程序账号信息.docx', channel: '小程序', by: '周建国', date: '2026-11-12' }] },
          { id: 'CK19', name: '小程序备案', status: '未收集', files: [] },
          { id: 'CK20', name: '企业认证材料', status: '未收集', files: [] },
        ],
        collectLinks: [] },
    ],

    cloudAccounts: [
      { id: 'A1', customerId: 'C1', name: '蓝湾物流-只读监控', akMasked: 'LTAI5tJg****k9Qe',
        purpose: '资源与费用监控', status: '正常', createdAt: '2026-03-13', lastSyncAt: '2026-11-12 02:00', expireAt: '2027-03-13' },
      { id: 'A2', customerId: 'C3', name: '茶里网络-只读监控', akMasked: 'LTAI5tPx****3Wzm',
        purpose: '资源与费用监控', status: '即将到期', createdAt: '2025-11-16', lastSyncAt: '2026-11-12 02:00', expireAt: '2026-11-16' },
    ],

    cloudResources: [
      { id: 'R1', accountId: 'A1', customerId: 'C1', type: 'ECS', name: '蓝湾-生产服务器', instanceId: 'i-bp1a2c3d4e5f6g001', region: '华东1·杭州',
        expireAt: '2026-11-19', spec: '2C4G · 按量付费转包年', costMonthly: 268, saleMonthly: 398,
        consoleUrl: 'https://ecs.console.aliyun.com/#/instance/i-bp1a2c3d4e5f6g001', usage: null },
      { id: 'R2', accountId: 'A1', customerId: 'C1', type: '域名', name: 'lanwan-logistics.cn', instanceId: 'S1db88****77hf',
        region: '—', expireAt: '2027-05-30', spec: '.cn · 实名蓝湾物流', costMonthly: 55, saleMonthly: 100,
        consoleUrl: 'https://dc.console.aliyun.com/next/index#/domain-list/all', usage: null },
      { id: 'R3', accountId: 'A1', customerId: 'C1', type: 'SSL证书', name: 'www.lanwan-logistics.cn', instanceId: 'cert-9f21****aa07',
        region: '—', expireAt: '2026-11-13', spec: 'DV 单域名 · 免费版', costMonthly: 0, saleMonthly: 0,
        consoleUrl: 'https://yundun.console.aliyun.com/?p=cas#/certExtend', usage: null },
      { id: 'R4', accountId: 'A1', customerId: 'C1', type: 'OSS', name: 'lanwan-waybill', instanceId: 'oss://lanwan-waybill',
        region: '华东1·杭州', expireAt: '—', spec: '标准存储', costMonthly: 86, saleMonthly: 160,
        consoleUrl: 'https://oss.console.aliyun.com/bucket/oss-cn-hangzhou/lanwan-waybill', usage: 85 },
      { id: 'R5', accountId: 'A2', customerId: 'C3', type: 'ECS', name: '茶里-图片服务器', instanceId: 'i-bp1h9r8m7n6o5p002', region: '华东2·上海',
        expireAt: '2027-04-18', spec: '2C8G · 包年包月', costMonthly: 352, saleMonthly: 520,
        consoleUrl: 'https://ecs.console.aliyun.com/#/instance/i-bp1h9r8m7n6o5p002', usage: null },
      { id: 'R6', accountId: 'A2', customerId: 'C3', type: 'OSS', name: 'chali-product-imgs', instanceId: 'oss://chali-product-imgs',
        region: '华东2·上海', expireAt: '—', spec: '标准存储', costMonthly: 214, saleMonthly: 380,
        consoleUrl: 'https://oss.console.aliyun.com/bucket/oss-cn-shanghai/chali-product-imgs', usage: 87 },
      { id: 'R7', accountId: 'A2', customerId: 'C3', type: '域名', name: 'chali-tea.com', instanceId: 'S2cc31****88kg',
        region: '—', expireAt: '2026-12-05', spec: '.com · 实名茶里网络', costMonthly: 78, saleMonthly: 150,
        consoleUrl: 'https://dc.console.aliyun.com/next/index#/domain-list/all', usage: null },
    ],

    alertRules: [
      { id: 'AR1', type: '云资源到期', enabled: true, levels: '提前 30 / 7 / 1 天', targets: 'ECS·域名·SSL·OSS', webhook: '运维值班群', desc: '包年资源到期前分档提醒' },
      { id: 'AR2', type: '资源用量超阈值', enabled: true, levels: '阈值 80%', targets: 'OSS 存储', webhook: '运维值班群', desc: '桶存储量超 80% 提醒' },
      { id: 'AR3', type: '认证(AK)到期', enabled: true, levels: '提前 30 / 7 / 1 天', targets: '云账号 AK', webhook: '运维值班群', desc: 'AK 失效前提醒轮换' },
      { id: 'AR4', type: '年服务费到期', enabled: true, levels: '提前 30 / 7 / 1 天', targets: '合同年费', webhook: '客户服务群', desc: '年费到期前提醒跟进续缴' },
    ],

    alertRecords: [
      { id: 'AL1', type: '云资源到期', objectName: '蓝湾-生产服务器（ECS）', customerId: 'C1', level: '7天档', daysLeft: 7,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '运维值班群', idemKey: 'res_expire:R1:d7',
        claimedBy: null, claimedAt: null },
      { id: 'AL2', type: '云资源到期', objectName: 'www.lanwan-logistics.cn（SSL证书）', customerId: 'C1', level: '1天档', daysLeft: 1,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '运维值班群', idemKey: 'res_expire:R3:d1',
        claimedBy: null, claimedAt: null },
      { id: 'AL3', type: '云资源到期', objectName: 'chali-tea.com（域名）', customerId: 'C3', level: '30天档', daysLeft: 23,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '运维值班群', idemKey: 'res_expire:R7:d30',
        claimedBy: null, claimedAt: null },
      { id: 'AL4', type: '资源用量超阈值', objectName: 'chali-product-imgs（OSS 87%）', customerId: 'C3', level: '阈值80%', daysLeft: null,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '运维值班群', idemKey: 'res_usage:R6:80',
        claimedBy: null, claimedAt: null },
      { id: 'AL5', type: '认证(AK)到期', objectName: '茶里网络-只读监控（AK）', customerId: 'C3', level: '7天档', daysLeft: 4,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '运维值班群', idemKey: 'ak_expire:A2:d7',
        claimedBy: null, claimedAt: null },
      { id: 'AL6', type: '年服务费到期', objectName: '蓝湾物流年费（12-10 到期）', customerId: 'C1', level: '30天档', daysLeft: 28,
        status: 'pending', sentAt: '2026-11-12 09:00', channel: '客户服务群', idemKey: 'annual_fee:CT1:d30',
        claimedBy: null, claimedAt: null },
      { id: 'AL7', type: '云资源到期', objectName: '蓝湾-生产服务器（ECS）', customerId: 'C1', level: '30天档', daysLeft: 30,
        status: 'claimed', sentAt: '2026-10-21 09:00', channel: '运维值班群', idemKey: 'res_expire:R1:d30',
        claimedBy: '李达', claimedAt: '2026-10-21 10:15' },
      { id: 'AL8', type: '资源用量超阈值', objectName: 'lanwan-waybill（OSS 81%）', customerId: 'C1', level: '阈值80%', daysLeft: null,
        status: 'muted', sentAt: '2026-09-18 09:00', channel: '运维值班群', idemKey: 'res_usage:R4:80',
        claimedBy: '李达', claimedAt: '2026-09-18 11:02', note: '已认领静默，清理临时运单图片后回落至 61%' },
    ],

    tickets: [
      { id: 'T1023', customerId: 'C4', projectName: '河马教务管理小程序', title: '家长端收不到上课通知', desc: '昨晚开始部分家长反映收不到微信服务通知，疑似模板消息额度用尽。',
        status: '处理中', assignee: '李达', createdAt: '2026-11-11 20:32', source: '客户小程序',
        timeline: [
          { date: '2026-11-11 21:00', by: '李达', content: '初步排查：月度模板消息额度已耗尽，已提交额度提升申请。' },
          { date: '2026-11-11 20:32', by: '刘芸（客户）', content: '工单提交。' },
        ] },
      { id: 'T1022', customerId: 'C3', projectName: '茶里 OSS 图床托管', title: '商品图片加载偶发 504', desc: '大促期间偶发图片加载超时。',
        status: '待处理', assignee: null, createdAt: '2026-11-12 08:15', source: '客户小程序',
        timeline: [ { date: '2026-11-12 08:15', by: '吴倩（客户）', content: '工单提交。' } ] },
      { id: 'T1021', customerId: 'C1', projectName: '蓝湾 TMS 查件小程序', title: '司机端定位偏移', desc: '园区内定位漂移约 200 米。',
        status: '已关闭', assignee: '李达', createdAt: '2026-10-28 09:00', closedAt: '2026-11-02 17:40', source: '客户小程序',
        timeline: [
          { date: '2026-11-02 17:40', by: '李达', content: 'SDK 升级 + 围栏参数修正，观察 3 天无复发，关闭工单。' },
          { date: '2026-10-30 14:20', by: '李达', content: '复现成功，定位 SDK 版本过旧。' },
          { date: '2026-10-28 09:00', by: '陈敏（客户）', content: '工单提交。' },
        ] },
      { id: 'T1020', customerId: 'C1', projectName: '蓝湾 TMS 查件小程序', title: '查件记录导出乱码', desc: '导出 Excel 中文乱码。',
        status: '已关闭', assignee: '王雪', createdAt: '2026-09-10 10:00', closedAt: '2026-09-11 15:00', source: '内部代建',
        timeline: [
          { date: '2026-09-11 15:00', by: '王雪', content: '编码修复上线，客户确认正常，关闭。' },
          { date: '2026-09-10 10:00', by: '王雪', content: '内部代建工单。' },
        ] },
    ],

    auditLogs: [
      { id: 'G501', time: '2026-11-12 09:00', user: '系统·定时任务', action: '提醒扫描', target: '6 条事件命中档位', detail: '发送企微 6 条，幂等去重 0 条' },
      { id: 'G500', time: '2026-11-12 02:00', user: '系统·定时任务', action: '云资源同步', target: '2 个云账号 / 7 个资源', detail: 'upsert 7 条，新增 0，变更 0' },
      { id: 'G499', time: '2026-11-12 01:12', user: '王雪', action: '清单项确认', target: '锦绣官网项目 · 服务器/云资源归属', detail: '未收集 → 已收集（小程序上传）' },
      { id: 'G498', time: '2026-11-11 16:40', user: '王雪', action: '售价设置', target: '蓝湾-生产服务器', detail: '售价 398 → 428 元/月' },
      { id: 'G497', time: '2026-11-11 15:02', user: '李达', action: 'AK 新增', target: '蓝湾物流-只读监控', detail: 'AK/SK 加密落库，仅末 4 位可见' },
      { id: 'G496', time: '2026-11-11 11:20', user: '王雪', action: '线索转化', target: '线索 L1 锦绣餐饮', detail: '生成客户 C6 / 合同 CT5 / 项目 P5' },
      { id: 'G495', time: '2026-11-11 09:05', user: '王雪', action: '登录', target: '192.168.1.23', detail: '账号密码登录成功' },
      { id: 'G494', time: '2026-11-10 18:30', user: '王雪', action: '认领提醒', target: 'res_expire:R1:d30', detail: 'pending → claimed（李达于 10-21 认领后静默）' },
    ],
  };
}

/* ---------------- DB API ---------------- */

const DB = {
  load() {
    try {
      const raw = localStorage.getItem(DB_KEY);
      if (raw) return JSON.parse(raw);
    } catch (e) { /* 忽略损坏数据 */ }
    const fresh = seedData();
    localStorage.setItem(DB_KEY, JSON.stringify(fresh));
    return fresh;
  },
  save(db) { localStorage.setItem(DB_KEY, JSON.stringify(db)); },
  reset() { localStorage.removeItem(DB_KEY); return DB.load(); },

  /* 常用查询 */
  customer(id) { return this.load().customers.find(c => c.id === id); },
  project(id)  { return this.load().projects.find(p => p.id === id); },
  contract(id) { return this.load().contracts.find(c => c.id === id); },
  projectsOf(customerId) { return this.load().projects.filter(p => p.customerId === customerId); },
  contractsOf(customerId) { return this.load().contracts.filter(c => c.customerId === customerId); },
  resourcesOf(customerId) { return this.load().cloudResources.filter(r => r.customerId === customerId); },
  ticketsOf(customerId) { return this.load().tickets.filter(t => t.customerId === customerId); },
  pendingAlerts() { return this.load().alertRecords.filter(a => a.status === 'pending'); },

  /* 写操作（直接改内存对象后调用 DB.persist(db)） */
  persist(db) { this.save(db); },
};

/* ---------------- 通用工具 ---------------- */

const U = {
  /* 金额格式：¥1,234 / 月 */
  money(n) { return '¥' + Number(n).toLocaleString('zh-CN'); },
  /* 脱敏手机号 138****6688 */
  maskPhone(p) { return p ? p.slice(0, 3) + '****' + p.slice(-4) : ''; },
  /* 状态 → 标签色 */
  leadStatusTag(s) {
    return { follow: ['blue', '跟进中'], converted: ['green', '已转化'], merged: ['gray', '已合并'] }[s] || ['gray', s];
  },
  projectStatusTag(s) {
    return { '进行中': ['blue', '进行中'], '待交付': ['orange', '待交付'], '已交付': ['cyan', '已交付'], '维护期': ['green', '维护期'] }[s] || ['gray', s];
  },
  checklistStatusTag(s) {
    return { '未收集': ['red', '未收集'], '已收集': ['orange', '已收集'], '已确认': ['green', '已确认'] }[s] || ['gray', s];
  },
  ticketStatusTag(s) {
    return { '待处理': ['red', '待处理'], '处理中': ['orange', '处理中'], '已关闭': ['gray', '已关闭'] }[s] || ['gray', s];
  },
  alertStatusTag(s) {
    return { pending: ['red', '待认领'], claimed: ['green', '已认领'], muted: ['gray', '已静默'] }[s] || ['gray', s];
  },
  resTypeTag(t) {
    return { 'ECS': ['blue', 'ECS'], '域名': ['cyan', '域名'], 'SSL证书': ['purple', 'SSL 证书'], 'OSS': ['orange', 'OSS'] }[t] || ['gray', t];
  },
  shapeLabel(s) {
    return { web: '外网网页', miniapp: '小程序', cloud: '云资源' }[s] || s;
  },
  /* 距今天数（基于演示基准日） */
  daysLeft(dateStr) {
    if (!dateStr || dateStr === '—') return null;
    const t = new Date(dateStr + 'T00:00:00');
    const base = new Date(TODAY + 'T00:00:00');
    return Math.round((t - base) / 86400000);
  },
  expireHint(dateStr) {
    const d = this.daysLeft(dateStr);
    if (d === null) return { text: '长期', tone: 'gray' };
    if (d < 0) return { text: '已过期 ' + (-d) + ' 天', tone: 'red' };
    if (d === 0) return { text: '今日到期', tone: 'red' };
    if (d <= 7) return { text: '剩 ' + d + ' 天', tone: 'red' };
    if (d <= 30) return { text: '剩 ' + d + ' 天', tone: 'orange' };
    return { text: '剩 ' + d + ' 天', tone: 'green' };
  },
  qs(name) {
    return new URLSearchParams(location.search).get(name);
  },
  /* 模拟生成 8 位凭码（去除易混字符 0/O/1/I/L） */
  genCode() {
    const chars = 'ABCDEFGHJKMNPQRSTUVWXYZ23456789';
    let s = '';
    for (let i = 0; i < 8; i++) s += chars[Math.floor(Math.random() * chars.length)];
    return s;
  },
  now() { return TODAY + ' ' + new Date().toTimeString().slice(0, 5); },
};
