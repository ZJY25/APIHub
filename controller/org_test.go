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

func TestSetUserOrganizationKeepsUserGroupUnchanged(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(&model.Department{}, &model.Team{}, &model.Option{}))
	require.NoError(t, authz.Init(db))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)

	user := &model.User{
		Username:    "org-member",
		Password:    "password",
		Role:        common.RoleCommonUser,
		Status:      common.UserStatusEnabled,
		Group:       "default",
		AuthVersion: 1,
		AffCode:     "org-aff",
	}
	require.NoError(t, db.Create(user).Error)

	response := putUserOrganization(t, int(user.Id),
		fmt.Sprintf(`{"org_level":"","department_id":%d,"team_id":%d}`, department.Id, team.Id))
	require.Equal(t, http.StatusOK, response.Code)
	var reloaded model.User
	require.NoError(t, db.First(&reloaded, user.Id).Error)
	assert.Equal(t, "default", reloaded.Group)
	assert.Equal(t, int(team.Id), reloaded.TeamId)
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
		Group:    "default",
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
		Status: common.UserStatusEnabled, Group: "default", AffCode: "place-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	otherManager := &model.User{
		Username: "placement-peer", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "place-peer",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	lead := &model.User{
		Username: "placement-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "place-lead",
		OrgLevel: "team_lead", DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	member := &model.User{
		Username: "placement-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "place-member",
		DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	outsider := &model.User{
		Username: "placement-outsider", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "place-out",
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
		user.Group = "default"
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

func TestProjectQuotaAllocationPreventsOverAllocation(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.Project{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	project := model.Project{Name: "alpha-project", DepartmentId: int(department.Id), Status: model.OrgStatusEnabled}
	require.NoError(t, db.Create(&project).Error)

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 1000, 1, ""))
	require.NoError(t, model.AllocateProjectQuota(int(department.Id), int(project.Id), 600, 1, ""))
	require.ErrorIs(t,
		model.AllocateProjectQuota(int(department.Id), int(project.Id), 500, 1, ""),
		model.ErrDepartmentQuotaExhaust)

	var reloaded model.Project
	require.NoError(t, db.First(&reloaded, project.Id).Error)
	assert.EqualValues(t, 600, reloaded.QuotaBudget)
	var reloadedDepartment model.Department
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.EqualValues(t, 600, reloadedDepartment.QuotaAllocated)
}

func TestQuotaRevocationRestoresDepartmentBalance(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.Project{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)
	project := model.Project{Name: "alpha-project", DepartmentId: int(department.Id), Status: model.OrgStatusEnabled}
	require.NoError(t, db.Create(&project).Error)
	user := &model.User{
		Username: "revoke-member",
		Password: "password",
		Role:     common.RoleCommonUser,
		Status:   common.UserStatusEnabled,
		Group:    "default",
		AffCode:  "revoke-aff",
		TeamId:   int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	require.NoError(t, model.SetDepartmentBudget(int(department.Id), 10000, 1, ""))
	require.NoError(t, model.AllocateTeamQuota(int(department.Id), int(team.Id), 4000, 1, ""))
	require.NoError(t, model.GrantMemberQuota(int(team.Id), int(user.Id), 1000, 1, ""))
	require.NoError(t, model.AllocateProjectQuota(int(department.Id), int(project.Id), 3000, 1, ""))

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

	// Project revocation is bounded by its unspent budget.
	require.ErrorIs(t,
		model.RevokeProjectQuota(int(department.Id), int(project.Id), 3500, 1, ""),
		model.ErrProjectQuotaGrantedLower)
	require.NoError(t, model.RevokeProjectQuota(int(department.Id), int(project.Id), 1000, 1, ""))

	var reloadedDepartment model.Department
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.EqualValues(t, 4000, reloadedDepartment.QuotaAllocated)

	var reloadedTeam model.Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 2000, reloadedTeam.QuotaAllocated)
	assert.EqualValues(t, 600, reloadedTeam.QuotaGranted)

	var reloadedUser model.User
	require.NoError(t, db.First(&reloadedUser, user.Id).Error)
	assert.Equal(t, 600, reloadedUser.Quota)

	var reloadedProject model.Project
	require.NoError(t, db.First(&reloadedProject, project.Id).Error)
	assert.EqualValues(t, 2000, reloadedProject.QuotaBudget)

	var revokedAmounts []int64
	require.NoError(t, db.Model(&model.QuotaAllocation{}).
		Where("amount < 0").Order("id asc").Pluck("amount", &revokedAmounts).Error)
	assert.Equal(t, []int64{-2000, -400, -1000}, revokedAmounts)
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
		&model.Department{}, &model.Team{}, &model.Project{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)
	project := model.Project{Name: "alpha-project", DepartmentId: int(department.Id), Status: model.OrgStatusEnabled}
	require.NoError(t, db.Create(&project).Error)

	manager := &model.User{
		Username: "dept-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "dept-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(department.Id),
	}
	lead := &model.User{
		Username: "team-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "team-lead",
		OrgLevel: "team_lead", DepartmentId: int(department.Id), TeamId: int(team.Id),
	}
	member := &model.User{
		Username: "team-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "team-member",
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
	assert.Empty(t, leadOverview[0].Projects)
	require.Len(t, leadOverview[0].Teams, 1)
	assert.True(t, leadOverview[0].Teams[0].CanManageMembers)

	// A department manager still sees the department's own budget.
	managerOverview := quotaOverviewFor(t, int(manager.Id), common.RoleCommonUser)
	require.Len(t, managerOverview, 1)
	assert.True(t, managerOverview[0].QuotaVisible)
	assert.EqualValues(t, 1000, managerOverview[0].QuotaBudget)

	teamParams := gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	projectParams := gin.Params{{Key: "id", Value: strconv.Itoa(int(project.Id))}}
	memberParams := gin.Params{
		{Key: "id", Value: strconv.Itoa(int(team.Id))},
		{Key: "userId", Value: strconv.Itoa(int(member.Id))},
	}

	// Team leads cannot move department quota into their own team.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, AllocateTeamQuota, teamParams, int(lead.Id), `{"amount":100}`)))
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, RevokeTeamQuota, teamParams, int(lead.Id), `{"amount":100}`)))
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandler(
		t, AllocateProjectQuota, projectParams, int(lead.Id), `{"amount":100}`)))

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

func TestQuotaAllocationFallbackWhenLeadersMissing(t *testing.T) {
	db := setupManageUserTestDB(t)
	require.NoError(t, db.AutoMigrate(
		&model.Department{}, &model.Team{}, &model.Project{}, &model.QuotaAllocation{},
	))

	department := model.Department{Name: "research"}
	require.NoError(t, db.Create(&department).Error)
	team := model.Team{DepartmentId: int(department.Id), Name: "alpha"}
	require.NoError(t, db.Create(&team).Error)

	manager := &model.User{
		Username: "fallback-manager", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "fb-manager",
		OrgLevel: "dept_manager", DepartmentId: int(department.Id),
	}
	lead := &model.User{
		Username: "fallback-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "fb-lead",
		OrgLevel: "team_lead", DepartmentId: int(department.Id), TeamId: int(team.Id),
	}
	member := &model.User{
		Username: "fallback-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "fb-member",
		TeamId: int(team.Id),
	}
	root := &model.User{
		Username: "fallback-root", Password: "password", Role: common.RoleRootUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "fb-root",
	}
	for _, user := range []*model.User{manager, lead, member, root} {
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

	// With an enabled manager and lead, the superuser cannot skip levels.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, AllocateTeamQuota, teamParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))
	overview := quotaOverviewFor(t, int(root.Id), common.RoleRootUser)
	require.Len(t, overview, 1)
	assert.True(t, overview[0].CanSetBudget)
	assert.False(t, overview[0].CanManageTeams)
	require.Len(t, overview[0].Teams, 1)
	assert.False(t, overview[0].Teams[0].CanManageMembers)

	// Without a manager, the superuser takes over the department.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", manager.Id).
		Update("status", common.UserStatusDisabled).Error)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, AllocateTeamQuota, teamParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))
	// The team still has a lead, so member quota stays with that lead.
	require.False(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuota, memberParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))

	// Without a lead either, the superuser covers member quota as well.
	require.NoError(t, db.Model(&model.User{}).Where("id = ?", lead.Id).
		Update("status", common.UserStatusDisabled).Error)
	overview = quotaOverviewFor(t, int(root.Id), common.RoleRootUser)
	require.Len(t, overview, 1)
	assert.True(t, overview[0].CanManageTeams)
	require.Len(t, overview[0].Teams, 1)
	assert.True(t, overview[0].Teams[0].CanManageMembers)
	require.True(t, quotaHandlerSucceeded(t, postQuotaHandlerAs(
		t, GrantMemberQuota, memberParams, int(root.Id), common.RoleRootUser, `{"amount":100}`)))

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
		Status: common.UserStatusEnabled, Group: "default", AffCode: "scope-mgr",
		OrgLevel: "dept_manager", DepartmentId: int(research.Id),
	}
	lead := &model.User{
		Username: "scope-lead", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "scope-lead",
		OrgLevel: "team_lead", DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	member := &model.User{
		Username: "scope-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "scope-member",
		DepartmentId: int(research.Id), TeamId: int(alpha.Id),
	}
	otherMember := &model.User{
		Username: "other-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "other-member",
		DepartmentId: int(research.Id), TeamId: int(beta.Id),
	}
	outsider := &model.User{
		Username: "sales-member", Password: "password", Role: common.RoleCommonUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "sales-member",
		DepartmentId: int(sales.Id),
	}
	adminTarget := &model.User{
		Username: "admin-target", Password: "password", Role: common.RoleAdminUser,
		Status: common.UserStatusEnabled, Group: "default", AffCode: "admin-target",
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
		&model.Department{}, &model.Team{}, &model.Project{}, &model.ProjectMember{},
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
		Group:        "default",
		AffCode:      "policy-aff",
		DepartmentId: int(department.Id),
		TeamId:       int(team.Id),
	}
	require.NoError(t, db.Create(user).Error)

	policy, err := authz.CompileOrgPolicy(user.Id, 0, nil)
	require.NoError(t, err)
	assert.Equal(t, model.ComposeOrgVersion(1, 1, 0), policy.Version)

	response := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(response)
	c.Request = httptest.NewRequest(http.MethodPut, "/api/organization/teams/"+strconv.Itoa(int(team.Id))+"/status", strings.NewReader(`{"status":0}`))
	c.Request.Header.Set("Content-Type", "application/json")
	c.Params = gin.Params{{Key: "id", Value: strconv.Itoa(int(team.Id))}}
	c.Set("id", 1)
	c.Set("role", common.RoleRootUser)
	SetTeamStatus(c)
	require.Equal(t, http.StatusOK, response.Code)

	_, err = authz.CompileOrgPolicy(user.Id, 0, nil)
	require.ErrorIs(t, err, authz.ErrOrgUnitDisabled)
	assert.NotEqual(t, policy.Version, authz.LiveOrgVersion(user.Id, 0))
}
