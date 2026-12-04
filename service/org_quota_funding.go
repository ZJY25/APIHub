package service

import (
	"errors"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
)

// ErrInsufficientOrgQuota is returned when the shared pool a member inherits
// from cannot cover the pre-consume amount. BillingSession maps it to
// ErrorCodeInsufficientOrgQuota so the caller can tell an exhausted department
// budget apart from an empty wallet.
var ErrInsufficientOrgQuota = errors.New("org quota insufficient")

// OrgQuotaFunding spends from the team or department pool a member inherits.
// The member wallet is never touched, matching the single-gate rule: the pool
// is the only limit for inheriting members.
type OrgQuotaFunding struct {
	scope    string
	scopeId  int
	consumed int64
}

func NewOrgQuotaFunding(pool model.OrgQuotaPool) *OrgQuotaFunding {
	return &OrgQuotaFunding{scope: pool.Scope, scopeId: pool.ScopeId}
}

func (f *OrgQuotaFunding) Source() string { return BillingSourceOrgQuota }

func (f *OrgQuotaFunding) PreConsume(amount int) error {
	if amount <= 0 {
		return nil
	}
	reserved, err := model.TryReserveOrgQuota(f.scope, f.scopeId, int64(amount))
	if err != nil {
		return err
	}
	if !reserved {
		return ErrInsufficientOrgQuota
	}
	f.consumed += int64(amount)
	return nil
}

// Settle applies the difference between the actual and the pre-consumed amount.
// A positive delta may exceed what is left in the pool; the pool then records
// debt rather than dropping the charge, so the ledger stays consistent with the
// reported usage.
func (f *OrgQuotaFunding) Settle(delta int) error {
	if delta == 0 {
		return nil
	}
	if delta > 0 {
		f.consumed += int64(delta)
		if remaining, err := model.GetOrgQuotaPoolRemaining(f.scope, f.scopeId); err == nil && remaining < int64(delta) {
			common.SysLog(common.LogText("org quota pool %s:%d overspent on settlement: remaining %d, extra %d",
				f.scope, f.scopeId, remaining, delta))
		}
	}
	return model.AdjustOrgQuotaUsed(f.scope, f.scopeId, int64(delta))
}

func (f *OrgQuotaFunding) Refund() error {
	if f.consumed <= 0 {
		return nil
	}
	return model.AdjustOrgQuotaUsed(f.scope, f.scopeId, -f.consumed)
}
