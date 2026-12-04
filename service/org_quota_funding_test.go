package service

import (
	"testing"

	"github.com/QuantumNous/new-api/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOrgQuotaFundingPreConsumeSettleRefund covers the funding adapter the
// billing session uses when an inheriting member spends from a team or
// department pool instead of its own wallet.
func TestOrgQuotaFundingPreConsumeSettleRefund(t *testing.T) {
	require.NoError(t, model.DB.AutoMigrate(&model.Department{}, &model.Team{}))

	t.Run("department pool", func(t *testing.T) {
		department := model.Department{Name: "funding-department", QuotaBudget: 1000, QuotaAllocated: 100, QuotaUsed: 50}
		require.NoError(t, model.DB.Create(&department).Error)
		t.Cleanup(func() { require.NoError(t, model.DB.Unscoped().Delete(&department).Error) })

		funding := NewOrgQuotaFunding(model.OrgQuotaPool{Scope: model.OrgQuotaPoolScopeDepartment, ScopeId: int(department.Id), Available: 850})
		require.Equal(t, BillingSourceOrgQuota, funding.Source())

		require.NoError(t, funding.PreConsume(200))
		remaining, err := model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 650, remaining)

		require.ErrorIs(t, funding.PreConsume(1000), ErrInsufficientOrgQuota)
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 650, remaining, "a rejected reservation writes nothing")

		require.NoError(t, funding.Settle(50))
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 600, remaining)

		require.NoError(t, funding.Refund())
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 850, remaining, "refund returns the reservation and the settled difference")

		// A settlement larger than the remaining budget must still be recorded
		// so the pool reports debt instead of dropping the charge.
		overdraft := NewOrgQuotaFunding(model.OrgQuotaPool{Scope: model.OrgQuotaPoolScopeDepartment, ScopeId: int(department.Id)})
		require.NoError(t, overdraft.Settle(900))
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, -50, remaining)
		require.NoError(t, overdraft.Refund())
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeDepartment, int(department.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 850, remaining, "refunding an overdrawn settlement restores the pool")
	})

	t.Run("team pool", func(t *testing.T) {
		department := model.Department{Name: "funding-team-department", QuotaBudget: 1000}
		require.NoError(t, model.DB.Create(&department).Error)
		t.Cleanup(func() { require.NoError(t, model.DB.Unscoped().Delete(&department).Error) })
		team := model.Team{DepartmentId: int(department.Id), Name: "funding-team", QuotaAllocated: 500, QuotaGranted: 100, QuotaUsed: 100}
		require.NoError(t, model.DB.Create(&team).Error)
		t.Cleanup(func() { require.NoError(t, model.DB.Unscoped().Delete(&team).Error) })

		funding := NewOrgQuotaFunding(model.OrgQuotaPool{Scope: model.OrgQuotaPoolScopeTeam, ScopeId: int(team.Id), Available: 300})
		require.NoError(t, funding.PreConsume(300))
		remaining, err := model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeTeam, int(team.Id))
		require.NoError(t, err)
		assert.Zero(t, remaining)

		require.ErrorIs(t, funding.PreConsume(1), ErrInsufficientOrgQuota)
		require.NoError(t, funding.Refund())
		remaining, err = model.GetOrgQuotaPoolRemaining(model.OrgQuotaPoolScopeTeam, int(team.Id))
		require.NoError(t, err)
		assert.EqualValues(t, 300, remaining)
	})
}
