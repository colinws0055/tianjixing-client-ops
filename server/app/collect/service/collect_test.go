package service

import (
	"bytes"
	"errors"
	"mime/multipart"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	checklistmodels "tianjixing/client-ops/app/checklist/models"
	"tianjixing/client-ops/app/collect/models"
	projectmodels "tianjixing/client-ops/app/project/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
)

// makeFileHeader 用真实的 multipart 编解码构造 *multipart.FileHeader。
// 做法与 app/checklist/service/archive_test.go 的同名助手一致：Size/Filename
// 的语义由 mime/multipart 保证，手拼结构体测的不是解析路径。两个包的
// 测试文件互不可见，只能各自持有一份。
func makeFileHeader(t *testing.T, filename string, content []byte) *multipart.FileHeader {
	t.Helper()

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	fw, err := w.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := fw.Write(content); err != nil {
		t.Fatalf("write content: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("close writer: %v", err)
	}

	r := multipart.NewReader(&buf, w.Boundary())
	form, err := r.ReadForm(64 << 20)
	if err != nil {
		t.Fatalf("read form: %v", err)
	}
	fhs := form.File["file"]
	if len(fhs) != 1 {
		t.Fatalf("form.File[file] 数量 = %d, want 1", len(fhs))
	}
	return fhs[0]
}

// openCollectDB 打开迁移齐本模块所需全部表的内存库。
func openCollectDB(t *testing.T) *gorm.DB {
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

func seedProject(t *testing.T, db *gorm.DB, name string) projectmodels.Project {
	t.Helper()
	p := projectmodels.Project{ProjectName: name}
	if err := db.Create(&p).Error; err != nil {
		t.Fatalf("seed project: %v", err)
	}
	return p
}

func seedLink(t *testing.T, db *gorm.DB, projectId int, code string, expireAt time.Time, status int) models.CollectLink {
	t.Helper()
	link := models.CollectLink{ProjectId: projectId, Code: code, ExpireAt: expireAt, Status: status}
	if err := db.Create(&link).Error; err != nil {
		t.Fatalf("seed link: %v", err)
	}
	return link
}

func seedItem(t *testing.T, db *gorm.DB, projectId int, name, status string, sort int) checklistmodels.ChecklistItem {
	t.Helper()
	item := checklistmodels.ChecklistItem{ProjectId: projectId, ItemName: name, Status: status, Sort: sort}
	if err := db.Create(&item).Error; err != nil {
		t.Fatalf("seed item: %v", err)
	}
	return item
}

// 钉子组 1：凭码生成长度 8、仅限字符集（去易混字符）。
func TestGenerateCodeShape(t *testing.T) {
	for i := 0; i < 200; i++ {
		code, err := GenerateCode()
		if err != nil {
			t.Fatalf("GenerateCode: %v", err)
		}
		if len(code) != CodeLength {
			t.Fatalf("凭码长度 = %d, want %d（%q）", len(code), CodeLength, code)
		}
		for _, c := range code {
			if !strings.ContainsRune(CodeCharset, c) {
				t.Fatalf("凭码 %q 含字符集外字符 %q", code, c)
			}
		}
	}
}

// 钉子组 6：有效期边界——days 缺省（0）按 14 天计。
func TestCreateLinkDefaultsToFourteenDays(t *testing.T) {
	db := openCollectDB(t)
	before := time.Now()
	link, err := CreateLink(db, 7, 0, 3, GenerateCode)
	if err != nil {
		t.Fatalf("CreateLink: %v", err)
	}
	after := time.Now()
	if lo := before.AddDate(0, 0, DefaultExpireDays); link.ExpireAt.Before(lo) {
		t.Fatalf("ExpireAt = %v，早于 14 天下界 %v", link.ExpireAt, lo)
	}
	if hi := after.AddDate(0, 0, DefaultExpireDays); link.ExpireAt.After(hi) {
		t.Fatalf("ExpireAt = %v，晚于 14 天上界 %v", link.ExpireAt, hi)
	}
	if link.Status != models.LinkStatusEnabled {
		t.Fatalf("Status = %d, want %d", link.Status, models.LinkStatusEnabled)
	}
	if link.CreateBy != 3 {
		t.Fatalf("CreateBy = %d, want 3", link.CreateBy)
	}
}

// 钉子组 1：唯一索引冲突后换码重试成功。
func TestCreateLinkRetriesOnCodeCollision(t *testing.T) {
	db := openCollectDB(t)
	seedLink(t, db, 1, "AAAAAAAA", time.Now().Add(time.Hour), models.LinkStatusEnabled)

	calls := 0
	codes := []string{"AAAAAAAA", "BBBBBBBB"}
	gen := func() (string, error) {
		code := codes[calls]
		calls++
		return code, nil
	}
	link, err := CreateLink(db, 2, 14, 1, gen)
	if err != nil {
		t.Fatalf("冲突后应换码重试成功: %v", err)
	}
	if link.Code != "BBBBBBBB" {
		t.Fatalf("Code = %q, want 换码后的 BBBBBBBB", link.Code)
	}
	if calls != 2 {
		t.Fatalf("生成调用 %d 次, want 2", calls)
	}
}

// 钉子组 1：连续冲突重试上限 5 次，用尽后报错。
func TestCreateLinkGivesUpAfterFiveAttempts(t *testing.T) {
	db := openCollectDB(t)
	seedLink(t, db, 1, "AAAAAAAA", time.Now().Add(time.Hour), models.LinkStatusEnabled)

	calls := 0
	gen := func() (string, error) {
		calls++
		return "AAAAAAAA", nil
	}
	if _, err := CreateLink(db, 2, 14, 1, gen); !errors.Is(err, ErrCodeGenRetryExhausted) {
		t.Fatalf("错误 = %v, want ErrCodeGenRetryExhausted", err)
	}
	if calls != 5 {
		t.Fatalf("生成调用 %d 次, want 5（重试上限）", calls)
	}
}

// 钉子组 2：verify 三种失效（不存在/已撤销/已过期）共用同一哨兵错误，
// 即对外同一 404 文案，不泄露失效细节。
func TestVerifyCodeFailuresShareOneError(t *testing.T) {
	db := openCollectDB(t)
	now := time.Now()
	p := seedProject(t, db, "官网项目")

	// 不存在
	if _, err := VerifyCode(db, "ZZZZZZZZ", now); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("不存在: 错误 = %v, want ErrInvalidCode", err)
	}
	// 已撤销
	seedLink(t, db, p.ProjectId, "RRRRRRRR", now.Add(time.Hour), models.LinkStatusRevoked)
	if _, err := VerifyCode(db, "RRRRRRRR", now); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("已撤销: 错误 = %v, want ErrInvalidCode", err)
	}
	// 已过期（ExpireAt 恰为 now：到期时刻即失效）
	seedLink(t, db, p.ProjectId, "EEEEEEEE", now, models.LinkStatusEnabled)
	if _, err := VerifyCode(db, "EEEEEEEE", now); !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("已过期: 错误 = %v, want ErrInvalidCode", err)
	}
	if got, want := ErrInvalidCode.Error(), "凭码无效或已失效"; got != want {
		t.Fatalf("对外文案 = %q, want %q", got, want)
	}
}

func TestVerifyCodeReturnsProjectAndItems(t *testing.T) {
	db := openCollectDB(t)
	p := seedProject(t, db, "官网改版项目")
	seedLink(t, db, p.ProjectId, "ABCDEFGH", time.Now().Add(time.Hour), models.LinkStatusEnabled)
	first := seedItem(t, db, p.ProjectId, "营业执照", checklistmodels.StatusPending, 1)
	second := seedItem(t, db, p.ProjectId, "法人身份证", checklistmodels.StatusCollected, 2)

	res, err := VerifyCode(db, "ABCDEFGH", time.Now())
	if err != nil {
		t.Fatalf("VerifyCode: %v", err)
	}
	if res.ProjectId != p.ProjectId || res.ProjectName != "官网改版项目" {
		t.Fatalf("项目回执 = %+v", res)
	}
	if len(res.Items) != 2 {
		t.Fatalf("清单项数 = %d, want 2", len(res.Items))
	}
	if res.Items[0].ItemId != first.Id || res.Items[0].ItemName != "营业执照" ||
		res.Items[0].Status != checklistmodels.StatusPending {
		t.Fatalf("第 1 项回执 = %+v", res.Items[0])
	}
	if res.Items[1].ItemId != second.Id || res.Items[1].Status != checklistmodels.StatusCollected {
		t.Fatalf("第 2 项回执 = %+v", res.Items[1])
	}
}

// 钉子组 4：上传归档联动清单项状态置「已收集」。
func TestUploadForCodeArchivesAndMarksCollected(t *testing.T) {
	db := openCollectDB(t)
	root := t.TempDir()
	p := seedProject(t, db, "官网项目")
	seedLink(t, db, p.ProjectId, "ABCDEFGH", time.Now().Add(time.Hour), models.LinkStatusEnabled)
	item := seedItem(t, db, p.ProjectId, "营业执照", checklistmodels.StatusPending, 1)

	fh := makeFileHeader(t, "营业执照.jpg", []byte("fake-jpeg-bytes"))
	if err := UploadForCode(db, "ABCDEFGH", item.Id, fh, root, time.Now()); err != nil {
		t.Fatalf("UploadForCode: %v", err)
	}

	var got checklistmodels.ChecklistItem
	if err := db.First(&got, item.Id).Error; err != nil {
		t.Fatalf("read back item: %v", err)
	}
	if got.Status != checklistmodels.StatusCollected {
		t.Fatalf("清单项状态 = %q, want %q", got.Status, checklistmodels.StatusCollected)
	}

	var mf uploadmodels.MaterialFile
	if err := db.Where("checklist_item_id = ?", item.Id).First(&mf).Error; err != nil {
		t.Fatalf("material_file 未落行: %v", err)
	}
	if mf.Channel != uploadmodels.ChannelCollect {
		t.Fatalf("Channel = %q, want collect", mf.Channel)
	}
	// 外发通道无内部操作人（R2 计划裁决）：uploader 与 create_by 均为 0。
	if mf.UploaderId != 0 || mf.CreateBy != 0 {
		t.Fatalf("UploaderId=%d CreateBy=%d, want 0/0（外发通道无内部操作人）", mf.UploaderId, mf.CreateBy)
	}
	if _, err := os.Stat(filepath.Join(root, mf.StoredName)); err != nil {
		t.Fatalf("落盘文件缺失: %v", err)
	}
}

// 钉子组 5：清单项不属于凭码项目 → 与凭码失效同错误，且不落盘、不落行。
func TestUploadForCodeRejectsForeignItem(t *testing.T) {
	db := openCollectDB(t)
	root := t.TempDir()
	mine := seedProject(t, db, "本项目")
	other := seedProject(t, db, "别的项目")
	seedLink(t, db, mine.ProjectId, "ABCDEFGH", time.Now().Add(time.Hour), models.LinkStatusEnabled)
	foreign := seedItem(t, db, other.ProjectId, "他项资料", checklistmodels.StatusPending, 1)

	fh := makeFileHeader(t, "资料.pdf", []byte("fake-pdf"))
	err := UploadForCode(db, "ABCDEFGH", foreign.Id, fh, root, time.Now())
	if !errors.Is(err, ErrInvalidCode) {
		t.Fatalf("错误 = %v, want ErrInvalidCode", err)
	}
	entries, readErr := os.ReadDir(root)
	if readErr != nil && !os.IsNotExist(readErr) {
		t.Fatalf("read dir: %v", readErr)
	}
	if len(entries) != 0 {
		t.Fatalf("拒绝路径不应落盘，目录里有 %d 个文件", len(entries))
	}
	var n int64
	if err := db.Model(&uploadmodels.MaterialFile{}).Where("checklist_item_id = ?", foreign.Id).Count(&n).Error; err != nil {
		t.Fatal(err)
	}
	if n != 0 {
		t.Fatalf("拒绝路径不应写 material_file（%d 行）", n)
	}
}

func TestRevokeLinkDisablesAndRefusesRepeat(t *testing.T) {
	db := openCollectDB(t)
	p := seedProject(t, db, "官网项目")
	link := seedLink(t, db, p.ProjectId, "ABCDEFGH", time.Now().Add(time.Hour), models.LinkStatusEnabled)

	if err := RevokeLink(db, link.Id, 2, nil); err != nil {
		t.Fatalf("RevokeLink: %v", err)
	}
	var got models.CollectLink
	if err := db.First(&got, link.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.LinkStatusRevoked {
		t.Fatalf("Status = %d, want %d", got.Status, models.LinkStatusRevoked)
	}
	if got.UpdateBy != 2 {
		t.Fatalf("UpdateBy = %d, want 2", got.UpdateBy)
	}
	// 再撤销：已撤销的链接按不存在处理
	if err := RevokeLink(db, link.Id, 2, nil); !errors.Is(err, ErrLinkNotFound) {
		t.Fatalf("重复撤销错误 = %v, want ErrLinkNotFound", err)
	}
}
