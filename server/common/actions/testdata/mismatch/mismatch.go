// Package mismatch pairs a model with another model's request, which must
// not compile. TestGenericActionsRefuseAMismatchedPair builds it and expects
// the build to fail; testdata keeps it out of ./... .
//
// SysJobControl's ToModel returns *jobs.models.SysJob, so pairing it with
// app/admin's SysUser fails the record[T] constraint.
package mismatch

import (
	adminmodels "tianjixing/client-ops/app/admin/models"
	jobdto "tianjixing/client-ops/app/jobs/service/dto"
	"tianjixing/client-ops/common/actions"
)

var _ = actions.Create[adminmodels.SysUser, jobdto.SysJobControl]
