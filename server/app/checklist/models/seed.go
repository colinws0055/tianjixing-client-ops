package models

// 形态取值，与 PRD 附录 A 的命名对照一致：外网网页 web，小程序 miniapp，云资源 cloud。
const (
	FormWeb     = "web"
	FormMiniapp = "miniapp"
	FormCloud   = "cloud"
)

// FormOrder 形态的展示与展开顺序，展开结果按此顺序拼接。
var FormOrder = []string{FormWeb, FormMiniapp, FormCloud}

// DefaultTemplateSeeds 是 PRD 附录 A 的三形态默认项，项名逐字取自 PRD。
// 此切片仅为迁移种子的初始值来源（迁移 1786700014000 据此写入
// checklist_template_item），运行时模板以表为准，Expand 不再引用本切片。
//
// 注意：GORM Create 会把自增主键回写到切片元素——任何把它交给 GORM 的
// 使用处都必须先 copy 一份，避免污染包级全局数据。
var DefaultTemplateSeeds = []ChecklistTemplateItem{
	{Form: FormWeb, ItemName: "域名（及实名信息）", Sort: 1},
	{Form: FormWeb, ItemName: "ICP 备案（主体+网站，或确认由我方代办）", Sort: 2},
	{Form: FormWeb, ItemName: "服务器/云资源归属", Sort: 3},
	{Form: FormWeb, ItemName: "SSL 证书", Sort: 4},
	{Form: FormWeb, ItemName: "网站负责人（实名手机/邮箱）", Sort: 5},
	{Form: FormMiniapp, ItemName: "域名+ICP 备案", Sort: 1},
	{Form: FormMiniapp, ItemName: "小程序账号（AppID/管理员）", Sort: 2},
	{Form: FormMiniapp, ItemName: "小程序备案", Sort: 3},
	{Form: FormMiniapp, ItemName: "类目前置许可（按类目，如食品经营许可证）", Sort: 4},
	{Form: FormMiniapp, ItemName: "企业认证材料", Sort: 5},
	{Form: FormCloud, ItemName: "阿里云账号（主账号归属确认）", Sort: 1},
	{Form: FormCloud, ItemName: "RAM 只读子账号 AK/SK", Sort: 2},
	{Form: FormCloud, ItemName: "（P1：代操作授权确认书）", Sort: 3},
}
