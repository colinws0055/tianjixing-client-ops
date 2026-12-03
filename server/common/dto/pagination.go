package dto

import contractdto "github.com/go-admin-team/go-admin-core/v2/sdk/contract/dto"

// Pagination is a thin alias of go-admin-core's sdk/contract/dto (PRD 006
// F2/F5). GetPageSize 的默认值兜底（<=0 取 10）由 core 实现绑定，别名不可覆写；
// 单页上限因此由本文件的 ClampPageSize 提供，并在 Paginate 的参数读取处统一应用。
type Pagination = contractdto.Pagination

// MaxPageSize 单页条数上限。前端存在一次性拉全量列表的请求（pageSize 传 1000），
// 后端若不设上限会一次取走整表；越界的请求按该值返回。
const MaxPageSize = 500

// ClampPageSize 把请求的单页条数收敛到上限以内：超过 MaxPageSize 取 MaxPageSize，
// 其余值（含 GetPageSize 兜底出的默认 10）原样返回。
func ClampPageSize(pageSize int) int {
	if pageSize > MaxPageSize {
		return MaxPageSize
	}
	return pageSize
}
