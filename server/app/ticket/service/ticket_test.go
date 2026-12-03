package service

import (
	"errors"
	"testing"
	"time"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
	"gorm.io/gorm/logger"

	"tianjixing/client-ops/app/ticket/models"
)

func openTicketDB(t *testing.T) *gorm.DB {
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
	if err := db.AutoMigrate(&models.Ticket{}, &models.TicketComment{}); err != nil {
		t.Fatalf("automigrate: %v", err)
	}
	return db
}

func ticketAllowAll(db *gorm.DB) *gorm.DB { return db }

func insertTicket(t *testing.T, db *gorm.DB, customerId int, status string) models.Ticket {
	t.Helper()
	row := models.Ticket{CustomerId: customerId, Title: "测试工单", Content: "问题描述", Channel: models.ChannelInternal, Status: status}
	if err := db.Create(&row).Error; err != nil {
		t.Fatalf("insert ticket: %v", err)
	}
	return row
}

// 状态机只允许「待处理→处理中→已关闭」相邻前进；跳跃、回退、自反与未知状态均拒绝。
func TestCanTransitOnlyAdjacentForward(t *testing.T) {
	tests := []struct {
		from, to string
		want     bool
	}{
		{models.StatusPending, models.StatusProcessing, true},
		{models.StatusProcessing, models.StatusClosed, true},
		{models.StatusPending, models.StatusClosed, false},
		{models.StatusProcessing, models.StatusPending, false},
		{models.StatusClosed, models.StatusProcessing, false},
		{models.StatusPending, models.StatusPending, false},
		{"未知", models.StatusProcessing, false},
	}
	for _, tt := range tests {
		if got := CanTransit(tt.from, tt.to); got != tt.want {
			t.Errorf("CanTransit(%q, %q) = %v, want %v", tt.from, tt.to, got, tt.want)
		}
	}
}

func TestTransitionSuccessAndRejected(t *testing.T) {
	db := openTicketDB(t)
	row := insertTicket(t, db, 1, models.StatusPending)

	if err := Transition(db, row.Id, models.StatusClosed, 7, ticketAllowAll); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("待处理→已关闭应拒绝跳跃，得到 %v", err)
	}
	if err := Transition(db, row.Id, models.StatusProcessing, 7, ticketAllowAll); err != nil {
		t.Fatalf("待处理→处理中应成功：%v", err)
	}
	if err := Transition(db, row.Id, models.StatusPending, 7, ticketAllowAll); !errors.Is(err, ErrIllegalTransition) {
		t.Fatalf("处理中→待处理应拒绝回退，得到 %v", err)
	}
	if err := Transition(db, row.Id, models.StatusClosed, 8, ticketAllowAll); err != nil {
		t.Fatalf("处理中→已关闭应成功：%v", err)
	}
	var got models.Ticket
	if err := db.First(&got, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.Status != models.StatusClosed || got.UpdateBy != 8 {
		t.Fatalf("流转后状态/更新人不符：status=%q updateBy=%d", got.Status, got.UpdateBy)
	}
}

func TestTransitionNotFoundOrOutOfScope(t *testing.T) {
	db := openTicketDB(t)
	row := insertTicket(t, db, 1, models.StatusPending)
	if err := Transition(db, row.Id, models.StatusProcessing, 7, CustomerScope(2)); !errors.Is(err, ErrTicketNotFound) {
		t.Fatalf("客户范围外流转应返回 ErrTicketNotFound，得到 %v", err)
	}
	if err := Transition(db, 99999, models.StatusProcessing, 7, ticketAllowAll); !errors.Is(err, ErrTicketNotFound) {
		t.Fatalf("不存在工单应返回 ErrTicketNotFound，得到 %v", err)
	}
}

// 已关闭工单对内部备注和客户评论都拒绝，且不落下任何评论行。
func TestAddCommentRejectsClosedForInternalAndCustomer(t *testing.T) {
	db := openTicketDB(t)
	row := insertTicket(t, db, 1, models.StatusClosed)
	comments := []models.TicketComment{
		{AuthorType: models.AuthorInternal, AuthorId: 7, Content: "内部备注"},
		{AuthorType: models.AuthorCustomer, AuthorId: 1001, Content: "客户追问"},
	}
	for i := range comments {
		scope := ticketAllowAll
		if comments[i].AuthorType == models.AuthorCustomer {
			scope = CustomerScope(1)
		}
		if err := AddComment(db, row.Id, &comments[i], scope); !errors.Is(err, ErrTicketClosed) {
			t.Fatalf("%s 评论已关闭工单应返回 ErrTicketClosed，得到 %v", comments[i].AuthorType, err)
		}
	}
	var count int64
	if err := db.Model(&models.TicketComment{}).Count(&count).Error; err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("已关闭工单不应落评论，实际 %d 行", count)
	}
}

func TestCreateTicketInternalChannelAndDefaultStatus(t *testing.T) {
	db := openTicketDB(t)
	row := models.Ticket{CustomerId: 1, ProjectId: 2, Title: "内部代建", Content: "电话反馈", Channel: models.ChannelInternal, Status: models.StatusClosed}
	if err := CreateTicket(db, &row, 7); err != nil {
		t.Fatalf("CreateTicket: %v", err)
	}
	if row.Channel != models.ChannelInternal || row.Status != models.StatusPending || row.CreateBy != 7 || row.UpdateBy != 7 {
		t.Fatalf("内部代建落库字段不符：%+v", row)
	}
}

// create_by 命名空间（R4-0 移交项）：internal 通道 create_by 为内部用户 ID；
// miniapp 通道的调用方传入的是客户联系人 ID——它与内部用户共用同一 int
// 列空间，落库前必须归零，防止客户联系人 ID 冒充内部用户身份参与
// actions.Permission 的数据权限联表。
func TestCreateTicketMiniappChannelZeroesCreateBy(t *testing.T) {
	db := openTicketDB(t)
	row := models.Ticket{CustomerId: 5, Title: "小程序工单", Content: "问题描述", Channel: models.ChannelMiniapp}
	if err := CreateTicket(db, &row, 1001); err != nil {
		t.Fatalf("CreateTicket: %v", err)
	}
	if row.CreateBy != 0 || row.UpdateBy != 0 {
		t.Fatalf("miniapp 通道 create_by/update_by 应为 0（客户联系人 ID 不落内部用户命名空间），实际 %+v", row)
	}
	if row.Status != models.StatusPending {
		t.Fatalf("miniapp 通道初始状态 = %q, want 待处理", row.Status)
	}
	var stored models.Ticket
	if err := db.First(&stored, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if stored.CreateBy != 0 || stored.UpdateBy != 0 {
		t.Fatalf("miniapp 通道落库 create_by/update_by = %d/%d, want 0/0", stored.CreateBy, stored.UpdateBy)
	}
}

// 时间线按创建时间升序，同刻按 Id 升序兜底，而非按插入倒序或仅按 Id。
func TestGetTicketTimelineAscending(t *testing.T) {
	db := openTicketDB(t)
	row := insertTicket(t, db, 1, models.StatusProcessing)
	base := time.Date(2026, 11, 15, 10, 0, 0, 0, time.UTC)
	for _, item := range []struct {
		content string
		at      time.Time
	}{
		{"较晚", base.Add(time.Hour)},
		{"同刻A", base},
		{"较早", base.Add(-time.Hour)},
		{"同刻B", base},
	} {
		comment := models.TicketComment{TicketId: row.Id, AuthorType: models.AuthorInternal, AuthorId: 7, Content: item.content}
		comment.CreatedAt = item.at
		if err := db.Create(&comment).Error; err != nil {
			t.Fatal(err)
		}
	}
	detail, err := GetTicket(db, row.Id, ticketAllowAll)
	if err != nil {
		t.Fatalf("GetTicket: %v", err)
	}
	want := []string{"较早", "同刻A", "同刻B", "较晚"}
	if len(detail.Comments) != len(want) {
		t.Fatalf("评论数 = %d, want %d", len(detail.Comments), len(want))
	}
	for i := range want {
		if detail.Comments[i].Content != want[i] {
			t.Errorf("时间线[%d] = %q, want %q", i, detail.Comments[i].Content, want[i])
		}
	}
}

func TestAssignUpdatesAssignee(t *testing.T) {
	db := openTicketDB(t)
	row := insertTicket(t, db, 1, models.StatusPending)
	if err := Assign(db, row.Id, 9, 7, ticketAllowAll); err != nil {
		t.Fatalf("Assign: %v", err)
	}
	var got models.Ticket
	if err := db.First(&got, row.Id).Error; err != nil {
		t.Fatal(err)
	}
	if got.Assignee != 9 || got.UpdateBy != 7 {
		t.Fatalf("指派后 assignee=%d updateBy=%d, want 9/7", got.Assignee, got.UpdateBy)
	}
}
