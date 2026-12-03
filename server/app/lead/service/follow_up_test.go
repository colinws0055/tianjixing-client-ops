package service

import (
	"testing"
	"time"

	"gorm.io/gorm"

	"tianjixing/client-ops/app/lead/models"
)

func seedFollowUp(t *testing.T, db *gorm.DB, leadId int, content string, created time.Time) {
	t.Helper()
	f := models.LeadFollowUp{LeadId: leadId, Content: content}
	f.CreatedAt = created
	if err := db.Create(&f).Error; err != nil {
		t.Fatalf("seed follow-up: %v", err)
	}
}

func TestListFollowUpsRespectsScope(t *testing.T) {
	db := openDedupeDB(t, "TestListFollowUpsRespectsScope")
	inScope := seedLead(t, db, "范围内公司", "13200000001")
	outScope := seedLead(t, db, "范围外公司", "13200000002")
	if err := db.Model(&inScope).Update("create_by", 7).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Model(&outScope).Update("create_by", 99).Error; err != nil {
		t.Fatal(err)
	}
	seedFollowUp(t, db, inScope.LeadId, "范围内跟进", statsBase)
	seedFollowUp(t, db, outScope.LeadId, "范围外跟进", statsBase)
	scope := func(q *gorm.DB) *gorm.DB { return q.Where("create_by = ?", 7) }

	got, err := ListFollowUps(db, inScope.LeadId, scope)
	if err != nil || len(got) != 1 || got[0].Content != "范围内跟进" {
		t.Fatalf("in-scope follow-ups = %+v, err %v", got, err)
	}
	got, err = ListFollowUps(db, outScope.LeadId, scope)
	if err != nil || len(got) != 0 {
		t.Errorf("out-of-scope follow-ups leaked = %+v, err %v", got, err)
	}
}

func TestListFollowUpsOrdersByCreatedAsc(t *testing.T) {
	db := openDedupeDB(t, "TestListFollowUpsOrdersByCreatedAsc")
	l := seedLead(t, db, "排序公司", "13200000003")
	seedFollowUp(t, db, l.LeadId, "第三", statsBase.Add(3*time.Hour))
	seedFollowUp(t, db, l.LeadId, "第一", statsBase)
	seedFollowUp(t, db, l.LeadId, "第二", statsBase.Add(time.Hour))

	got, err := ListFollowUps(db, l.LeadId, nil)
	if err != nil || len(got) != 3 {
		t.Fatalf("follow-ups = %+v, err %v", got, err)
	}
	want := []string{"第一", "第二", "第三"}
	for i, w := range want {
		if got[i].Content != w {
			t.Errorf("index %d = %q, want %q", i, got[i].Content, w)
		}
	}
}
