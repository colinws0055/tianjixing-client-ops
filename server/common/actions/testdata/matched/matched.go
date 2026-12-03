// Package matched is mismatch with the pair corrected: the control that
// shows mismatch fails for the pairing, not for how it is built.
//
// Uses the SysJob pair from app/jobs — the same pairing its router already
// registers via actions.Create, so the control mirrors real usage.
package matched

import (
	"tianjixing/client-ops/app/jobs/models"
	jobdto "tianjixing/client-ops/app/jobs/service/dto"
	"tianjixing/client-ops/common/actions"
)

var _ = actions.Create[models.SysJob, jobdto.SysJobControl]
