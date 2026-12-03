package service

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/go-admin-team/go-admin-core/v2/sdk/config"
	"gorm.io/gorm"

	"tianjixing/client-ops/app/project/models"
	dto "tianjixing/client-ops/app/project/service/dto"
	"tianjixing/client-ops/common/actions"
	cdto "tianjixing/client-ops/common/dto"
)

// openRepoDB 打开独立内存库，仅迁移仓库登记表。
func openRepoDB(t *testing.T, name string) *gorm.DB {
	t.Helper()
	db, err := gorm.Open(sqlite.Open("file:"+name+"?mode=memory&cache=shared"), &gorm.Config{})
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	if err := db.AutoMigrate(&models.RepoInfo{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	// 内存库在连接关闭后即消失，单连接保证整个用例看到同一份数据。
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)
	return db
}

// listRepos 按 projectId 筛选，走与通用 Index 相同的 MakeCondition 与分页。
func listRepos(t *testing.T, db *gorm.DB, projectId int, scope func(*gorm.DB) *gorm.DB) []models.RepoInfo {
	t.Helper()
	req := dto.RepoInfoSearch{ProjectId: projectId}
	req.PageIndex, req.PageSize = 1, 10
	var list []models.RepoInfo
	err := db.Model(&models.RepoInfo{}).Scopes(
		cdto.MakeCondition(req.GetNeedSearch()),
		cdto.Paginate(req.GetPageSize(), req.GetPageIndex()),
		scope,
	).Find(&list).Error
	if err != nil {
		t.Fatalf("list repo_info: %v", err)
	}
	return list
}

// 增、按 projectId 筛选、改、删往返。
//
// projectId 不做存在性校验：仓库登记只依赖前端从项目详情进入，与 customerId 的处理一致，
// 因此下面用一个并不存在于 project 表的 projectId 写入，也应照常落库。
func TestRepoInfoRoundTrip(t *testing.T) {
	db := openRepoDB(t, "TestRepoInfoRoundTrip")
	allow := func(d *gorm.DB) *gorm.DB { return d }

	a := &models.RepoInfo{ProjectId: 1, RepoUrl: "https://example.com/a.git", Branch: "main", Remark: "前端"}
	b := &models.RepoInfo{ProjectId: 1, RepoUrl: "https://example.com/b.git", Branch: "dev"}
	c := &models.RepoInfo{ProjectId: 2, RepoUrl: "https://example.com/c.git", Branch: "main"}
	for _, r := range []*models.RepoInfo{a, b, c} {
		if err := db.Create(r).Error; err != nil {
			t.Fatalf("insert repo: %v", err)
		}
	}

	if got := listRepos(t, db, 1, allow); len(got) != 2 {
		t.Fatalf("projectId=1 应有 2 条，得到 %d", len(got))
	}
	if got := listRepos(t, db, 2, allow); len(got) != 1 || got[0].RepoUrl != c.RepoUrl {
		t.Fatalf("projectId=2 筛选结果不对：%+v", got)
	}

	if err := db.Model(&models.RepoInfo{}).Scopes(allow).
		Where("repo_id = ?", a.RepoId).
		Updates(map[string]any{"branch": "release"}).Error; err != nil {
		t.Fatal(err)
	}
	var got models.RepoInfo
	if err := db.First(&got, a.RepoId).Error; err != nil {
		t.Fatal(err)
	}
	if got.Branch != "release" {
		t.Fatalf("改后分支 = %s, want release", got.Branch)
	}

	if err := db.Where("repo_id = ?", b.RepoId).Delete(&models.RepoInfo{}).Error; err != nil {
		t.Fatal(err)
	}
	if rest := listRepos(t, db, 1, allow); len(rest) != 1 || rest[0].RepoId != a.RepoId {
		t.Fatalf("删除后 projectId=1 应只剩 a，得到 %+v", rest)
	}
}

// 「本人」范围只能看到本人登记的仓库，与项目列表的数据权限语义一致。
func TestRepoInfoSelfScopeFiltersOthers(t *testing.T) {
	db := openRepoDB(t, "TestRepoInfoSelfScopeFiltersOthers")
	other := models.RepoInfo{ProjectId: 1, RepoUrl: "https://example.com/other.git"}
	other.CreateBy = 2
	if err := db.Create(&other).Error; err != nil {
		t.Fatal(err)
	}
	own := models.RepoInfo{ProjectId: 1, RepoUrl: "https://example.com/own.git"}
	own.CreateBy = 1
	if err := db.Create(&own).Error; err != nil {
		t.Fatal(err)
	}

	prev := config.ApplicationConfig.EnableDP
	config.ApplicationConfig.EnableDP = true
	t.Cleanup(func() { config.ApplicationConfig.EnableDP = prev })
	scope := actions.Permission("repo_info", &actions.DataPermission{DataScope: actions.DataScopeSelf, UserId: 1})
	got := listRepos(t, db, 1, scope)
	if len(got) != 1 || got[0].RepoId != own.RepoId {
		t.Fatalf("本人范围应只见本人仓库，得到 %+v", got)
	}
}
