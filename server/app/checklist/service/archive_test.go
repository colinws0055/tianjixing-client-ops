package service

import (
	"bytes"
	"errors"
	"fmt"
	"mime/multipart"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"tianjixing/client-ops/app/checklist/models"
	uploadmodels "tianjixing/client-ops/app/upload/models"
	uploadservice "tianjixing/client-ops/app/upload/service"
)

// makeFileHeader 用真实的 multipart 编解码构造 *multipart.FileHeader。
// 做法与 app/upload/service/storage_test.go 的同名助手一致：Size/Filename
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

// rootEntries 列出落盘目录里的文件名（做法同 app/upload/service/storage_test.go），
// 用于断言拒绝路径与回滚补偿路径没有留下任何东西。
func rootEntries(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(root)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		t.Fatalf("read dir: %v", err)
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		names = append(names, e.Name())
	}
	return names
}

// insertMaterial 直接落一行素材元数据，归属由用例指定。连带清理的用例
// 用它而非 ArchiveFile：清理行为不应依赖归档路径先正常工作。
func insertMaterial(t *testing.T, db *gorm.DB, itemId int, stored string) uploadmodels.MaterialFile {
	t.Helper()
	mf := uploadmodels.MaterialFile{
		ChecklistItemId: itemId,
		OriginalName:    "直接插入.pdf",
		StoredName:      stored,
		Size:            1,
		Channel:         uploadmodels.ChannelInternal,
		UploaderId:      1,
	}
	mf.CreateBy = 1
	if err := db.Create(&mf).Error; err != nil {
		t.Fatalf("insert material: %v", err)
	}
	return mf
}

// countFiles 统计某清单项名下的 material_file 物理行数（Unscoped：连软删
// 行也计入——连带清理的契约是不留任何孤儿素材）。
func countFiles(t *testing.T, db *gorm.DB, itemId int) int64 {
	t.Helper()
	var n int64
	if err := db.Unscoped().Model(&uploadmodels.MaterialFile{}).
		Where("checklist_item_id = ?", itemId).Count(&n).Error; err != nil {
		t.Fatalf("count material_file: %v", err)
	}
	return n
}

// openArchiveDBWithoutMaterial 打开只迁移清单两张表、缺 material_file 的库：
// 归档事务在插 material_file 时必然失败，用来钉住「落盘成功而事务失败」
// 的回滚补偿路径。
func openArchiveDBWithoutMaterial(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.ChecklistTemplateItem{}, &models.ChecklistItem{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

// 归档事务首条查询带 FOR UPDATE 行锁，锁贯穿落盘全程。
//
// sqlite 不支持行级锁：glebarez/sqlite 方言在构建 SQL 时静默丢弃 FOR 子句
// （sqlite.go 的 "FOR" 分支对 clause.Locking 直接 return），无法在测试库里
// 验证真实阻塞，改为在查询回调里检查语句的 Clauses——子句在方言构建之前
// 就已挂上，与方言无关，能证明 ArchiveFile 确实申请了行锁。MySQL 上的预期
// 行为（审查 Important 1 的两种时序）：
//   - 归档进行中并发 DeleteItem：DELETE 阻塞至归档事务提交，DeleteItem 的
//     连带清理随后能看到已提交的素材行并清掉，不再产出孤儿素材；
//   - 反向时序（DeleteItem 先提交）：行锁读直接落空，返回 ErrItemNotFound，
//     连盘都不落（TestArchiveFileRejectsUnknownItem 钉住该语义）。
func TestArchiveFileFirstLocksItemRow(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileFirstLocksItemRow")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	var locked bool
	if err := db.Callback().Query().After("gorm").Register("capture_for_update", func(tx *gorm.DB) {
		if _, ok := tx.Statement.Dest.(*models.ChecklistItem); !ok {
			return
		}
		if c, ok := tx.Statement.Clauses["FOR"]; ok {
			if l, ok := c.Expression.(clause.Locking); ok && l.Strength == "UPDATE" {
				locked = true
			}
		}
	}); err != nil {
		t.Fatalf("register callback: %v", err)
	}

	root := t.TempDir()
	fh := makeFileHeader(t, "客户提供资料.pdf", []byte("%PDF-1.7 fake"))
	if err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 1); err != nil {
		t.Fatalf("ArchiveFile: %v", err)
	}
	if !locked {
		t.Fatal("归档事务对清单项的查询未带 FOR UPDATE 行锁子句")
	}
}

// 归档把「未收集」置为「已收集」。
func TestArchiveFileMarksPendingCollected(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileMarksPendingCollected")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	root := t.TempDir()
	fh := makeFileHeader(t, "客户提供资料.pdf", []byte("%PDF-1.7 fake"))
	if err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 7); err != nil {
		t.Fatalf("ArchiveFile: %v", err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusCollected {
		t.Fatalf("归档后状态 = %s, want 已收集", got)
	}
}

// 三个起点都归到「已收集」：未收集→已收集、已收集→已收集、
// 已确认→回落已收集（重传更正，需重新确认）。
func TestArchiveFileReuploadFallsBackToCollected(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileReuploadFallsBackToCollected")
	pending := insertItem(t, db, 1, "未收集项", models.StatusPending, 1, 1)
	collected := insertItem(t, db, 1, "已收集项", models.StatusCollected, 2, 1)
	confirmed := insertItem(t, db, 1, "已确认项", models.StatusConfirmed, 3, 1)

	root := t.TempDir()
	for _, it := range []models.ChecklistItem{pending, collected, confirmed} {
		fh := makeFileHeader(t, "重传资料.pdf", []byte("%PDF-1.7 fake"))
		if err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 1); err != nil {
			t.Fatalf("ArchiveFile(%s): %v", it.ItemName, err)
		}
		if got := itemStatus(t, db, it.Id); got != models.StatusCollected {
			t.Errorf("「%s」归档后状态 = %s, want 已收集", it.ItemName, got)
		}
	}
}

// material_file 记录通道、上传者、原始名、落盘名与大小，落盘文件内容可读回。
func TestArchiveFileRecordsMaterialRow(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileRecordsMaterialRow")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	root := t.TempDir()
	content := []byte("%PDF-1.7 fake content")
	fh := makeFileHeader(t, "客户提供资料.pdf", content)
	if err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 7); err != nil {
		t.Fatalf("ArchiveFile: %v", err)
	}

	var mf uploadmodels.MaterialFile
	if err := db.Where("checklist_item_id = ?", it.Id).First(&mf).Error; err != nil {
		t.Fatalf("material_file 行不存在: %v", err)
	}
	if mf.OriginalName != "客户提供资料.pdf" {
		t.Errorf("originalName = %q, want 客户提供资料.pdf", mf.OriginalName)
	}
	if mf.Channel != uploadmodels.ChannelInternal {
		t.Errorf("channel = %q, want internal", mf.Channel)
	}
	if mf.UploaderId != 7 {
		t.Errorf("uploaderId = %d, want 7", mf.UploaderId)
	}
	if mf.Size != int64(len(content)) {
		t.Errorf("size = %d, want %d", mf.Size, len(content))
	}
	re := regexp.MustCompile(`^[0-9a-f-]{36}\.pdf$`)
	if !re.MatchString(mf.StoredName) {
		t.Errorf("storedName %q 不匹配 UUID+扩展名", mf.StoredName)
	}
	// internal 通道的上传者即内部用户：框架审计列 CreateBy 与业务列同源。
	if mf.CreateBy != 7 {
		t.Errorf("createBy = %d, want 7", mf.CreateBy)
	}

	got, err := os.ReadFile(filepath.Join(root, mf.StoredName))
	if err != nil {
		t.Fatalf("落盘文件不存在: %v", err)
	}
	if !bytes.Equal(got, content) {
		t.Errorf("读回内容不一致: %d 字节", len(got))
	}
}

// 清单项不存在：拒绝且不落盘、不落库。
func TestArchiveFileRejectsUnknownItem(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileRejectsUnknownItem")
	root := t.TempDir()

	fh := makeFileHeader(t, "资料.jpg", []byte("x"))
	err := ArchiveFile(db, 99999, fh, root, uploadmodels.ChannelInternal, 1)
	if !errors.Is(err, ErrItemNotFound) {
		t.Fatalf("不存在的清单项应返回 ErrItemNotFound，得到 %v", err)
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("拒绝路径仍落盘了文件: %v", got)
	}
	if n := countFiles(t, db, 99999); n != 0 {
		t.Errorf("拒绝路径仍落了 %d 行 material_file", n)
	}
}

// 落盘失败（白名单外扩展名）：状态不变、不落库、目录干净。
func TestArchiveFileSaveFailureKeepsStatus(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileSaveFailureKeepsStatus")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	root := t.TempDir()
	fh := makeFileHeader(t, "工具.exe", []byte("x"))
	err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 1)
	if !errors.Is(err, uploadservice.ErrExtensionNotAllowed) {
		t.Fatalf("白名单外扩展名应返回 ErrExtensionNotAllowed，得到 %v", err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusPending {
		t.Fatalf("落盘失败后状态被改动：%s", got)
	}
	if n := countFiles(t, db, it.Id); n != 0 {
		t.Errorf("落盘失败仍落了 %d 行 material_file", n)
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("落盘失败仍留下文件: %v", got)
	}
}

// 落盘成功而事务失败（插 material_file 出错）：回滚补偿删除已落盘文件，
// 状态不变，目录与表都不留痕迹。
func TestArchiveFileTxFailureCleansFile(t *testing.T) {
	// 库里故意不建 material_file：归档事务插行时必然失败。
	db := openArchiveDBWithoutMaterial(t, "TestArchiveFileTxFailureCleansFile")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	root := t.TempDir()
	fh := makeFileHeader(t, "客户提供资料.pdf", []byte("%PDF-1.7 fake"))
	err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 1)
	if err == nil {
		t.Fatal("插 material_file 失败仍返回成功")
	}
	// 清单项本身存在：错误应来自落库一步，而不是误报成清单项不存在。
	if errors.Is(err, ErrItemNotFound) {
		t.Fatalf("清单项存在，不应误报为不存在：%v", err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusPending {
		t.Fatalf("事务失败后状态被改动：%s", got)
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("回滚补偿后仍留下落盘文件: %v", got)
	}
}

// 删除清单项连带清理其 material_file 行；无关清单项的素材不受影响。
func TestDeleteItemCascadesMaterialFiles(t *testing.T) {
	db := openChecklistDB(t, "TestDeleteItemCascadesMaterialFiles")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusCollected, 1, 1)
	other := insertItem(t, db, 1, "保留项", models.StatusPending, 2, 1)
	insertMaterial(t, db, it.Id, "a.pdf")
	insertMaterial(t, db, other.Id, "b.pdf")

	if err := DeleteItem(db, it.Id, allowAll, ""); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if n := countFiles(t, db, it.Id); n != 0 {
		t.Errorf("删除清单项后素材仍剩 %d 行", n)
	}
	if n := countFiles(t, db, other.Id); n != 1 {
		t.Errorf("无关清单项的素材被误删（剩 %d 行, want 1）", n)
	}
}

// 清旧插新（项目形态变更）连带清理被删项的 material_file 行；
// 无关项目的素材与新生成的清单项都不受影响。
func TestGenerateForProjectCascadesMaterialFiles(t *testing.T) {
	db := openChecklistDB(t, "TestGenerateForProjectCascadesMaterialFiles")
	seedDefaultTemplates(t, db)
	if _, err := GenerateForProject(db, 1, []string{models.FormWeb}); err != nil {
		t.Fatal(err)
	}
	if _, err := GenerateForProject(db, 2, []string{models.FormWeb}); err != nil {
		t.Fatal(err)
	}

	var items1, items2 []models.ChecklistItem
	if err := db.Where("project_id = ?", 1).Order("id asc").Find(&items1).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Where("project_id = ?", 2).Order("id asc").Find(&items2).Error; err != nil {
		t.Fatal(err)
	}
	if len(items1) == 0 || len(items2) == 0 {
		t.Fatal("模板未生成清单项")
	}
	for _, it := range items1 {
		insertMaterial(t, db, it.Id, "a.pdf")
	}
	for _, it := range items2 {
		insertMaterial(t, db, it.Id, "b.pdf")
	}

	// 项目 1 形态变更触发清旧插新。
	if _, err := GenerateForProject(db, 1, []string{models.FormCloud}); err != nil {
		t.Fatal(err)
	}

	// 被清掉的旧项连带清理素材行。
	for _, it := range items1 {
		if n := countFiles(t, db, it.Id); n != 0 {
			t.Errorf("清旧后清单项 %d 的素材仍剩 %d 行", it.Id, n)
		}
	}
	// 无关项目的素材不动。
	for _, it := range items2 {
		if n := countFiles(t, db, it.Id); n != 1 {
			t.Errorf("项目 2 清单项 %d 的素材被误删（剩 %d 行, want 1）", it.Id, n)
		}
	}
	// 新生成的清单项不携带任何素材行。
	var fresh []models.ChecklistItem
	if err := db.Where("project_id = ?", 1).Order("id asc").Find(&fresh).Error; err != nil {
		t.Fatal(err)
	}
	if len(fresh) != len(formTemplateNames(models.FormCloud)) {
		t.Fatalf("重生成的清单项数 = %d, want %d", len(fresh), len(formTemplateNames(models.FormCloud)))
	}
	for _, it := range fresh {
		if n := countFiles(t, db, it.Id); n != 0 {
			t.Errorf("新清单项 %d 不应带素材行，剩 %d 行", it.Id, n)
		}
	}
}

// 原始文件名超出 255 字符：拒绝、不落盘、不落库、状态不变，错误类别化
// 且不回显原始文件名；恰好 255 字符（列宽边界）不受字节膨胀误伤。
func TestArchiveFileRejectsTooLongName(t *testing.T) {
	db := openChecklistDB(t, "TestArchiveFileRejectsTooLongName")
	it := insertItem(t, db, 1, "域名（及实名信息）", models.StatusPending, 1, 1)

	root := t.TempDir()
	longName := strings.Repeat("名", 256) + ".pdf" // 260 字符 > 255
	fh := makeFileHeader(t, longName, []byte("x"))
	err := ArchiveFile(db, it.Id, fh, root, uploadmodels.ChannelInternal, 1)
	if !errors.Is(err, ErrOriginalNameTooLong) {
		t.Fatalf("超长文件名应返回 ErrOriginalNameTooLong，得到 %v", err)
	}
	if strings.Contains(err.Error(), longName) {
		t.Errorf("错误文案回显了原始文件名：%v", err)
	}
	if got := itemStatus(t, db, it.Id); got != models.StatusPending {
		t.Fatalf("被拒后状态被改动：%s", got)
	}
	if n := countFiles(t, db, it.Id); n != 0 {
		t.Errorf("被拒仍落了 %d 行 material_file", n)
	}
	if got := rootEntries(t, root); len(got) != 0 {
		t.Errorf("被拒仍落盘了文件: %v", got)
	}

	// 恰好 255 字符（含扩展名）：放行——VARCHAR(255) 按字符计。
	okName := strings.Repeat("名", 251) + ".pdf" // 255 字符
	fh2 := makeFileHeader(t, okName, []byte("x"))
	if err := ArchiveFile(db, it.Id, fh2, root, uploadmodels.ChannelInternal, 1); err != nil {
		t.Fatalf("255 字符的文件名不应被拒：%v", err)
	}
	var mf uploadmodels.MaterialFile
	if err := db.Where("checklist_item_id = ?", it.Id).First(&mf).Error; err != nil {
		t.Fatalf("255 字符文件名应正常落库: %v", err)
	}
	if got := len([]rune(mf.OriginalName)); got != 255 {
		t.Errorf("落库的 originalName 字符数 = %d, want 255", got)
	}
}

// ===== 最终审查修复 1：删除清单项/形态变更连带清理盘上文件 =====

// writeMaterialFile 在 root 下落一个假素材文件并返回文件名。
func writeMaterialFile(t *testing.T, root, name string) {
	t.Helper()
	if err := os.MkdirAll(root, 0o750); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(filepath.Join(root, name), []byte("fake"), 0o640); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

// DeleteItem 连带清理盘上文件：素材行删除且事务提交后，uploads/ 下对应
// 文件一并消失；无关项的文件不动。
func TestDeleteItemRemovesDiskFiles(t *testing.T) {
	db := openChecklistDB(t, "TestDeleteItemRemovesDiskFiles")
	it := insertItem(t, db, 1, "待删项", models.StatusCollected, 1, 1)
	other := insertItem(t, db, 1, "保留项", models.StatusPending, 2, 1)
	insertMaterial(t, db, it.Id, "11111111-1111-1111-1111-111111111111.pdf")
	insertMaterial(t, db, other.Id, "22222222-2222-2222-2222-222222222222.pdf")

	root := t.TempDir()
	writeMaterialFile(t, root, "11111111-1111-1111-1111-111111111111.pdf")
	writeMaterialFile(t, root, "22222222-2222-2222-2222-222222222222.pdf")

	if err := DeleteItem(db, it.Id, allowAll, root); err != nil {
		t.Fatalf("DeleteItem: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "11111111-1111-1111-1111-111111111111.pdf")); !os.IsNotExist(err) {
		t.Errorf("被删项的落盘文件应被清理（stat err = %v）", err)
	}
	if _, err := os.Stat(filepath.Join(root, "22222222-2222-2222-2222-222222222222.pdf")); err != nil {
		t.Errorf("保留项的落盘文件不应被动：%v", err)
	}
}

// 清理幂等：material_file 行在而盘上文件已不存在（人工清理过/异机迁移），
// 删除照常成功，不因 os.Remove 落空报错。
func TestDeleteItemToleratesMissingDiskFiles(t *testing.T) {
	db := openChecklistDB(t, "TestDeleteItemToleratesMissingDiskFiles")
	it := insertItem(t, db, 1, "行在文件缺", models.StatusCollected, 1, 1)
	insertMaterial(t, db, it.Id, "gone.pdf")

	// root 目录存在但 gone.pdf 从未落盘。
	if err := DeleteItem(db, it.Id, allowAll, t.TempDir()); err != nil {
		t.Fatalf("文件已不存在时删除应照常成功：%v", err)
	}
	if n := countFiles(t, db, it.Id); n != 0 {
		t.Errorf("素材行应已清，剩 %d 行", n)
	}
}

// GenerateForProject 清旧路径带回被删文件名单：形态变更后名单里是被清
// 旧项的全部 storedName，调用方据此清盘。
func TestGenerateForProjectReturnsPurgedFileNames(t *testing.T) {
	db := openChecklistDB(t, "TestGenerateForProjectReturnsPurgedFileNames")
	seedDefaultTemplates(t, db)
	if _, err := GenerateForProject(db, 1, []string{models.FormWeb}); err != nil {
		t.Fatal(err)
	}
	var items []models.ChecklistItem
	if err := db.Where("project_id = ?", 1).Find(&items).Error; err != nil {
		t.Fatal(err)
	}
	for _, it := range items {
		insertMaterial(t, db, it.Id, fmt.Sprintf("old-%d.pdf", it.Id))
	}

	purged, err := GenerateForProject(db, 1, []string{models.FormCloud})
	if err != nil {
		t.Fatal(err)
	}
	if len(purged) != len(items) {
		t.Fatalf("purged 名单长度 = %d, want %d（全部被清旧项的素材）", len(purged), len(items))
	}
	got := map[string]bool{}
	for _, n := range purged {
		got[n] = true
	}
	for _, it := range items {
		if !got[fmt.Sprintf("old-%d.pdf", it.Id)] {
			t.Errorf("purged 名单缺少 %s", fmt.Sprintf("old-%d.pdf", it.Id))
		}
	}
}

// RemoveMaterialFiles 容错路径：文件不存在不报错（幂等）、名单为空与
// root 为空直接跳过。删失败无法在不引钩子的前提下注入，由上一用例与
// os.IsNotExist 分支共同覆盖容错面。
func TestRemoveMaterialFilesIsIdempotent(t *testing.T) {
	root := t.TempDir()
	writeMaterialFile(t, root, "a.pdf")
	// 第二次删除：文件已不存在，不应 panic 或报错（函数无返回值，跑通即证）。
	RemoveMaterialFiles(root, []string{"a.pdf"})
	RemoveMaterialFiles(root, []string{"a.pdf"})
	RemoveMaterialFiles(root, nil)
	RemoveMaterialFiles("", []string{"a.pdf"})
	if _, err := os.Stat(filepath.Join(root, "a.pdf")); !os.IsNotExist(err) {
		t.Errorf("a.pdf 应已被删除（stat err = %v）", err)
	}
}
