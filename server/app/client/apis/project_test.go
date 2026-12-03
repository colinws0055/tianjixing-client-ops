// Package apis_test F11 客户端项目/清单接口的 HTTP 层测试：经生产挂载
// client.MountRoutes 走完整链路（客户端 JWT 验签 → handler → 请求库注入，
// 与生产 WithContextDb 同口径），越权钉子（客户 B 的 token 碰客户 A 的
// 数据一律 404、与「不存在」响应完全一致）是本文件的核心。
//
// 独立 _test 包：MountRoutes 在 client 包，client 又依赖本包 apis——内部
// 测试包引用 client 会成环，外部测试包（apis_test）没有这个约束。
package apis_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/client"
	clientmw "tianjixing/client-ops/app/client/middleware"
	checklistmodels "tianjixing/client-ops/app/checklist/models"
	checklistservice "tianjixing/client-ops/app/checklist/service"
	customermodels "tianjixing/client-ops/app/customer/models"
	projectmodels "tianjixing/client-ops/app/project/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	"tianjixing/client-ops/config"
)

// clientProjectSigningKey 本组测试的客户端 JWT 签名密钥：签发与校验同源
//（同一构造函数、同一密钥），与 client 包的 testClientSigningKey 互不可见。
const clientProjectSigningKey = "client-project-test-signing-key"

// 归属链各环节的固定 ID：客户 A/B、对应联系人（claims 里的 ContactID）。
const (
	customerAId = 101
	customerBId = 202
	contactAId  = 1001
	contactBId  = 2002
	// noSuchItemId 一定不存在的清单项 ID（autoIncrement 从 1 起）。
	noSuchItemId = 99999
)

// openClientProjectDB 建出归属链全链的内存库：customer / project /
// checklist_item / material_file。
func openClientProjectDB(t *testing.T) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+t.Name()+"?mode=memory&cache=shared"), &gorm.Config{Logger: logger.Discard})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(
		&customermodels.Customer{},
		&projectmodels.Project{},
		&checklistmodels.ChecklistItem{},
		&uploadmodels.MaterialFile{},
	); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// clientFixture 两个客户各一个项目，客户 A 的项目下两项清单（均「未收集」）。
type clientFixture struct {
	projectA projectmodels.Project
	projectB projectmodels.Project
	itemA    checklistmodels.ChecklistItem
	itemA2   checklistmodels.ChecklistItem
}

func seedClientFixture(t *testing.T, db *gorm.DB) clientFixture {
	t.Helper()
	for _, c := range []customermodels.Customer{
		{CustomerId: customerAId, CompanyName: "甲公司"},
		{CustomerId: customerBId, CompanyName: "乙公司"},
	} {
		if err := db.Create(&c).Error; err != nil {
			t.Fatalf("seed customer: %v", err)
		}
	}
	fx := clientFixture{}
	fx.projectA = projectmodels.Project{ProjectName: "甲公司官网改版", CustomerId: customerAId, Forms: "web", Status: projectmodels.StatusInProgress}
	if err := db.Create(&fx.projectA).Error; err != nil {
		t.Fatalf("seed project A: %v", err)
	}
	fx.projectB = projectmodels.Project{ProjectName: "乙公司小程序", CustomerId: customerBId, Forms: "miniapp", Status: projectmodels.StatusInProgress}
	if err := db.Create(&fx.projectB).Error; err != nil {
		t.Fatalf("seed project B: %v", err)
	}
	fx.itemA = checklistmodels.ChecklistItem{ProjectId: fx.projectA.ProjectId, ItemName: "营业执照", Form: "web", Status: checklistmodels.StatusPending, Sort: 1}
	if err := db.Create(&fx.itemA).Error; err != nil {
		t.Fatalf("seed item A: %v", err)
	}
	fx.itemA2 = checklistmodels.ChecklistItem{ProjectId: fx.projectA.ProjectId, ItemName: "小程序备案截图", Form: "miniapp", Status: checklistmodels.StatusPending, Sort: 2}
	if err := db.Create(&fx.itemA2).Error; err != nil {
		t.Fatalf("seed item A2: %v", err)
	}
	return fx
}

// newClientProjectEngine 按生产形态挂 /api/client 路由组：生产挂载入口
// client.MountRoutes 原样调用，路由是否真挂载、JWT 中间件是否真生效都在
// 被测范围内；db 注入进请求上下文（生产由引擎级 WithContextDb 完成）。
func newClientProjectEngine(t *testing.T, db *gorm.DB) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	r := gin.New()
	r.Use(func(c *gin.Context) { c.Set("db", db) })
	client.MountRoutes(r, []byte(clientProjectSigningKey), time.Hour)
	return r
}

// clientToken 按给定联系人/客户签发客户 token：与校验中间件同一构造
// 函数、同一密钥，签发与校验同源。
func clientToken(t *testing.T, contactId, customerId int) string {
	t.Helper()
	mw, err := clientmw.NewClientMiddleware([]byte(clientProjectSigningKey), time.Hour)
	if err != nil {
		t.Fatalf("构建客户端 JWT 中间件失败: %v", err)
	}
	tok, _, err := mw.TokenGenerator(clientmw.CustomerClaims{
		ContactID:  uint(contactId),
		CustomerID: uint(customerId),
		OpenID:     fmt.Sprintf("o-%d", customerId),
	})
	if err != nil {
		t.Fatalf("签发客户 token 失败: %v", err)
	}
	return tok
}

// mountUploadRoot 把上传落盘根目录指到临时目录并挂还原钩子。
func mountUploadRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	prev := config.ExtConfig.Upload.Path
	config.ExtConfig.Upload.Path = root
	t.Cleanup(func() { config.ExtConfig.Upload.Path = prev })
	return root
}

// doClient 发一次带客户 token 的请求（token 为空表示无凭证）。
func doClient(r *gin.Engine, method, path, token string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, nil)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// postClientUpload 向清单项上传一个 multipart 文件（字段名 file）。
func postClientUpload(r *gin.Engine, token string, itemId int, filename string, content []byte) *httptest.ResponseRecorder {
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		panic(err)
	}
	if _, err := fw.Write(content); err != nil {
		panic(err)
	}
	if err := w.Close(); err != nil {
		panic(err)
	}
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/client/checklist-item/%d/file", itemId), &buf)
	req.Header.Set("Content-Type", w.FormDataContentType())
	req.Header.Set("Authorization", "Bearer "+token)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, req)
	return rec
}

// decodeClientBody 解出响应 JSON。
func decodeClientBody(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode body %q: %v", rec.Body.String(), err)
	}
	return body
}

// itemStatus 从库里读清单项当前状态。
func itemStatus(t *testing.T, db *gorm.DB, itemId int) string {
	t.Helper()
	var item checklistmodels.ChecklistItem
	if err := db.First(&item, itemId).Error; err != nil {
		t.Fatalf("load item %d: %v", itemId, err)
	}
	return item.Status
}

// 钉子：四条新路由全部在客户端 JWT 中间件之后，无 token 一律 401。
func TestClientProjectRoutesRequireClientJWT(t *testing.T) {
	db := openClientProjectDB(t)
	r := newClientProjectEngine(t, db)
	paths := []struct{ method, path string }{
		{http.MethodGet, "/api/client/projects"},
		{http.MethodGet, "/api/client/projects/1"},
		{http.MethodPost, "/api/client/checklist-item/1/file"},
		{http.MethodPut, "/api/client/checklist-item/1/confirm"},
	}
	for _, p := range paths {
		rec := doClient(r, p.method, p.path, "")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s %s: HTTP = %d, want 401（body=%s）", p.method, p.path, rec.Code, rec.Body.String())
		}
	}
}

// 钉子：客户 A 的 token 列表只见自己的项目（B 同理），回执形状为
// {code:200, list:[{projectId, projectName, status, forms}]}，
// 内部管理字段（customerId 等）不下发。
func TestClientProjectListShowsOnlyOwnProjects(t *testing.T) {
	db := openClientProjectDB(t)
	fx := seedClientFixture(t, db)
	r := newClientProjectEngine(t, db)

	rec := doClient(r, http.MethodGet, "/api/client/projects", clientToken(t, contactAId, customerAId))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	list, ok := body["list"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("list = %v, want 仅 1 项（名下项目隔离被打破？）", body["list"])
	}
	row, ok := list[0].(map[string]any)
	if !ok {
		t.Fatalf("list 行不是对象: %v", list[0])
	}
	if row["projectId"] != float64(fx.projectA.ProjectId) ||
		row["projectName"] != fx.projectA.ProjectName ||
		row["status"] != projectmodels.StatusInProgress ||
		row["forms"] != "web" {
		t.Fatalf("list 行 = %v", row)
	}
	if _, has := row["customerId"]; has {
		t.Fatalf("回执不应包含 customerId（内部管理字段不下发）: %v", row)
	}

	// B 同理只见自己的项目（过滤对两个方向都成立）。
	rec = doClient(r, http.MethodGet, "/api/client/projects", clientToken(t, contactBId, customerBId))
	if rec.Code != http.StatusOK {
		t.Fatalf("B: HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body = decodeClientBody(t, rec)
	list, ok = body["list"].([]any)
	if !ok || len(list) != 1 {
		t.Fatalf("B 的 list = %v, want 仅 1 项", body["list"])
	}
	if row, _ := list[0].(map[string]any); row == nil || row["projectId"] != float64(fx.projectB.ProjectId) {
		t.Fatalf("B 的 list 行 = %v, want 项目 %d", list[0], fx.projectB.ProjectId)
	}
}

// 钉子：A 的详情 200 且含清单项；B 访问 A 的项目与 A 访问不存在的项目
// 响应完全一致（404 同文案，不泄露项目存在性）。
func TestClientProjectDetailOwnership(t *testing.T) {
	db := openClientProjectDB(t)
	fx := seedClientFixture(t, db)
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)
	tokB := clientToken(t, contactBId, customerBId)

	rec := doClient(r, http.MethodGet, fmt.Sprintf("/api/client/projects/%d", fx.projectA.ProjectId), tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	if body["projectId"] != float64(fx.projectA.ProjectId) ||
		body["projectName"] != fx.projectA.ProjectName ||
		body["status"] != projectmodels.StatusInProgress ||
		body["forms"] != "web" {
		t.Fatalf("详情回执 = %v", body)
	}
	items, ok := body["items"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("items = %v, want 2 项", body["items"])
	}
	first, ok := items[0].(map[string]any)
	if !ok {
		t.Fatalf("items 行不是对象: %v", items[0])
	}
	if first["itemId"] != float64(fx.itemA.Id) || first["itemName"] != fx.itemA.ItemName ||
		first["form"] != fx.itemA.Form || first["status"] != checklistmodels.StatusPending {
		t.Fatalf("清单行 = %v", first)
	}

	foreign := doClient(r, http.MethodGet, fmt.Sprintf("/api/client/projects/%d", fx.projectA.ProjectId), tokB)
	missing := doClient(r, http.MethodGet, "/api/client/projects/99999", tokA)
	for _, rec := range []*httptest.ResponseRecorder{foreign, missing} {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("HTTP = %d, want 404（body=%s）", rec.Code, rec.Body.String())
		}
	}
	if foreign.Body.String() != missing.Body.String() {
		t.Fatalf("越权与不存在的响应必须完全一致：%s vs %s", foreign.Body.String(), missing.Body.String())
	}
	b := decodeClientBody(t, foreign)
	if b["code"] != float64(http.StatusNotFound) || b["msg"] != "项目不存在或无权访问" {
		t.Fatalf("404 响应 = %v", b)
	}
}

// 钉子：B 向 A 的清单项上传 404 同文案且不产生任何归档副作用（不落库、
// 不改状态、不落盘）；A 上传自己的项 200，清单项置「已收集」，
// material_file 落 miniapp 通道、uploader=联系人 ID，磁盘恰好落一个文件。
func TestClientUploadArchivesOwnAndRejectsForeign(t *testing.T) {
	db := openClientProjectDB(t)
	fx := seedClientFixture(t, db)
	root := mountUploadRoot(t)
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)
	tokB := clientToken(t, contactBId, customerBId)

	// B 向 A 的清单项上传、A 向不存在的清单项上传：404 且响应完全一致。
	foreign := postClientUpload(r, tokB, fx.itemA.Id, "越权.pdf", []byte("x"))
	missing := postClientUpload(r, tokA, noSuchItemId, "不存在.pdf", []byte("x"))
	for _, rec := range []*httptest.ResponseRecorder{foreign, missing} {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("HTTP = %d, want 404（body=%s）", rec.Code, rec.Body.String())
		}
	}
	if foreign.Body.String() != missing.Body.String() {
		t.Fatalf("越权与不存在的响应必须完全一致：%s vs %s", foreign.Body.String(), missing.Body.String())
	}
	b := decodeClientBody(t, foreign)
	if b["code"] != float64(http.StatusNotFound) || b["msg"] != checklistservice.ErrItemNotFound.Error() {
		t.Fatalf("404 响应 = %v", b)
	}

	// 越权请求不落素材行、不改清单状态、不落盘。
	var n int64
	if err := db.Model(&uploadmodels.MaterialFile{}).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("越权上传不应落素材行，已有 %d 行", n)
	}
	if got := itemStatus(t, db, fx.itemA.Id); got != checklistmodels.StatusPending {
		t.Fatalf("越权上传后清单项状态 = %q, want 未收集", got)
	}
	if entries, err := os.ReadDir(root); err != nil || len(entries) != 0 {
		t.Fatalf("越权上传不应落盘文件：entries=%d err=%v", len(entries), err)
	}

	// A 上传自己的清单项 → 200「上传成功」。
	rec := postClientUpload(r, tokA, fx.itemA.Id, "营业执照.pdf", []byte("fake-pdf"))
	if rec.Code != http.StatusOK {
		t.Fatalf("HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	if body := decodeClientBody(t, rec); body["msg"] != "上传成功" {
		t.Fatalf("回执 = %v", body)
	}

	// 清单项状态置「已收集」。
	if got := itemStatus(t, db, fx.itemA.Id); got != checklistmodels.StatusCollected {
		t.Fatalf("上传后清单项状态 = %q, want 已收集", got)
	}

	// material_file：miniapp 通道、uploader=联系人 ID。
	var mf uploadmodels.MaterialFile
	if err := db.Where("checklist_item_id = ?", fx.itemA.Id).First(&mf).Error; err != nil {
		t.Fatalf("素材行未落库: %v", err)
	}
	if mf.Channel != uploadmodels.ChannelMiniapp {
		t.Fatalf("channel = %q, want %q", mf.Channel, uploadmodels.ChannelMiniapp)
	}
	if mf.UploaderId != contactAId {
		t.Fatalf("uploader = %d, want 联系人 %d", mf.UploaderId, contactAId)
	}
	if mf.OriginalName != "营业执照.pdf" {
		t.Fatalf("original_name = %q", mf.OriginalName)
	}

	// 磁盘恰好落一个文件（UUID 重命名）。
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 1 {
		t.Fatalf("落盘文件数 = %d（err=%v）, want 1", len(entries), err)
	}
}

// 钉子：未收集直接确认 422；B 确认 A 的清单项 404 同文案；上传（已收集）
// → 确认 200 →「已确认」；已确认再确认 422。
func TestClientConfirmFlowAndOwnership(t *testing.T) {
	db := openClientProjectDB(t)
	fx := seedClientFixture(t, db)
	mountUploadRoot(t)
	r := newClientProjectEngine(t, db)
	tokA := clientToken(t, contactAId, customerAId)
	tokB := clientToken(t, contactBId, customerBId)
	confirmPath := fmt.Sprintf("/api/client/checklist-item/%d/confirm", fx.itemA.Id)

	// 未收集直接确认 → 422。
	rec := doClient(r, http.MethodPut, confirmPath, tokA)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("未收集直接确认: HTTP = %d, want 422（body=%s）", rec.Code, rec.Body.String())
	}
	body := decodeClientBody(t, rec)
	msg, _ := body["msg"].(string)
	if body["code"] != float64(http.StatusUnprocessableEntity) || !strings.Contains(msg, checklistservice.ErrInvalidStatus.Error()) {
		t.Fatalf("422 响应 = %v", body)
	}

	// B 确认 A 的清单项、A 确认不存在的清单项：404 且响应完全一致。
	foreign := doClient(r, http.MethodPut, confirmPath, tokB)
	missing := doClient(r, http.MethodPut, fmt.Sprintf("/api/client/checklist-item/%d/confirm", noSuchItemId), tokA)
	for _, rec := range []*httptest.ResponseRecorder{foreign, missing} {
		if rec.Code != http.StatusNotFound {
			t.Fatalf("HTTP = %d, want 404（body=%s）", rec.Code, rec.Body.String())
		}
	}
	if foreign.Body.String() != missing.Body.String() {
		t.Fatalf("越权与不存在的响应必须完全一致：%s vs %s", foreign.Body.String(), missing.Body.String())
	}
	b := decodeClientBody(t, foreign)
	if b["code"] != float64(http.StatusNotFound) || b["msg"] != checklistservice.ErrItemNotFound.Error() {
		t.Fatalf("404 响应 = %v", b)
	}

	// 上传 → 已收集 → 确认 → 已确认。
	if rec := postClientUpload(r, tokA, fx.itemA.Id, "营业执照.pdf", []byte("fake-pdf")); rec.Code != http.StatusOK {
		t.Fatalf("上传: HTTP = %d（%s）", rec.Code, rec.Body.String())
	}
	rec = doClient(r, http.MethodPut, confirmPath, tokA)
	if rec.Code != http.StatusOK {
		t.Fatalf("确认: HTTP = %d, want 200（body=%s）", rec.Code, rec.Body.String())
	}
	if body := decodeClientBody(t, rec); body["msg"] != "清单项已确认" {
		t.Fatalf("确认回执 = %v", body)
	}
	if got := itemStatus(t, db, fx.itemA.Id); got != checklistmodels.StatusConfirmed {
		t.Fatalf("确认后状态 = %q, want 已确认", got)
	}

	// 已确认再确认 → 422（仅「已收集」可确认）。
	rec = doClient(r, http.MethodPut, confirmPath, tokA)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("重复确认: HTTP = %d, want 422（body=%s）", rec.Code, rec.Body.String())
	}
}
