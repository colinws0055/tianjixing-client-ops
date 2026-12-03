package apis_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	projectmodels "tianjixing/client-ops/app/project/models"
	ticketmodels "tianjixing/client-ops/app/ticket/models"
)

func openClientTicketDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = sqlDB.Close() })
	if err := db.AutoMigrate(&projectmodels.Project{}, &ticketmodels.Ticket{}, &ticketmodels.TicketComment{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func doClientJSON(t *testing.T, r *gin.Engine, method, path, token string, payload any) *httptest.ResponseRecorder {
	t.Helper()
	raw, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(method, path, bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

func seedClientTicket(t *testing.T, db *gorm.DB, customerId int, status string) ticketmodels.Ticket {
	t.Helper()
	row := ticketmodels.Ticket{CustomerId: customerId, Title: "客户工单", Content: "问题", Channel: ticketmodels.ChannelMiniapp, Status: status}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed ticket: %v", err)
	}
	return row
}

func TestClientTicketRoutesRequireJWT(t *testing.T) {
	db := openClientTicketDB(t)
	r := newClientProjectEngine(t, db)
	for _, route := range []struct{ method, path string }{
		{http.MethodPost, "/api/client/tickets"},
		{http.MethodGet, "/api/client/tickets"},
		{http.MethodGet, "/api/client/tickets/1"},
		{http.MethodPost, "/api/client/tickets/1/comments"},
	} {
		rec := doClientJSON(t, r, route.method, route.path, "", map[string]any{})
		if rec.Code != http.StatusUnauthorized {
			t.Errorf("%s %s: HTTP=%d, want 401", route.method, route.path, rec.Code)
		}
	}
}

// 客户创建自动绑定 claims.CustomerID、channel=miniapp；列表只含本客户；
// 追加评论落 AuthorType=customer、AuthorId=claims.ContactID。
func TestClientTicketCreateListAndComment(t *testing.T) {
	db := openClientTicketDB(t)
	other := seedClientTicket(t, db, customerBId, ticketmodels.StatusPending)
	ownProject := projectmodels.Project{ProjectId: 88, CustomerId: customerAId, ProjectName: "本人项目", Status: projectmodels.StatusInProgress}
	if err := db.Create(&ownProject).Error; err != nil {
		t.Fatalf("seed own project: %v", err)
	}
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)

	rec := doClientJSON(t, r, http.MethodPost, "/api/client/tickets", tokA, map[string]any{
		"title": "小程序无法登录", "content": "点击登录无响应", "projectId": 88,
	})
	if rec.Code != http.StatusOK {
		t.Fatalf("创建工单 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	id := int(body["id"].(float64))
	var created ticketmodels.Ticket
	if err := db.First(&created, id).Error; err != nil {
		t.Fatal(err)
	}
	// create_by 命名空间收敛（R4-0）：miniapp 通道的联系人 ID 不落内部
	// 用户命名空间，create_by/update_by 均为 0；客户归属由 CustomerId 承载。
	if created.CustomerId != customerAId || created.ProjectId != 88 || created.Channel != ticketmodels.ChannelMiniapp || created.Status != ticketmodels.StatusPending || created.CreateBy != 0 || created.UpdateBy != 0 {
		t.Fatalf("客户创建落库字段不符：%+v", created)
	}

	rec = doClientJSON(t, r, http.MethodGet, "/api/client/tickets", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	list := decodeClientBody(t, rec)["list"].([]any)
	if len(list) != 1 || int(list[0].(map[string]any)["id"].(float64)) != id {
		t.Fatalf("客户列表应只含本人新工单，list=%v（他人工单 id=%d）", list, other.Id)
	}

	rec = doClientJSON(t, r, http.MethodPost, fmt.Sprintf("/api/client/tickets/%d/comments", id), tokA, map[string]any{"content": "补充：所有账号都一样"})
	if rec.Code != http.StatusOK {
		t.Fatalf("评论 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	var comment ticketmodels.TicketComment
	if err := db.Where("ticket_id = ?", id).First(&comment).Error; err != nil {
		t.Fatal(err)
	}
	if comment.AuthorType != ticketmodels.AuthorCustomer || comment.AuthorId != contactAId || comment.Content != "补充：所有账号都一样" {
		t.Fatalf("客户评论作者字段不符：%+v", comment)
	}

	rec = doClientJSON(t, r, http.MethodGet, fmt.Sprintf("/api/client/tickets/%d", id), tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("详情 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	comments := decodeClientBody(t, rec)["comments"].([]any)
	if len(comments) != 1 || comments[0].(map[string]any)["authorType"] != ticketmodels.AuthorCustomer {
		t.Fatalf("详情时间线不符：%v", comments)
	}
}

// B 访问/评论 A 的工单与 A 访问/评论不存在工单的响应逐字节一致，统一 404 同文案。
func TestClientTicketForeignDetailAndCommentAreNotFound(t *testing.T) {
	db := openClientTicketDB(t)
	row := seedClientTicket(t, db, customerAId, ticketmodels.StatusPending)
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)
	tokB := clientToken(t, contactBId, customerBId)

	for _, tc := range []struct {
		method  string
		foreign string
		missing string
		payload any
	}{
		{http.MethodGet, fmt.Sprintf("/api/client/tickets/%d", row.Id), "/api/client/tickets/99999", nil},
		{http.MethodPost, fmt.Sprintf("/api/client/tickets/%d/comments", row.Id), "/api/client/tickets/99999/comments", map[string]any{"content": "越权评论"}},
	} {
		foreign := doClientJSON(t, r, tc.method, tc.foreign, tokB, tc.payload)
		missing := doClientJSON(t, r, tc.method, tc.missing, tokA, tc.payload)
		if foreign.Code != http.StatusNotFound || missing.Code != http.StatusNotFound {
			t.Fatalf("%s 越权/不存在 HTTP=%d/%d, want 404/404", tc.method, foreign.Code, missing.Code)
		}
		if foreign.Body.String() != missing.Body.String() {
			t.Fatalf("%s 越权与不存在响应应一致：%s vs %s", tc.method, foreign.Body.String(), missing.Body.String())
		}
		body := decodeClientBody(t, foreign)
		if body["code"] != float64(http.StatusNotFound) || body["msg"] != "工单不存在或无权操作" {
			t.Fatalf("404 回执不符：%v", body)
		}
	}
	var count int64
	if err := db.Model(&ticketmodels.TicketComment{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("越权评论不应落库，实际 %d 行", count)
	}
}

func TestClientClosedTicketRejectsComment(t *testing.T) {
	db := openClientTicketDB(t)
	row := seedClientTicket(t, db, customerAId, ticketmodels.StatusClosed)
	r := newClientProjectEngine(t, db)
	rec := doClientJSON(t, r, http.MethodPost, fmt.Sprintf("/api/client/tickets/%d/comments", row.Id), clientToken(t, contactAId, customerAId), map[string]any{"content": "关闭后追问"})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("已关闭评论 HTTP=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	if body["code"] != float64(http.StatusUnprocessableEntity) || body["msg"] != "工单已关闭，不可评论" {
		t.Fatalf("已关闭评论回执不符：%v", body)
	}
	var count int64
	if err := db.Model(&ticketmodels.TicketComment{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("已关闭工单不应落评论，实际 %d 行", count)
	}
}

// projectId 是客户端写入的可选外键：只能关联本人项目；0 表示不关联。
// 他人项目与不存在项目必须返回完全一致的 404，避免泄露项目存在性。
func TestClientTicketCreateValidatesProjectOwnership(t *testing.T) {
	db := openClientTicketDB(t)
	for _, project := range []projectmodels.Project{
		{ProjectId: 801, CustomerId: customerAId, ProjectName: "本人项目", Status: projectmodels.StatusInProgress},
		{ProjectId: 802, CustomerId: customerBId, ProjectName: "他人项目", Status: projectmodels.StatusInProgress},
	} {
		if err := db.Create(&project).Error; err != nil {
			t.Fatalf("seed project: %v", err)
		}
	}
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)

	for _, projectId := range []int{801, 0} {
		rec := doClientJSON(t, r, http.MethodPost, "/api/client/tickets", tokA, map[string]any{
			"title": "合法关联", "content": "问题描述", "projectId": projectId,
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("projectId=%d 应创建成功，HTTP=%d body=%s", projectId, rec.Code, rec.Body.String())
		}
		id := int(decodeClientBody(t, rec)["id"].(float64))
		var created ticketmodels.Ticket
		if err := db.First(&created, id).Error; err != nil {
			t.Fatal(err)
		}
		if created.ProjectId != projectId || created.CustomerId != customerAId {
			t.Fatalf("projectId=%d 创建结果归属不符：%+v", projectId, created)
		}
	}

	foreign := doClientJSON(t, r, http.MethodPost, "/api/client/tickets", tokA, map[string]any{
		"title": "越权关联", "content": "问题描述", "projectId": 802,
	})
	missing := doClientJSON(t, r, http.MethodPost, "/api/client/tickets", tokA, map[string]any{
		"title": "不存在关联", "content": "问题描述", "projectId": 99999,
	})
	if foreign.Code != http.StatusNotFound || missing.Code != http.StatusNotFound {
		t.Fatalf("他人/不存在项目 HTTP=%d/%d, want 404/404", foreign.Code, missing.Code)
	}
	if foreign.Body.String() != missing.Body.String() {
		t.Fatalf("他人与不存在项目响应应一致：%s vs %s", foreign.Body.String(), missing.Body.String())
	}
	body := decodeClientBody(t, foreign)
	if body["code"] != float64(http.StatusNotFound) || body["msg"] != "项目不存在或无权访问" {
		t.Fatalf("项目归属 404 回执不符：%v", body)
	}
	var count int64
	if err := db.Model(&ticketmodels.Ticket{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("只有本人项目与不关联项目可落库，工单数=%d, want 2", count)
	}
}

func TestClientTicketCreateRejectsLongTitle(t *testing.T) {
	db := openClientTicketDB(t)
	r := newClientProjectEngine(t, db)
	rec := doClientJSON(t, r, http.MethodPost, "/api/client/tickets", clientToken(t, contactAId, customerAId), map[string]any{
		"title": strings.Repeat("工", 256), "content": "问题描述", "projectId": 0,
	})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("超长标题 HTTP=%d body=%s, want 422", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	if body["code"] != float64(http.StatusUnprocessableEntity) || body["msg"] != "标题过长" {
		t.Fatalf("超长标题回执不符：%v", body)
	}
	var count int64
	if err := db.Model(&ticketmodels.Ticket{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("超长标题不应落库，工单数=%d", count)
	}
}

// clientTicketRowForbidden 客户接口绝不出现的内部命名空间字段：assignee
// 为内部用户 ID；createBy/updateBy 同理（miniapp 通道已归零，但字段本身
// 也不该出现在客户可见 DTO 中）；customerId 是内部管理字段，归属过滤已
// 由 scope 保证，无需下发。
var clientTicketRowForbidden = []string{"assignee", "createBy", "updateBy", "customerId"}

// assertClientTicketNoInternalFields 把列表行/详情主体反序列化为 map 后
// 逐个断言禁出键不存在。
func assertClientTicketNoInternalFields(t *testing.T, row map[string]any, where string) {
	t.Helper()
	for _, key := range clientTicketRowForbidden {
		if _, ok := row[key]; ok {
			t.Errorf("%s 泄漏内部字段 %q", where, key)
		}
	}
}

// 客户端窄 DTO（R4-0 移交项）：列表与详情响应不得包含任何内部命名空间
// 字段（assignee/createBy/updateBy/customerId），客户可见字段以小程序
// 两页实际读取为准（id/title/status/channel/projectId/createdAt，详情加
// content 与 comments[]）。
func TestClientTicketResponsesExcludeInternalFields(t *testing.T) {
	db := openClientTicketDB(t)
	row := seedClientTicket(t, db, customerAId, ticketmodels.StatusProcessing)
	row.CreateBy = 9
	row.UpdateBy = 9
	row.Assignee = 7
	if err := db.Save(&row).Error; err != nil {
		t.Fatal(err)
	}
	comment := ticketmodels.TicketComment{TicketId: row.Id, AuthorType: ticketmodels.AuthorInternal, AuthorId: 7, Content: "内部备注"}
	if err := db.Create(&comment).Error; err != nil {
		t.Fatal(err)
	}
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)

	rec := doClientJSON(t, r, http.MethodGet, "/api/client/tickets", tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("列表 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	list := decodeClientBody(t, rec)["list"].([]any)
	if len(list) != 1 {
		t.Fatalf("列表行数 = %d, want 1", len(list))
	}
	listRow := list[0].(map[string]any)
	assertClientTicketNoInternalFields(t, listRow, "列表行")
	for _, key := range []string{"id", "title", "status", "channel", "projectId", "createdAt"} {
		if _, ok := listRow[key]; !ok {
			t.Errorf("列表行缺少客户可见字段 %q", key)
		}
	}

	rec = doClientJSON(t, r, http.MethodGet, fmt.Sprintf("/api/client/tickets/%d", row.Id), tokA, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("详情 HTTP=%d body=%s", rec.Code, rec.Body.String())
	}
	detail := decodeClientBody(t, rec)
	ticketBody, _ := detail["ticket"].(map[string]any)
	if ticketBody == nil {
		t.Fatalf("详情缺 ticket 主体：%v", detail)
	}
	assertClientTicketNoInternalFields(t, ticketBody, "详情主体")
	for _, key := range []string{"id", "title", "content", "status", "channel", "projectId", "createdAt"} {
		if _, ok := ticketBody[key]; !ok {
			t.Errorf("详情主体缺少客户可见字段 %q", key)
		}
	}
	comments, _ := detail["comments"].([]any)
	if len(comments) != 1 {
		t.Fatalf("详情评论数 = %d, want 1", len(comments))
	}
	commentRow, _ := comments[0].(map[string]any)
	if commentRow == nil {
		t.Fatalf("评论行形状不符：%v", comments)
	}
	for _, key := range clientTicketRowForbidden {
		if _, ok := commentRow[key]; ok {
			t.Errorf("评论行泄漏内部字段 %q", key)
		}
	}
	for _, key := range []string{"id", "authorType", "content", "createdAt"} {
		if _, ok := commentRow[key]; !ok {
			t.Errorf("评论行缺少客户可见字段 %q", key)
		}
	}
}
