package apis

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/project/models"
)

// openStatusDB 打开内存库并建项目与清单两张表，插入一条「进行中」的项目，返回 db 与其 id。
// 置「待交付」自 R2-2 起挂清单缺失校验（Transition 查 checklist_item），不建该表则 500。
func openStatusDB(t *testing.T, name string) (*gorm.DB, int) {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	sqlDB.SetMaxOpenConns(1)
	if err := db.AutoMigrate(&models.Project{}, &checklistmodels.ChecklistItem{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	p := models.Project{ProjectName: "状态测试", Forms: "web", Status: models.StatusInProgress}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	return db, p.ProjectId
}

// postStatus 经真实 handler 发起状态流转，注入 db，返回 HTTP 码、响应体业务码与消息。
// 项目约定 response.Error/OK 的 HTTP 状态恒为 200，业务码在响应体 code 字段。
func postStatus(t *testing.T, db *gorm.DB, body map[string]any) (httpCode, bizCode int, msg string) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) {
		c.Set("db", db)
		c.Next()
	})
	r.PUT("/project/status", ChangeProjectStatus)

	raw, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPut, "/project/status", bytes.NewReader(raw))
	req.Header.Set("Content-Type", "application/json")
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

func TestChangeProjectStatusMapsErrors(t *testing.T) {
	db, id := openStatusDB(t, "TestChangeProjectStatusMapsErrors")

	// 合法相邻流转：200（无清单项，缺失校验为空集即通过）。
	if _, biz, _ := postStatus(t, db, map[string]any{"projectId": id, "status": models.StatusPendingDelivery}); biz != http.StatusOK {
		t.Errorf("进行中→待交付 业务码 = %d, want 200", biz)
	}
	// 非法跳跃：422。
	if _, biz, _ := postStatus(t, db, map[string]any{"projectId": id, "status": models.StatusMaintenance}); biz != http.StatusUnprocessableEntity {
		t.Errorf("待交付→维护期 业务码 = %d, want 422", biz)
	}
	// 项目不存在（或数据范围外）：404。
	if _, biz, _ := postStatus(t, db, map[string]any{"projectId": 99999, "status": models.StatusPendingDelivery}); biz != http.StatusNotFound {
		t.Errorf("不存在项目 业务码 = %d, want 404", biz)
	}
	// projectId 非法：422。
	if _, biz, _ := postStatus(t, db, map[string]any{"projectId": 0, "status": models.StatusPendingDelivery}); biz != http.StatusUnprocessableEntity {
		t.Errorf("projectId=0 业务码 = %d, want 422", biz)
	}
}

// 清单未全部确认时置「待交付」：422，且消息透出缺失项名列表。
func TestChangeProjectStatusIncompleteChecklistIs422(t *testing.T) {
	db, id := openStatusDB(t, "TestChangeProjectStatusIncompleteChecklistIs422")
	item := checklistmodels.ChecklistItem{
		ProjectId: id, ItemName: "域名（及实名信息）", Form: checklistmodels.FormWeb,
		Sort: 1, Status: checklistmodels.StatusPending,
	}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}

	_, biz, msg := postStatus(t, db, map[string]any{"projectId": id, "status": models.StatusPendingDelivery})
	if biz != http.StatusUnprocessableEntity {
		t.Fatalf("有缺失项置待交付 业务码 = %d, want 422", biz)
	}
	if !strings.Contains(msg, "域名（及实名信息）") {
		t.Errorf("消息应透出缺失项名：%q", msg)
	}

	var p models.Project
	if err := db.First(&p, id).Error; err != nil {
		t.Fatal(err)
	}
	if p.Status != models.StatusInProgress {
		t.Fatalf("被拒后状态变了：%s", p.Status)
	}
}
