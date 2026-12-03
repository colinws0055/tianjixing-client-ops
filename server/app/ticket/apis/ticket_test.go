// 内部工单备注接口（I5）的 HTTP 层测试：经真实 handler 走完整链路
//（参数绑定 → service.AddComment → 落库），复用 service 层的内存库口径。
package apis

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	jwt "github.com/go-admin-team/go-admin-core/v2/jwtauth"

	"tianjixing/client-ops/app/ticket/models"
)

// openTicketAPIDB 建内存库与工单两张表。
func openTicketAPIDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&models.Ticket{}, &models.TicketComment{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// serveTicketComment 注入 db 与内部用户 identity 的最小路由。不挂
// JWT/Casbin/数据权限中间件（EnableDP 缺省 false，scope 透传），与
// cloud_account 测试同口径。
func serveTicketComment(t *testing.T, db *gorm.DB, userId int) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Set(jwt.JwtPayloadKey, jwt.MapClaims{"identity": float64(userId)})
		c.Next()
	})
	r.POST("/api/v1/ticket/:id/comment", Ticket{}.Comment)
	return r
}

// postComment 发一次内部备注请求，返回 HTTP 码与响应体业务码。
func postComment(t *testing.T, r http.Handler, target, body string) (int, int, string) {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, target, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	r.ServeHTTP(w, req)
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode body %q: %v", w.Body.String(), err)
	}
	return w.Code, resp.Code, resp.Msg
}

func seedAPITicket(t *testing.T, db *gorm.DB, customerId int, status string) models.Ticket {
	t.Helper()
	row := models.Ticket{CustomerId: customerId, Title: "测试工单", Content: "问题描述", Channel: models.ChannelInternal, Status: status}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("seed ticket: %v", err)
	}
	return row
}

// 内部备注落库：authorType=internal、authorId=当前用户、content 去空白。
func TestTicketCommentInternalPersists(t *testing.T) {
	db := openTicketAPIDB(t)
	row := seedAPITicket(t, db, 1, models.StatusProcessing)
	r := serveTicketComment(t, db, 7)

	httpCode, bizCode, _ := postComment(t, r, "/api/v1/ticket/"+itoa(row.Id)+"/comment", `{"content":"  已联系客户定位  "}`)
	if httpCode != http.StatusOK || bizCode != http.StatusOK {
		t.Fatalf("内部备注 HTTP=%d biz=%d, want 200/200", httpCode, bizCode)
	}
	var comment models.TicketComment
	if err := db.Where("ticket_id = ?", row.Id).First(&comment).Error; err != nil {
		t.Fatalf("备注未落库: %v", err)
	}
	if comment.AuthorType != models.AuthorInternal || comment.AuthorId != 7 {
		t.Fatalf("作者字段不符: %+v（want internal/7）", comment)
	}
	if comment.Content != "已联系客户定位" {
		t.Fatalf("content = %q, want 去空白后的内容", comment.Content)
	}
}

// 已关闭工单拒绝备注：422 且不落库。
func TestTicketCommentClosedIs422(t *testing.T) {
	db := openTicketAPIDB(t)
	row := seedAPITicket(t, db, 1, models.StatusClosed)
	r := serveTicketComment(t, db, 7)

	httpCode, bizCode, msg := postComment(t, r, "/api/v1/ticket/"+itoa(row.Id)+"/comment", `{"content":"关闭后补充"}`)
	if httpCode != http.StatusOK || bizCode != http.StatusUnprocessableEntity {
		t.Fatalf("已关闭备注 HTTP=%d biz=%d, want 200/422", httpCode, bizCode)
	}
	if msg != models.StatusClosed && msg == "" {
		t.Fatalf("422 消息为空")
	}
	var count int64
	db.Model(&models.TicketComment{}).Count(&count)
	if count != 0 {
		t.Fatalf("已关闭工单不应落备注，实际 %d 行", count)
	}
}

// 不存在工单：404「工单不存在或无权操作」同文案。
func TestTicketCommentMissingIs404(t *testing.T) {
	db := openTicketAPIDB(t)
	r := serveTicketComment(t, db, 7)

	_, bizCode, msg := postComment(t, r, "/api/v1/ticket/99999/comment", `{"content":"内容"}`)
	if bizCode != http.StatusNotFound {
		t.Fatalf("不存在工单 biz=%d, want 404", bizCode)
	}
	if msg != "工单不存在或无权操作" {
		t.Fatalf("404 文案 = %q", msg)
	}
}

// content 必填：空白内容 422。
func TestTicketCommentRejectsBlankContent(t *testing.T) {
	db := openTicketAPIDB(t)
	row := seedAPITicket(t, db, 1, models.StatusPending)
	r := serveTicketComment(t, db, 7)

	_, bizCode, _ := postComment(t, r, "/api/v1/ticket/"+itoa(row.Id)+"/comment", `{"content":"   "}`)
	if bizCode != http.StatusUnprocessableEntity {
		t.Fatalf("空白内容 biz=%d, want 422", bizCode)
	}
}

func itoa(v int) string {
	return strconv.Itoa(v)
}
