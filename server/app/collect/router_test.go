package collect

import (
	"bytes"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/collect/models"
	"tianjixing/client-ops/app/collect/service"
	projectmodels "tianjixing/client-ops/app/project/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	"tianjixing/client-ops/config"
)

// fakeClock 可手动推进的时钟（限速窗口翻页测试用）。
type fakeClock struct{ now time.Time }

func (f *fakeClock) Now() time.Time { return f.now }

func openRouterTestDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&models.CollectLink{},
		&projectmodels.Project{},
		&checklistmodels.ChecklistItem{},
		&checklistmodels.ChecklistTemplateItem{},
		&uploadmodels.MaterialFile{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// newCollectEngine 按生产形态挂公开路由组与收集页；db 注入进请求上下文
// （生产由引擎级 WithContextDb 中间件完成）。verifyLimiter / uploadLimiter
// 为各自的限速窗口，nil 表示该窗口不限速；两窗口通常共享同一假时钟注入。
func newCollectEngine(t *testing.T, db *gorm.DB, verifyLimiter, uploadLimiter *service.FixedWindowLimiter) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	if db != nil {
		r.Use(func(c *gin.Context) { c.Set("db", db) })
	}
	MountRoutes(r, verifyLimiter, uploadLimiter)
	return r
}

func postJSON(r *gin.Engine, path, body string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	r.ServeHTTP(w, req)
	return w
}

func postMultipart(r *gin.Engine, code string, itemId int, filename string, content []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		panic(err)
	}
	if _, err := fw.Write(content); err != nil {
		panic(err)
	}
	_ = w.WriteField("code", code)
	_ = w.WriteField("itemId", strconv.Itoa(itemId))
	if err := w.Close(); err != nil {
		panic(err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/collect/upload", &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// decodeBody 解出业务码与文案。
func decodeBody(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", w.Body.String(), err)
	}
	return body
}

// 收集页返回 embed 的单文件 HTML，且带最小化用途说明文案。
func TestPageServesEmbeddedHTML(t *testing.T) {
	r := newCollectEngine(t, nil, nil, nil)
	w := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/collect/Abc12345", nil)
	r.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200", w.Code)
	}
	if ct := w.Header().Get("Content-Type"); !strings.Contains(ct, "text/html") {
		t.Fatalf("Content-Type = %q, want text/html", ct)
	}
	body := w.Body.String()
	if !strings.Contains(body, "资料收集") {
		t.Fatal("页面缺少标题文案")
	}
	if !strings.Contains(body, "仅用于") || !strings.Contains(body, "内部") {
		t.Fatal("页面缺少最小化用途说明（PRD §7：仅用于项目交付、由我方内部核对）")
	}
}

// 钉子组 2（HTTP 层）：verify 三种失效同为 404 且响应体文案一致。
func TestVerifyHTTPFailuresShareOneResponse(t *testing.T) {
	db := openRouterTestDB(t)
	now := time.Now()
	p := projectmodels.Project{ProjectName: "官网项目"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CollectLink{ProjectId: p.ProjectId, Code: "RRRRRRRR",
		ExpireAt: now.Add(time.Hour), Status: models.LinkStatusRevoked}).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CollectLink{ProjectId: p.ProjectId, Code: "EEEEEEEE",
		ExpireAt: now.Add(-time.Hour), Status: models.LinkStatusEnabled}).Error; err != nil {
		t.Fatal(err)
	}

	r := newCollectEngine(t, db, nil, nil)
	for _, code := range []string{"ZZZZZZZZ", "RRRRRRRR", "EEEEEEEE"} {
		w := postJSON(r, "/api/collect/verify", `{"code":"`+code+`"}`)
		if w.Code != http.StatusNotFound {
			t.Fatalf("%s: HTTP = %d, want 404", code, w.Code)
		}
		body := decodeBody(t, w)
		if body["code"] != float64(http.StatusNotFound) || body["msg"] != service.ErrInvalidCode.Error() {
			t.Fatalf("%s: 响应 = %v, want {code:404 msg:%q}", code, body, service.ErrInvalidCode.Error())
		}
	}
}

func TestVerifyHTTPSuccess(t *testing.T) {
	db := openRouterTestDB(t)
	p := projectmodels.Project{ProjectName: "官网改版项目"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CollectLink{ProjectId: p.ProjectId, Code: "ABCDEFGH",
		ExpireAt: time.Now().Add(time.Hour), Status: models.LinkStatusEnabled}).Error; err != nil {
		t.Fatal(err)
	}
	item := checklistmodels.ChecklistItem{ProjectId: p.ProjectId, ItemName: "营业执照",
		Status: checklistmodels.StatusPending, Sort: 1}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}

	r := newCollectEngine(t, db, nil, nil)
	w := postJSON(r, "/api/collect/verify", `{"code":"ABCDEFGH"}`)
	if w.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", w.Code, w.Body.String())
	}
	body := decodeBody(t, w)
	if body["projectId"] != float64(p.ProjectId) || body["projectName"] != "官网改版项目" {
		t.Fatalf("项目回执 = %v", body)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 1 {
		t.Fatalf("items = %v, want 1 项", body["items"])
	}
	first := items[0].(map[string]any)
	if first["itemId"] != float64(item.Id) || first["itemName"] != "营业执照" ||
		first["status"] != checklistmodels.StatusPending {
		t.Fatalf("清单项回执 = %v", first)
	}
}

// 钉子组 3（HTTP 层）：verify 窗口 10 次/分，第 11 次 429，推进 60 秒恢复。
func TestPublicGroupIsRateLimited(t *testing.T) {
	db := openRouterTestDB(t)
	clock := &fakeClock{now: time.Now()}
	l := service.NewFixedWindowLimiter(service.PerIPMinuteLimit, clock.Now)
	r := newCollectEngine(t, db, l, nil)

	for i := 1; i <= service.PerIPMinuteLimit; i++ {
		w := postJSON(r, "/api/collect/verify", `{"code":"ZZZZZZZZ"}`)
		if w.Code == http.StatusTooManyRequests {
			t.Fatalf("第 %d 次不应被限速", i)
		}
	}
	w := postJSON(r, "/api/collect/verify", `{"code":"ZZZZZZZZ"}`)
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("第 11 次 HTTP = %d, want 429", w.Code)
	}
	body := decodeBody(t, w)
	if body["code"] != float64(http.StatusTooManyRequests) || body["msg"] != "尝试过于频繁，请稍后再试" {
		t.Fatalf("429 响应 = %v", body)
	}

	clock.now = clock.now.Add(time.Minute)
	w = postJSON(r, "/api/collect/verify", `{"code":"ZZZZZZZZ"}`)
	if w.Code == http.StatusTooManyRequests {
		t.Fatal("窗口推进 60 秒后应恢复放行")
	}
}

// ===== 最终审查修复 2：verify 与 upload 拆成两个独立限速窗口 =====

// upload 窗口 30 次/分：30 次内不 429（凭码无效走 404，不代表放行口径
// 变化——限速中间件在 handler 之前，能拿到 404 即证明未被限速），
// 第 31 次 429；推进 60 秒恢复。
func TestUploadWindowAllowsThirtyPerMinuteThenRejects(t *testing.T) {
	db := openRouterTestDB(t)
	clock := &fakeClock{now: time.Now()}
	uploadL := service.NewFixedWindowLimiter(service.UploadPerIPMinuteLimit, clock.Now)
	r := newCollectEngine(t, db, nil, uploadL)

	for i := 1; i <= service.UploadPerIPMinuteLimit; i++ {
		w := postMultipart(r, "NoSuchCod", 1, "资料.pdf", []byte("x"))
		if w.Code == http.StatusTooManyRequests {
			t.Fatalf("第 %d 次上传不应被限速", i)
		}
	}
	w := postMultipart(r, "NoSuchCod", 1, "资料.pdf", []byte("x"))
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("第 31 次上传 HTTP = %d, want 429", w.Code)
	}

	clock.now = clock.now.Add(time.Minute)
	w = postMultipart(r, "NoSuchCod", 1, "资料.pdf", []byte("x"))
	if w.Code == http.StatusTooManyRequests {
		t.Fatal("窗口推进 60 秒后应恢复放行")
	}
}

// 两窗口互不挤占：verify 打满 10 次后，upload 窗口仍有完整 30 次配额
// （修复前两计数同池，verify 打满后 upload 第 1 次就 429）。
func TestVerifyExhaustionDoesNotAffectUpload(t *testing.T) {
	db := openRouterTestDB(t)
	clock := &fakeClock{now: time.Now()}
	verifyL := service.NewFixedWindowLimiter(service.PerIPMinuteLimit, clock.Now)
	uploadL := service.NewFixedWindowLimiter(service.UploadPerIPMinuteLimit, clock.Now)
	r := newCollectEngine(t, db, verifyL, uploadL)

	// 先把 verify 窗口打满：前 10 次放行（结果不关心），第 11 次起 429。
	for i := 0; i < service.PerIPMinuteLimit; i++ {
		postJSON(r, "/api/collect/verify", `{"code":"x"}`)
	}
	if w := postJSON(r, "/api/collect/verify", `{"code":"x"}`); w.Code != http.StatusTooManyRequests {
		t.Fatalf("verify 第 11 次应 429（预打满失败），得到 %d", w.Code)
	}
	// upload 窗口完整可用：30 次全部不被挤占。
	for i := 1; i <= service.UploadPerIPMinuteLimit; i++ {
		w := postMultipart(r, "NoSuchCod", 1, "资料.pdf", []byte("x"))
		if w.Code == http.StatusTooManyRequests {
			t.Fatalf("verify 打满后第 %d 次上传不应被挤占限速", i)
		}
	}
}

// 钉子组 4/5（HTTP 层）：归属项上传 200 且状态置「已收集」；他项目项 404 同文案。
func TestUploadHTTPArchiveAndForeignItem(t *testing.T) {
	db := openRouterTestDB(t)
	root := t.TempDir()
	config.ExtConfig.Upload.Path = root
	t.Cleanup(func() { config.ExtConfig.Upload.Path = "" })

	p := projectmodels.Project{ProjectName: "本项目"}
	if err := db.Create(&p).Error; err != nil {
		t.Fatal(err)
	}
	other := projectmodels.Project{ProjectName: "他项目"}
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&models.CollectLink{ProjectId: p.ProjectId, Code: "ABCDEFGH",
		ExpireAt: time.Now().Add(time.Hour), Status: models.LinkStatusEnabled}).Error; err != nil {
		t.Fatal(err)
	}
	item := checklistmodels.ChecklistItem{ProjectId: p.ProjectId, ItemName: "营业执照",
		Status: checklistmodels.StatusPending, Sort: 1}
	if err := db.Create(&item).Error; err != nil {
		t.Fatal(err)
	}
	foreign := checklistmodels.ChecklistItem{ProjectId: other.ProjectId, ItemName: "他项",
		Status: checklistmodels.StatusPending, Sort: 1}
	if err := db.Create(&foreign).Error; err != nil {
		t.Fatal(err)
	}

	r := newCollectEngine(t, db, nil, nil)

	// 他项目的清单项 → 404，与凭码失效同文案
	w := postMultipart(r, "ABCDEFGH", foreign.Id, "资料.pdf", []byte("x"))
	if w.Code != http.StatusNotFound {
		t.Fatalf("他项目项 HTTP = %d, want 404（body=%s）", w.Code, w.Body.String())
	}
	if body := decodeBody(t, w); body["msg"] != service.ErrInvalidCode.Error() {
		t.Fatalf("他项目项响应 = %v", body)
	}

	// 归属项 → 200，清单项状态置「已收集」
	w = postMultipart(r, "ABCDEFGH", item.Id, "营业执照.jpg", []byte("fake-jpeg"))
	if w.Code != http.StatusOK {
		t.Fatalf("归属项 HTTP = %d, want 200（body=%s）", w.Code, w.Body.String())
	}
	var got checklistmodels.ChecklistItem
	if err := db.First(&got, item.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != checklistmodels.StatusCollected {
		t.Fatalf("清单项状态 = %q, want %q", got.Status, checklistmodels.StatusCollected)
	}
}
