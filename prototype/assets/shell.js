/* ============================================================
   客户全生命周期系统 · 高保真原型 · 后台外壳
   负责：侧栏菜单（按角色裁剪）、顶栏（面包屑/角色切换/用户）、
        弹窗 Modal、抽屉 Drawer、Toast、确认框、复制、图标库
   页面骨架要求：
   <body class="app">
     <aside class="sidebar" id="js-sidebar"></aside>
     <div class="main">
       <header class="topbar" id="js-topbar"></header>
       <main class="content"> …页面内容… </main>
     </div>
   </body>
   ============================================================ */

/* ---------------- 图标库（内联 SVG，stroke 风格） ---------------- */
const ICONS = {
  home: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 10.5 12 3l9 7.5"/><path d="M5 9.5V21h14V9.5"/><path d="M10 21v-6h4v6"/></svg>',
  target: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><circle cx="12" cy="12" r="5"/><circle cx="12" cy="12" r="1.2" fill="currentColor"/></svg>',
  users: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M16 21v-2a4 4 0 0 0-4-4H7a4 4 0 0 0-4 4v2"/><circle cx="9.5" cy="7" r="4"/><path d="M22 21v-2a4 4 0 0 0-3-3.87"/><path d="M16 3.13a4 4 0 0 1 0 7.75"/></svg>',
  folder: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 20h16a1 1 0 0 0 1-1V9a1 1 0 0 0-1-1h-8l-2-3H4a1 1 0 0 0-1 1v13a1 1 0 0 0 1 1z"/></svg>',
  key: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="8" cy="15" r="4.5"/><path d="m11.2 11.8 8.3-8.3"/><path d="m17 5 3 3"/><path d="m14 8 2.5 2.5"/></svg>',
  cloud: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17.5 19a4.5 4.5 0 0 0 .4-8.98A7 7 0 0 0 4.3 12.1 4 4 0 0 0 6 19.9z"/></svg>',
  bell: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M6 8a6 6 0 0 1 12 0c0 7 3 9 3 9H3s3-2 3-9"/><path d="M10.3 21a1.94 1.94 0 0 0 3.4 0"/></svg>',
  flag: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 22V4s1.5-1.5 5-1.5S14 4 17 4s3-1 3-1v12s-1 1-3 1-6-1.5-8-1.5S4 17 4 17"/></svg>',
  ticket: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M3 9V7a2 2 0 0 1 2-2h14a2 2 0 0 1 2 2v2a3 3 0 0 0 0 6v2a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-2a3 3 0 0 0 0-6z"/><path d="M13 5v2M13 11v2M13 17v2" stroke-dasharray="2 2"/></svg>',
  upload: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 9 5-5 5 5"/><path d="M12 4v12"/></svg>',
  audit: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/><path d="m9 13 2 2 4-4"/></svg>',
  search: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="11" cy="11" r="7"/><path d="m21 21-4.3-4.3"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14"/></svg>',
  download: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 15v4a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2v-4"/><path d="m7 10 5 5 5-5"/><path d="M12 15V3"/></svg>',
  copy: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15H4a2 2 0 0 1-2-2V4a2 2 0 0 1 2-2h9a2 2 0 0 1 2 2v1"/></svg>',
  external: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 13v6a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V8a2 2 0 0 1 2-2h6"/><path d="M15 3h6v6"/><path d="M10 14 21 3"/></svg>',
  check: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 6 9 17l-5-5"/></svg>',
  checkCircle: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="m8.5 12.5 2.5 2.5 5-6"/></svg>',
  x: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M18 6 6 18M6 6l12 12"/></svg>',
  xCircle: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M15 9l-6 6M9 9l6 6"/></svg>',
  alertCircle: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 8v4M12 16h.01"/></svg>',
  info: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 16v-4M12 8h.01"/></svg>',
  clock: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M12 7v5l3 3"/></svg>',
  phone: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 16.9v3a2 2 0 0 1-2.2 2 19.8 19.8 0 0 1-8.6-3.1 19.5 19.5 0 0 1-6-6A19.8 19.8 0 0 1 2.1 4.2 2 2 0 0 1 4.1 2h3a2 2 0 0 1 2 1.7c.13.96.36 1.9.7 2.8a2 2 0 0 1-.45 2.1L8.1 9.9a16 16 0 0 0 6 6l1.3-1.3a2 2 0 0 1 2.1-.45c.9.34 1.84.57 2.8.7A2 2 0 0 1 22 16.9z"/></svg>',
  file: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6"/></svg>',
  link: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M10 13a5 5 0 0 0 7.5.5l3-3a5 5 0 0 0-7-7l-1.7 1.7"/><path d="M14 11a5 5 0 0 0-7.5-.5l-3 3a5 5 0 0 0 7 7l1.7-1.7"/></svg>',
  refresh: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M21 12a9 9 0 1 1-2.6-6.4"/><path d="M21 3v6h-6"/></svg>',
  edit: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17 3a2.8 2.8 0 1 1 4 4L7.5 20.5 2 22l1.5-5.5z"/></svg>',
  chevronDown: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m6 9 6 6 6-6"/></svg>',
  arrowRight: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14"/><path d="m13 6 6 6-6 6"/></svg>',
  arrowLeft: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 12H5"/><path d="m11 18-6-6 6-6"/></svg>',
  inbox: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.5 5.1 2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.5-6.9A2 2 0 0 0 16.8 4H7.2a2 2 0 0 0-1.7 1.1z"/></svg>',
  eye: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M2 12s3.5-7 10-7 10 7 10 7-3.5 7-10 7-10-7-10-7z"/><circle cx="12" cy="12" r="3"/></svg>',
  wallet: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M20 12V8H6a2 2 0 0 1 0-4h12v4"/><path d="M4 6v12a2 2 0 0 0 2 2h14v-4"/><path d="M18 12a2 2 0 0 0 0 4h4v-4z"/></svg>',
  robot: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="4" y="8" width="16" height="12" rx="2"/><path d="M12 8V4M8 4h8"/><path d="M9 13h.01M15 13h.01"/><path d="M9 17h6"/></svg>',
  mobile: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="7" y="2" width="10" height="20" rx="2.5"/><path d="M11 18h2"/></svg>',
  send: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="m22 2-7 20-4-9-9-4z"/><path d="M22 2 11 13"/></svg>',
  merge: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M8 3v4a4 4 0 0 0 4 4 4 4 0 0 1 4 4v4"/><path d="M16 3v4a4 4 0 0 1-1.2 2.9"/><path d="M8 21v-4a4 4 0 0 1 1.2-2.9"/><path d="m5 6 3-3 3 3"/><path d="m13 18 3 3 3-3"/></svg>',
};

function icon(name, cls) {
  return '<span class="ic' + (cls ? ' ' + cls : '') + '" style="display:inline-flex;width:1em;height:1em;align-items:center;justify-content:center">' + (ICONS[name] || '') + '</span>';
}

/* ---------------- 菜单配置（roles 省略 = 全部可见） ---------------- */
const MENU = [
  { group: null, items: [
    { key: 'dashboard', label: '工作台', icon: 'home', href: 'dashboard.html', roles: ['admin','sales','pm','support'] },
  ]},
  { group: '售前管理', items: [
    { key: 'leads', label: '线索管理', icon: 'target', href: 'leads.html', roles: ['admin','sales'] },
  ]},
  { group: '客户与项目', items: [
    { key: 'customers', label: '客户档案', icon: 'users', href: 'customers.html', roles: ['admin','sales','pm','support'] },
    { key: 'projects', label: '项目管理', icon: 'folder', href: 'projects.html', roles: ['admin','sales','pm','support'] },
  ]},
  { group: '云资源', items: [
    { key: 'cloud-accounts', label: '云账号管理', icon: 'key', href: 'cloud-accounts.html', roles: ['admin','pm'] },
    { key: 'cloud-resources', label: '云资源列表', icon: 'cloud', href: 'cloud-resources.html', roles: ['admin','pm'] },
  ]},
  { group: '提醒中心', items: [
    { key: 'alert-rules', label: '提醒规则', icon: 'bell', href: 'alert-rules.html', roles: ['admin','pm'] },
    { key: 'alert-records', label: '提醒记录', icon: 'flag', href: 'alert-records.html', roles: ['admin','pm','support'], badge: () => DB.pendingAlerts().length },
  ]},
  { group: '售后与数据', items: [
    { key: 'tickets', label: '工单管理', icon: 'ticket', href: 'tickets.html', roles: ['admin','support','pm'], badge: () => DB.load().tickets.filter(t => t.status === '待处理').length },
    { key: 'import', label: '数据导入', icon: 'upload', href: 'import.html', roles: ['admin','sales','pm'] },
    { key: 'audit', label: '操作审计', icon: 'audit', href: 'audit.html', roles: ['admin'] },
  ]},
];

function findMenu(key) {
  for (const g of MENU) for (const it of g.items) if (it.key === key) return { group: g.group, item: it };
  return null;
}

/* ---------------- Shell 渲染 ---------------- */
const Shell = {
  render(activeKey) {
    const db = DB.load();
    const role = ROLES[db.session.role] || ROLES.admin;
    const active = findMenu(activeKey);

    /* 侧栏 */
    const sidebar = document.getElementById('js-sidebar');
    let html = '<div class="sidebar-logo"><span class="logo-mark">客</span><span>客户全生命周期</span></div><nav class="sidebar-nav">';
    for (const g of MENU) {
      const items = g.items.filter(it => !it.roles || it.roles.includes(role.id));
      if (!items.length) continue;
      if (g.group) html += '<div class="menu-group-title">' + g.group + '</div>';
      for (const it of items) {
        const badge = it.badge ? it.badge() : 0;
        html += '<a class="menu-item' + (it.key === activeKey ? ' active' : '') + '" href="' + it.href + '">' +
          ICONS[it.icon] + '<span>' + it.label + '</span>' +
          (badge ? '<span class="menu-badge">' + badge + '</span>' : '') + '</a>';
      }
    }
    html += '</nav>';
    sidebar.innerHTML = html;

    /* 顶栏 */
    const topbar = document.getElementById('js-topbar');
    topbar.innerHTML =
      '<div class="breadcrumb">' +
      (active && active.group ? '<span>' + active.group + '</span><span class="sep">/</span>' : '') +
      '<span class="cur">' + (active ? active.item.label : '页面') + '</span>' +
      '</div>' +
      '<div class="topbar-right">' +
      '  <div class="role-switch" id="js-role-switch">' +
      '    <button class="role-switch-btn" id="js-role-btn" aria-haspopup="true"><span class="role-dot"></span><span>视角：' + role.name + '</span>' + ICONS.chevronDown + '</button>' +
      '    <div class="role-menu" id="js-role-menu">' +
      Object.values(ROLES).map(r =>
        '<button class="role-menu-item' + (r.id === role.id ? ' cur' : '') + '" data-role="' + r.id + '">' + r.name + '<small>' + r.desc + '</small></button>'
      ).join('') +
      '    </div>' +
      '  </div>' +
      '  <div class="topbar-user"><span class="avatar">' + (role.id === 'admin' ? '柯' : role.id === 'sales' ? '王' : role.id === 'pm' ? '李' : '赵') + '</span><span>' + (role.id === 'admin' ? '柯总（演示）' : role.id === 'sales' ? '王雪' : role.id === 'pm' ? '李达' : '赵磊') + '</span></div>' +
      '</div>';

    /* 角色切换交互 */
    const btn = document.getElementById('js-role-btn');
    const menu = document.getElementById('js-role-menu');
    btn.addEventListener('click', () => menu.classList.toggle('open'));
    document.addEventListener('click', e => { if (!e.target.closest('#js-role-switch')) menu.classList.remove('open'); });
    menu.querySelectorAll('.role-menu-item').forEach(el => {
      el.addEventListener('click', () => {
        const id = el.dataset.role;
        const db2 = DB.load();
        if (db2.session.role === id) return;
        db2.session.role = id;
        DB.persist(db2);
        menu.classList.remove('open');
        Toast.show('已切换视角：' + ROLES[id].name + '（菜单与操作权限随之变化）', 'info');
        setTimeout(() => location.reload(), 700);
      });
    });
  },
};

/* ---------------- Toast ---------------- */
const Toast = {
  show(msg, type = 'success') {
    let wrap = document.querySelector('.toast-wrap');
    if (!wrap) { wrap = document.createElement('div'); wrap.className = 'toast-wrap'; document.body.appendChild(wrap); }
    const iconName = { success: 'checkCircle', error: 'xCircle', warning: 'alertCircle', info: 'info' }[type] || 'info';
    const el = document.createElement('div');
    el.className = 'toast ' + type;
    el.innerHTML = ICONS[iconName] + '<span>' + msg + '</span>';
    wrap.appendChild(el);
    setTimeout(() => { el.style.transition = 'opacity .3s'; el.style.opacity = '0'; setTimeout(() => el.remove(), 320); }, 2600);
  },
};

/* ---------------- Modal ---------------- */
const Modal = {
  open({ title, body, foot, wide }) {
    this.close();
    const mask = document.createElement('div');
    mask.className = 'modal-mask open';
    mask.id = 'js-modal';
    mask.innerHTML =
      '<div class="modal' + (wide ? ' wide' : '') + '" role="dialog" aria-modal="true">' +
      '  <div class="modal-head"><h3>' + title + '</h3><button class="modal-close" aria-label="关闭">' + ICONS.x + '</button></div>' +
      '  <div class="modal-body">' + body + '</div>' +
      (foot ? '<div class="modal-foot">' + foot + '</div>' : '') +
      '</div>';
    document.body.appendChild(mask);
    mask.querySelector('.modal-close').addEventListener('click', () => Modal.close());
    mask.addEventListener('click', e => { if (e.target === mask) Modal.close(); });
    return mask;
  },
  close() { const m = document.getElementById('js-modal'); if (m) m.remove(); },
};

/* ---------------- Drawer ---------------- */
const Drawer = {
  open({ title, body, foot, width }) {
    this.close();
    const mask = document.createElement('div');
    mask.className = 'drawer-mask open';
    mask.id = 'js-drawer-mask';
    const drawer = document.createElement('div');
    drawer.className = 'drawer';
    drawer.id = 'js-drawer';
    if (width) drawer.style.width = width;
    drawer.innerHTML =
      '<div class="drawer-head"><h3>' + title + '</h3><button class="modal-close" aria-label="关闭">' + ICONS.x + '</button></div>' +
      '<div class="drawer-body">' + body + '</div>' +
      (foot ? '<div class="drawer-foot">' + foot + '</div>' : '');
    document.body.append(mask, drawer);
    requestAnimationFrame(() => drawer.classList.add('open'));
    drawer.querySelector('.modal-close').addEventListener('click', () => Drawer.close());
    mask.addEventListener('click', () => Drawer.close());
    return drawer;
  },
  close() {
    const d = document.getElementById('js-drawer');
    const m = document.getElementById('js-drawer-mask');
    if (d) { d.classList.remove('open'); setTimeout(() => d.remove(), 280); }
    if (m) m.remove();
  },
};

/* ---------------- 确认框 ---------------- */
function confirmDialog(text, onOk, okText = '确定') {
  const mask = Modal.open({
    title: '操作确认',
    body: '<div style="font-size:14px;line-height:1.7">' + text + '</div>',
    foot: '<button class="btn" data-act="cancel">取消</button><button class="btn primary" data-act="ok">' + okText + '</button>',
  });
  mask.querySelector('[data-act="cancel"]').addEventListener('click', () => Modal.close());
  mask.querySelector('[data-act="ok"]').addEventListener('click', () => { Modal.close(); onOk && onOk(); });
}

/* ---------------- 复制 ---------------- */
async function copyText(text, tip) {
  try {
    await navigator.clipboard.writeText(text);
  } catch (e) {
    const ta = document.createElement('textarea');
    ta.value = text; document.body.appendChild(ta); ta.select();
    try { document.execCommand('copy'); } catch (e2) { /* file:// 下可能受限 */ }
    ta.remove();
  }
  Toast.show(tip || '已复制到剪贴板', 'success');
}

/* ---------------- 标签快捷构造 ---------------- */
function tag(text, tone) { return '<span class="tag ' + tone + '">' + text + '</span>'; }
