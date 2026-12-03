package dto

import (
	"errors"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/go-admin-team/go-admin-core/v2/sdk/api"

	"tianjixing/client-ops/app/project/models"
	"tianjixing/client-ops/common/dto"
)

// RepoInfoSearch 列表筛选：按所属项目精确筛选，分页。
type RepoInfoSearch struct {
	dto.Pagination `search:"-"`
	ProjectId      int `form:"projectId" search:"type:exact;column:project_id;table:repo_info"`
}

func (m *RepoInfoSearch) GetNeedSearch() interface{} {
	return *m
}

func (m *RepoInfoSearch) Bind(ctx *gin.Context) error {
	log := api.GetRequestLogger(ctx)
	err := ctx.ShouldBind(m)
	if err != nil {
		log.Errorf("Bind error: %s", err)
	}
	return err
}

// RepoInfoControl 仓库新建与编辑请求。
type RepoInfoControl struct {
	RepoId    int    `json:"repoId"`
	ProjectId int    `json:"projectId"`
	RepoUrl   string `json:"repoUrl"`
	Branch    string `json:"branch"`
	Remark    string `json:"remark"`
}

func (s *RepoInfoControl) Bind(ctx *gin.Context) error {
	return ctx.ShouldBind(s)
}

// ToModel 去除首尾空白并转为模型；仓库地址必填。
func (s *RepoInfoControl) ToModel() (*models.RepoInfo, error) {
	if strings.TrimSpace(s.RepoUrl) == "" {
		return nil, errors.New("仓库地址必填")
	}
	return &models.RepoInfo{
		RepoId:    s.RepoId,
		ProjectId: s.ProjectId,
		RepoUrl:   strings.TrimSpace(s.RepoUrl),
		Branch:    strings.TrimSpace(s.Branch),
		Remark:    strings.TrimSpace(s.Remark),
	}, nil
}

type RepoInfoById struct {
	dto.ObjectById
}
