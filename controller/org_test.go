package controller

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"github.com/QuantumNous/new-api/service/authz"

	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func putUserOrganization(t *testing.T, userID int, body string) *httptest.ResponseRecorder {
	t.Helper()
	return putUserOrganizationAs(t, 1, common.RoleRootUser, userID, body)
}

func putUserOrganizationAs(
	t *testing.T,
	actorID int,
	role int,
	userID int,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/user/"+strconv.Itoa(userID)+"/org", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(userID)}}
	c.Set("id", actorID)
	c.Set("username", "operator")
	c.Set("role", role)
	SetUserOrganization(c)
	return response
}

func TestQuotaAllocationChainEnforcesRemainingQuota(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}, &model.QuotaAllocation{}))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)

	user := &model.User{
		Username: "team-member",
		Password: "password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		AffCode:  "quota-aff",
		TeamId:   int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 10000, 1, "initial budget"))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 6000, 1, ""))
	require.NoError(t, model.GrantMemberQuota(int(team.Id), int(user.Id), 2500, 1, ""))

	var reloadedDepartment model.Department
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.EqualValues(t, 6000, reloadedDepartment.QuotaAllocated)
	var reloadedTeam model.Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 6000, reloadedTeam.QuotaAllocated)
	assert.EqualValues(t, 2500, reloadedTeam.QuotaGranted)
	var reloadedUser model.User
	require.NoError(t, db.First(&reloadedUser, user.Id).Error)
	assert.Equal(t, 2500, reloadedUser.Quota)

	require.ErrorIs(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 5000, 1, ""), model.ErrDepartmentQuotaExhaust)
	require.ErrorIs(t, model.GrantMemberQuota(int(team.Id), int(user.Id), 4000, 1, ""), model.ErrTeamQuotaExhaust)

	var allocationCount int64
	require.NoError(t, db.Model(&model.QuotaAllocation{}).Count(&allocationCount).Error)
	assert.EqualValues(t, 3, allocationCount)
}

func TestQuotaAllOperationsZeroTheRemainder(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}, &model.QuotaAllocation{}))

	department := model.Department{Name: "all-department"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "all-team"}
	require.NoError(t, db.Create(&team).Error)
	user := &model.User{
		Username: "all-member",
		Password: "password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		AffCode:  "all-aff",
		TeamId:   int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	// An odd amount cannot be expressed as whole cents, so the console relies on
	// the server-side "all" path to reach an exact zero.
	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 10001, 1, ""))

	applied, err := model.AllocateTeamQuotaAll(int(department.Id), int(team.Id), 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 10001, applied)
	var dept model.Department
	require.NoError(t, db.First(&dept, department.Id).Error)
	assert.EqualValues(t, 0, dept.QuotaBudget-dept.QuotaAllocated-dept.QuotaUsed)

	applied, err = model.GrantMemberQuotaAll(int(team.Id), int(user.Id), 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 10001, applied)
	var grantedTeam model.Team
	require.NoError(t, db.First(&grantedTeam, team.Id).Error)
	assert.EqualValues(t, 0, grantedTeam.QuotaAllocated-grantedTeam.QuotaGranted-grantedTeam.QuotaUsed)

	applied, err = model.RevokeMemberQuotaAll(int(team.Id), int(user.Id), 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 10001, applied)
	var revokedUser model.User
	require.NoError(t, db.First(&revokedUser, user.Id).Error)
	assert.Equal(t, 0, revokedUser.Quota)

	applied, err = model.RevokeTeamQuotaAll(int(department.Id), int(team.Id), 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 10001, applied)
	require.NoError(t, db.First(&dept, department.Id).Error)
	assert.EqualValues(t, 0, dept.QuotaAllocated)
	assert.EqualValues(t, 10001, dept.QuotaBudget)

	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 777, 1, ""))
	applied, err = model.SetDepartmentBudgetAll(int(department.Id), 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 777, applied)
	require.NoError(t, db.First(&dept, department.Id).Error)
	assert.EqualValues(t, 0, dept.QuotaBudget-dept.QuotaAllocated-dept.QuotaUsed)
}

func TestQuotaBatchOperationsApplyToSelectedMembers(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}, &model.QuotaAllocation{}))

	department := model.Department{Name: "batch-department"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "batch-team"}
	require.NoError(t, db.Create(&team).Error)
	otherTeam := model.Team{DepartmentId: int(department.Id), Name: "other-team"}
	require.NoError(t, db.Create(&otherTeam).Error)

	members := make([]*model.User, 0, 2)
	for i := range 2 {
		member := &model.User{
			Username: fmt.Sprintf("batch-member-%d", i),
			Password: "password",
			Role:     common.RoleCommonUser,
			Status:   common.UserStatusEnabled,
			AffCode:  fmt.Sprintf("batch-aff-%d", i),
			TeamId:   int(team.Id),
		}
		require.NoError(t, db.Create(member).Error)
		members = append(members, member)
	}
	outsider := &model.User{
		Username: "batch-outsider", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "batch-outsider",
		TeamId: int(otherTeam.Id),
	}
	require.NoError(t, db.Create(outsider).Error)

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 10000, 1, ""))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 6000, 1, ""))

	ids := []int{int(members[0].Id), int(members[1].Id)}
	total, err := model.GrantMemberQuotaBatch(int(team.Id), ids, 1000, 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 2000, total)

	// A batch is atomic: one member outside the team rolls the whole grant back.
	_, err = model.GrantMemberQuotaBatch(int(team.Id), append(ids, int(outsider.Id)), 500, 1, "")
	require.ErrorIs(t, err, model.ErrQuotaUserNotTeamMember)
	_, err = model.GrantMemberQuotaBatch(int(team.Id), nil, 500, 1, "")
	require.ErrorIs(t, err, model.ErrQuotaSelectionEmpty)
	_, err = model.GrantMemberQuotaBatch(int(team.Id), ids, 2100, 1, "")
	require.ErrorIs(t, err, model.ErrTeamQuotaExhaust)

	var reloadedTeam model.Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 2000, reloadedTeam.QuotaGranted)
	for _, member := range members {
		var reloaded model.User
		require.NoError(t, db.First(&reloaded, member.Id).Error)
		assert.Equal(t, 1000, reloaded.Quota)
	}

	total, err = model.RevokeMemberQuotaBatch(int(team.Id), ids, 400, 1, "")
	require.NoError(t, err)
	assert.EqualValues(t, 800, total)
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 1200, reloadedTeam.QuotaGranted)

	// Revoking more than the members can cover leaves every wallet untouched.
	_, err = model.RevokeMemberQuotaBatch(int(team.Id), ids, 700, 1, "")
	require.ErrorIs(t, err, model.ErrMemberQuotaInsufficient)
	for _, member := range members {
		var reloaded model.User
		require.NoError(t, db.First(&reloaded, member.Id).Error)
		assert.Equal(t, 600, reloaded.Quota)
	}

	teamParams := gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	body := fmt.Sprintf(`{"user_ids":["%d","%d"],"amount":100}`, members[0].Id, members[1].Id)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuotaBatch, teamParams, 1, common.RoleRootUser, body)))
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuotaBatch, teamParams, 1, common.RoleRootUser, `{"user_ids":["abc"],"amount":100}`)))
}

func searchOrganizationUsers(t *testing.T, query string) []*model.User {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/user/search?"+query, nil)
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	SearchUsers(c)
	require.Equal(t, http.StatusOK, recorder.Code)
	var payload struct {
		Data struct {
			Items []*model.User `json:"items"`
		} `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	return payload.Data.Items
}

func TestDepartmentManagerOrganizationPlacementScope(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}))

	research := model.Department{Name: "research"}
	require.NoError(t, db.Create(&research).Error)
	sales := model.Department{Name: "sales"}
	require.NoError(t, db.Create(&sales).Error)
	alpha := model.Team{DepartmentId: int(research.Id), Name: "alpha"}
	require.NoError(t, db.Create(&alpha).Error)
	beta := model.Team{DepartmentId: int(research.Id), Name: "beta"}
	require.NoError(t, db.Create(&beta).Error)

	manager := &model.User{
		Username: "placement-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "place-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	otherManager := &model.User{
		Username: "placement-peer", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "place-peer",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	lead := &model.User{
		Username: "placement-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "place-lead",
		OrgLevel: "team_lead", DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	member := &model.User{
		Username: "placement-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "place-member",
		DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	outsider := &model.User{
		Username: "placement-outsider", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "place-out",
		DepartmentId: int(sales.Id),
	}
	for _, user := range []*model.User{manager, otherManager, lead, member, outsider} {
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, authz.Init(db))

	require.True(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(member.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":%d}`, research.Id, beta.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(member.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":0}`, sales.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(member.Id),
		fmt.Sprintf(`{"org_level":"dept_manager","department_id":%d,"team_id":0}`, research.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(manager.Id),
		fmt.Sprintf(`{"org_level":"dept_manager","department_id":%d,"team_id":0}`, research.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(otherManager.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":0}`, research.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(lead.Id), common.RoleCommonUser, int(member.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":%d}`, research.Id, beta.Id))))
	require.False(t, quotaHandlerSucceeded(t, putUserOrganizationAs(t, int(manager.Id), common.RoleCommonUser, int(outsider.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":0}`, research.Id))))
}

func TestSearchUsersFiltersByExplicitDepartmentAndTeamIncludingUnassigned(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}))

	research := model.Department{Name: "research"}
	require.NoError(t, db.Create(&research).Error)
	alpha := model.Team{DepartmentId: int(research.Id), Name: "alpha"}
	require.NoError(t, db.Create(&alpha).Error)

	users := []*model.User{
		{Username: "in-team", DepartmentId: int(research.Id), TeamId: int(alpha.Id), AffCode: "a1"},
		{Username: "in-department", DepartmentId: int(research.Id), AffCode: "a2"},
		{Username: "no-department", AffCode: "a3"},
	}
	for _, user := range users {
		user.Password = "password"
		user.Status = common.UserStatusEnabled
		user.Role = common.RoleCommonUser
		require.NoError(t, db.Create(user).Error)
	}

	inTeam := searchOrganizationUsers(t, "keyword=&department_id=1&team_id=1")
	require.Len(t, inTeam, 1)
	assert.Equal(t, "in-team", inTeam[0].Username)

	withoutTeam := searchOrganizationUsers(t, "keyword=&department_id=1&team_id=0")
	require.Len(t, withoutTeam, 1)
	assert.Equal(t, "in-department", withoutTeam[0].Username)

	withoutDepartment := searchOrganizationUsers(t, "keyword=&department_id=0")
	require.Len(t, withoutDepartment, 1)
	assert.Equal(t, "no-department", withoutDepartment[0].Username)
}

func TestQuotaRevocationRestoresDepartmentBalance(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)
	user := &model.User{
		Username: "revoke-member",
		Password: "password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		AffCode:  "revoke-aff",
		TeamId:   int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 10000, 1, ""))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 4000, 1, ""))
	require.NoError(t, model.GrantMemberQuota(int(team.Id), int(user.Id), 1000, 1, ""))

	// A team can only return quota that has not been granted to members.
	require.ErrorIs(t,
		model.RevokeTeamQuota(int(department.Id), int(team.Id), 3500, 1, ""),
		model.ErrTeamQuotaGrantedLower)
	require.NoError(t, model.RevokeTeamQuota(int(department.Id), int(team.Id), 2000, 1, ""))

	// Member revocation is bounded by the current wallet balance.
	require.ErrorIs(t,
		model.RevokeMemberQuota(int(team.Id), int(user.Id), 1500, 1, ""),
		model.ErrMemberQuotaInsufficient)
	require.NoError(t, model.RevokeMemberQuota(int(team.Id), int(user.Id), 400, 1, ""))

	var reloadedDepartment model.Department
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.EqualValues(t, 2000, reloadedDepartment.QuotaAllocated)

	var reloadedTeam model.Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 2000, reloadedTeam.QuotaAllocated)
	assert.EqualValues(t, 600, reloadedTeam.QuotaGranted)

	var reloadedUser model.User
	require.NoError(t, db.First(&reloadedUser, user.Id).Error)
	assert.Equal(t, 600, reloadedUser.Quota)

	var revokedAmounts []int64
	require.NoError(t, db.Model(&model.QuotaAllocation{}).
		Where("amount < 0").Order("id asc").Pluck("amount", &revokedAmounts).Error)
	assert.Equal(t, []int64{-2000, -400}, revokedAmounts)
}

func postQuotaHandler(
	t *testing.T,
	handler gin.HandlerFunc,
	params gin.Params,
	userID int,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	return postQuotaHandlerAs(t, handler, params, userID, common.RoleCommonUser, body)
}

func postQuotaHandlerAs(
	t *testing.T,
	handler gin.HandlerFunc,
	params gin.Params,
	userID int,
	role int,
	body string,
) *httptest.ResponseRecorder {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/api/organization/quotas", strings.NewReader(body))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = params
	c.Set("id", userID)
	c.Set("role", role)
	handler(c)
	return recorder
}

func quotaHandlerSucceeded(t *testing.T, recorder *httptest.ResponseRecorder) bool {
	t.Helper()
	var payload struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	return payload.Success
}

func TestQuotaAllocationFollowsRoleLevels(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)

	manager := &model.User{
		Username: "dept-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "dept-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(department.Id),
	}
	lead := &model.User{
		Username: "team-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "team-lead",
		OrgLevel: "team_lead", DepartmentId: int(department.Id), TeamId: int(team.Id),
	}
	member := &model.User{
		Username: "team-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "team-member",
		TeamId: int(team.Id),
	}
	for _, user := range []*model.User{manager, lead, member} {
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, authz.Init(db))

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 1000, 1, ""))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 600, 1, ""))

	// A team lead only sees the team and its members, not the parent budget.
	leadOverview := quotaOverviewFor(t, int(lead.Id), common.RoleCommonUser)
	require.Len(t, leadOverview, 1)
	assert.False(t, leadOverview[0].QuotaVisible)
	assert.Zero(t, leadOverview[0].QuotaBudget)
	assert.Zero(t, leadOverview[0].QuotaRemaining)
	require.Len(t, leadOverview[0].Teams, 1)
	assert.True(t, leadOverview[0].Teams[0].CanManageMembers)

	// A department manager still sees the department's own budget.
	managerOverview := quotaOverviewFor(t, int(manager.Id), common.RoleCommonUser)
	require.Len(t, managerOverview, 1)
	assert.True(t, managerOverview[0].QuotaVisible)
	assert.EqualValues(t, 1000, managerOverview[0].QuotaBudget)

	teamParams := gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	memberParams := gin.Params{
		{Key: "id", Value: strconv.Itoa(int(team.Id))},
		{Key: "userId", Value: strconv.Itoa(int(member.Id))},
	}

	// Team leads cannot move department quota into their own team.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, AllocateTeamQuota, teamParams, int(lead.Id), `{"amount":100}`)))
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, RevokeTeamQuota, teamParams, int(lead.Id), `{"amount":100}`)))

	// Department managers cannot grant quota to members directly.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, GrantMemberQuota, memberParams, int(manager.Id), `{"amount":100}`)))

	// Department managers allocate team quota; team leads grant member quota.
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, AllocateTeamQuota, teamParams, int(manager.Id), `{"amount":100}`)))
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, GrantMemberQuota, memberParams, int(lead.Id), `{"amount":100}`)))

	var reloadedTeam model.Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 700, reloadedTeam.QuotaAllocated)
	assert.EqualValues(t, 100, reloadedTeam.QuotaGranted)

	var reloadedMember model.User
	require.NoError(t, db.First(&reloadedMember, member.Id).Error)
	assert.Equal(t, 100, reloadedMember.Quota)
}

func quotaOverviewFor(t *testing.T, userID, role int) []quotaDepartmentResponse {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/organization/quotas/", nil)
	c.Set("id", userID)
	c.Set("role", role)
	GetQuotaAllocationOverview(c)
	var payload struct {
		Success bool                      `json:"success"`
		Data    []quotaDepartmentResponse `json:"data"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	require.True(t, payload.Success, recorder.Body.String())
	return payload.Data
}

func TestQuotaAllocationRootOverridesLeaders(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)

	manager := &model.User{
		Username: "fallback-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "fb-manager",
		OrgLevel: "dept_manager", DepartmentId: int(department.Id),
	}
	lead := &model.User{
		Username: "fallback-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "fb-lead",
		OrgLevel: "team_lead", DepartmentId: int(department.Id), TeamId: int(team.Id),
	}
	member := &model.User{
		Username: "fallback-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "fb-member",
		TeamId: int(team.Id),
	}
	root := &model.User{
		Username: "fallback-root", Password: "password", Role: common.RoleRootUser,
		Status: common.UserStatusEnabled, AffCode: "fb-root",
	}
	admin := &model.User{
		Username: "fallback-admin", Password: "password", Role: common.RoleAdminUser,
		Status: common.UserStatusEnabled, AffCode: "fb-admin",
	}
	for _, user := range []*model.User{manager, lead, member, root, admin} {
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, authz.Init(db))

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 1000, 1, ""))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 600, 1, ""))

	teamParams := gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	memberParams := gin.Params{
		{Key: "id", Value: strconv.Itoa(int(team.Id))},
		{Key: "userId", Value: strconv.Itoa(int(member.Id))},
	}

	// The root super administrator outranks the chart and may allocate at every
	// level even while a manager and a lead are present.
	overview := quotaOverviewFor(t, int(root.Id), common.RoleRootUser)
	require.Len(t, overview, 1)
	assert.True(t, overview[0].CanSetBudget)
	assert.True(t, overview[0].CanManageTeams)
	require.Len(t, overview[0].Teams, 1)
	assert.True(t, overview[0].Teams[0].CanManageMembers)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, AllocateTeamQuota, teamParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuota, memberParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))

	// A plain admin keeps following the chart and cannot skip a present manager.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, AllocateTeamQuota, teamParams, int(admin.Id), common.RoleAdminUser, `{"amount":100}`)))

	// Without a manager, the admin takes over the department.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", manager.Id).
		Update("status", common.UserStatusDisabled).Error)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, AllocateTeamQuota, teamParams, int(admin.Id), common.RoleAdminUser, `{"amount":100}`)))
	// The team still has a lead, so member quota stays with that lead.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuota, memberParams, int(admin.Id), common.RoleAdminUser, `{"amount":100}`)))

	// Without a lead either, the admin covers member quota as well.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", lead.Id).
		Update("status", common.UserStatusDisabled).Error)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuota, memberParams, int(admin.Id), common.RoleAdminUser, `{"amount":100}`)))

	// A present manager takes over the missing lead again.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", manager.Id).
		Update("status", common.UserStatusEnabled).Error)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, GrantMemberQuota, memberParams, int(manager.Id), `{"amount":100}`)))
}

func getUserAs(t *testing.T, targetID, actorID, role int) bool {
	t.Helper()
	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodGet, "/api/user/"+strconv.Itoa(targetID), nil)
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(targetID)}}
	c.Set("id", actorID)
	c.Set("role", role)
	GetUser(c)
	var payload struct {
		Success bool `json:"success"`
	}
	require.NoError(t, common.Unmarshal(recorder.Body.Bytes(), &payload))
	return payload.Success
}

func TestGetUserAllowsSameRoleInsideOrganizationScope(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}))

	research := model.Department{Name: "research"}
	require.NoError(t, db.Create(&research).Error)
	sales := model.Department{Name: "sales"}
	require.NoError(t, db.Create(&sales).Error)
	alpha := model.Team{DepartmentId: int(research.Id), Name: "alpha"}
	require.NoError(t, db.Create(&alpha).Error)
	beta := model.Team{DepartmentId: int(research.Id), Name: "beta"}
	require.NoError(t, db.Create(&beta).Error)

	manager := &model.User{
		Username: "scope-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "scope-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	lead := &model.User{
		Username: "scope-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "scope-lead",
		OrgLevel: "team_lead", DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	member := &model.User{
		Username: "scope-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "scope-member",
		DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	otherMember := &model.User{
		Username: "other-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "other-member",
		DepartmentId: int(research.Id), TeamId: int(beta.Id),
	}
	outsider := &model.User{
		Username: "sales-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, AffCode: "sales-member",
		DepartmentId: int(sales.Id),
	}
	adminTarget := &model.User{
		Username: "admin-target", Password: "password", Role: common.RoleAdminUser,
		Status: common.UserStatusEnabled, AffCode: "admin-target",
		DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	for _, user := range []*model.User{manager, lead, member, otherMember, outsider, adminTarget} {
		require.NoError(t, db.Create(user).Error)
	}
	require.NoError(t, authz.Init(db))

	assert.True(t, getUserAs(t, int(member.Id), int(manager.Id), common.RoleCommonUser))
	assert.True(t, getUserAs(t, int(otherMember.Id), int(manager.Id), common.RoleCommonUser))
	assert.False(t, getUserAs(t, int(outsider.Id), int(manager.Id), common.RoleCommonUser))
	assert.False(t, getUserAs(t, int(adminTarget.Id), int(manager.Id), common.RoleCommonUser))

	assert.True(t, getUserAs(t, int(member.Id), int(lead.Id), common.RoleCommonUser))
	assert.False(t, getUserAs(t, int(otherMember.Id), int(lead.Id), common.RoleCommonUser))
}

func TestDisablingTeamInvalidatesCompiledOrgPolicy(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{},
		&model.CasbinRule{}, &model.AuthzRole{}, &model.UserRole{},
	))
	require.NoError(t, authz.Init(db))

	department := model.Department{Name: "research", Status: model.OrgStatusEnabled, PolicyVersion: 1}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{
		DepartmentId:  int(department.Id),
		Name:          "alpha",
		Status:        model.OrgStatusEnabled,
		PolicyVersion: 1,
	}
	require.NoError(t, db.Create(&team).Error)
	user := &model.User{
		Username:     "policy-member",
		Password:     "password",
		Role:         common.RoleCommonUser,
		Status:       common.UserStatusEnabled,
		AffCode:      "policy-aff",
		DepartmentId: int(department.Id),
		TeamId:       int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	policy, err := authz.CompileOrgPolicy(user.Id, nil)
	require.NoError(t, err)
	assert.Equal(t, model.ComposeOrgVersion(1, 1), policy.Version)

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/organization/teams/"+strconv.Itoa(int(team.Id))+"/status", strings.NewReader(`{"status":0}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	SetTeamStatus(c)
	require.Equal(t, http.StatusOK, response.Code)

	_, err = authz.CompileOrgPolicy(user.Id, nil)
	require.ErrorIs(t, err, authz.ErrOrgUnitDisabled)
	assert.NotEqual(t, policy.Version, authz.LiveOrgVersion(user.Id))
}
