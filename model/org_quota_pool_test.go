package model

import (
	"os"
	"sync"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/driver/mysql"
	"gorm.io/driver/postgres"
	"gorm.io/gorm"
)

// useOrgQuotaPoolDB swaps the package database for the duration of a test so
// the resolver, which reads through the global handle, can be exercised.
func useOrgQuotaPoolDB(t *testing.T, db *gorm.DB) {
	t.Helper()
	previousDB := DB
	previousType := common.MainDatabaseType()
	DB = db
	common.SetMainDatabaseType(common.DatabaseTypeSQLite)
	t.Cleanup(func() {
		DB = previousDB
		common.SetMainDatabaseType(previousType)
	})
}

type orgQuotaPoolCase struct {
	name string
	// userMode and teamMode drive the inheritance chain under test.
	userMode    string
	teamMode    string
	noTeam      bool
	teamAlloc   int64
	teamGranted int64
	teamUsed    int64
	budget      int64
	wantScope   string
	wantName    string
	wantAvail   int64
	wantErr     error
}

func runOrgQuotaPoolCase(t *testing.T, db *gorm.DB, tc orgQuotaPoolCase) {
	t.Helper()
	for _, table := range []string{"users", "teams", "departments", "quota_allocations"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Department{}, &Team{}, &QuotaAllocation{}, &User{}))
	useOrgQuotaPoolDB(t, db)

	department := Department{Name: "research", QuotaBudget: tc.budget}
	require.NoError(t, db.Create(&department).Error)
	team := Team{
		DepartmentId:   int(department.Id),
		Name:           "alpha",
		AllocationMode: tc.teamMode,
		QuotaAllocated: tc.teamAlloc,
		QuotaGranted:   tc.teamGranted,
		QuotaUsed:      tc.teamUsed,
	}
	require.NoError(t, db.Create(&team).Error)

	user := User{Username: "member", AllocationMode: tc.userMode, DepartmentId: int(department.Id)}
	if !tc.noTeam {
		user.TeamId = int(team.Id)
	}
	require.NoError(t, db.Create(&user).Error)

	pool, err := ResolveOrgQuotaPool(user.Id)
	if tc.wantErr != nil {
		require.ErrorIs(t, err, tc.wantErr)
		return
	}
	require.NoError(t, err)
	if tc.wantScope == "" {
		assert.Nil(t, pool, "a fixed member must be funded by its wallet")
		return
	}
	require.NotNil(t, pool)
	assert.Equal(t, tc.wantScope, pool.Scope)
	assert.Equal(t, tc.wantName, pool.Name)
	assert.EqualValues(t, tc.wantAvail, pool.Available)
}

var orgQuotaPoolCases = []orgQuotaPoolCase{
	{
		name:     "fixed member keeps its wallet",
		userMode: AllocationModeFixed,
		teamMode: AllocationModeFixed,
	},
	{
		name:        "member inherits the team allocation",
		userMode:    AllocationModeInherit,
		teamMode:    AllocationModeFixed,
		teamAlloc:   1000,
		teamGranted: 300,
		teamUsed:    200,
		wantScope:   OrgQuotaPoolScopeTeam,
		wantName:    "alpha",
		wantAvail:   500,
	},
	{
		name:      "team with no allocation refuses inheritance",
		userMode:  AllocationModeInherit,
		teamMode:  AllocationModeFixed,
		teamAlloc: 0,
		wantErr:   ErrOrgQuotaUnconfigured,
	},
	{
		name:      "inheriting team falls back to the department",
		userMode:  AllocationModeInherit,
		teamMode:  AllocationModeInherit,
		budget:    5000,
		teamAlloc: 0,
		wantScope: OrgQuotaPoolScopeDepartment,
		wantName:  "research",
		wantAvail: 5000,
	},
	{
		name:      "member without a team inherits the department",
		userMode:  AllocationModeInherit,
		noTeam:    true,
		budget:    2000,
		wantScope: OrgQuotaPoolScopeDepartment,
		wantName:  "research",
		wantAvail: 2000,
	},
	{
		name:     "department without a budget refuses inheritance",
		userMode: AllocationModeInherit,
		noTeam:   true,
		budget:   0,
		wantErr:  ErrOrgQuotaUnconfigured,
	},
}

func TestResolveOrgQuotaPoolSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:org_quota_pool?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, tc := range orgQuotaPoolCases {
		t.Run(tc.name, func(t *testing.T) {
			runOrgQuotaPoolCase(t, db, tc)
		})
	}
}

func TestResolveOrgQuotaPoolMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	// One representative case is enough here: the schema is what varies per
	// dialect, and the full matrix runs on SQLite.
	runOrgQuotaPoolCase(t, db, orgQuotaPoolCases[1])
	runOrgQuotaPoolCase(t, db, orgQuotaPoolCases[3])
}

func TestResolveOrgQuotaPoolPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runOrgQuotaPoolCase(t, db, orgQuotaPoolCases[1])
	runOrgQuotaPoolCase(t, db, orgQuotaPoolCases[3])
}

// runOrgQuotaReserveCase exercises the atomic reservation, settlement and
// refund primitives against one pool scope. The conditional update is the only
// thing standing between concurrent requests and an overspent pool, so it is
// verified on every supported database.
func runOrgQuotaReserveCase(t *testing.T, db *gorm.DB, scope string) {
	t.Helper()
	for _, table := range []string{"users", "teams", "departments"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Department{}, &Team{}))
	useOrgQuotaPoolDB(t, db)

	// Both scopes start with 400 available: team 500 - 100 granted, department
	// 1000 - 600 allocated.
	department := Department{Name: "research", QuotaBudget: 1000, QuotaAllocated: 600}
	require.NoError(t, db.Create(&department).Error)
	team := Team{DepartmentId: int(department.Id), Name: "alpha", QuotaAllocated: 500, QuotaGranted: 100}
	require.NoError(t, db.Create(&team).Error)

	scopeId := int(department.Id)
	if scope == OrgQuotaPoolScopeTeam {
		scopeId = int(team.Id)
	}

	remaining, err := GetOrgQuotaPoolRemaining(scope, scopeId)
	require.NoError(t, err)
	assert.EqualValues(t, 400, remaining)

	reserved, err := TryReserveOrgQuota(scope, scopeId, 300)
	require.NoError(t, err)
	assert.True(t, reserved)
	remaining, err = GetOrgQuotaPoolRemaining(scope, scopeId)
	require.NoError(t, err)
	assert.EqualValues(t, 100, remaining)

	// An amount beyond what is left is rejected without writing anything.
	reserved, err = TryReserveOrgQuota(scope, scopeId, 101)
	require.NoError(t, err)
	assert.False(t, reserved)
	remaining, err = GetOrgQuotaPoolRemaining(scope, scopeId)
	require.NoError(t, err)
	assert.EqualValues(t, 100, remaining)

	// Settlement charges the actual difference.
	require.NoError(t, AdjustOrgQuotaUsed(scope, scopeId, 20))
	remaining, err = GetOrgQuotaPoolRemaining(scope, scopeId)
	require.NoError(t, err)
	assert.EqualValues(t, 80, remaining)

	// A refund larger than the used counter clamps at zero instead of going negative.
	require.NoError(t, AdjustOrgQuotaUsed(scope, scopeId, -500))
	require.NoError(t, AdjustOrgQuotaUsed(scope, scopeId, -5))
	remaining, err = GetOrgQuotaPoolRemaining(scope, scopeId)
	require.NoError(t, err)
	assert.EqualValues(t, 400, remaining)
}

func TestOrgQuotaReserveSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:org_quota_reserve?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, scope := range []string{OrgQuotaPoolScopeTeam, OrgQuotaPoolScopeDepartment} {
		t.Run(scope, func(t *testing.T) {
			runOrgQuotaReserveCase(t, db, scope)
		})
	}
}

func TestOrgQuotaReserveMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, scope := range []string{OrgQuotaPoolScopeTeam, OrgQuotaPoolScopeDepartment} {
		runOrgQuotaReserveCase(t, db, scope)
	}
}

func TestOrgQuotaReservePostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, scope := range []string{OrgQuotaPoolScopeTeam, OrgQuotaPoolScopeDepartment} {
		runOrgQuotaReserveCase(t, db, scope)
	}
}

// allocationModeFixture creates a department, a fixed team holding an
// allocation, and a fixed member. The department keeps 400 free (1000 - 600)
// and the team keeps 350 un-granted (500 - 150).
type allocationModeFixture struct {
	department Department
	team       Team
	user       User
	token      Token
}

func seedAllocationModeFixture(t *testing.T, db *gorm.DB) allocationModeFixture {
	t.Helper()
	for _, table := range []string{"users", "teams", "departments", "tokens", "quota_allocations"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Department{}, &Team{}, &User{}, &Token{}, &QuotaAllocation{}))
	useOrgQuotaPoolDB(t, db)

	department := Department{Name: "research", QuotaBudget: 1000, QuotaAllocated: 600}
	require.NoError(t, db.Create(&department).Error)
	team := Team{
		DepartmentId:   int(department.Id),
		Name:           "alpha",
		AllocationMode: AllocationModeFixed,
		QuotaAllocated: 500,
		QuotaGranted:   150,
		QuotaUsed:      100,
	}
	require.NoError(t, db.Create(&team).Error)
	user := User{
		Username:       "member",
		DepartmentId:   int(department.Id),
		TeamId:         int(team.Id),
		Quota:          50,
		AllocationMode: AllocationModeFixed,
	}
	require.NoError(t, db.Create(&user).Error)
	token := Token{UserId: user.Id, Key: "sk-mode-test", Name: "key", Status: 1, RemainQuota: 500}
	require.NoError(t, db.Create(&token).Error)

	return allocationModeFixture{department: department, team: team, user: user, token: token}
}

func runTeamAllocationModeCase(t *testing.T, db *gorm.DB) {
	t.Helper()
	fixture := seedAllocationModeFixture(t, db)

	require.NoError(t, SetTeamAllocationMode(int(fixture.team.Id), AllocationModeInherit, 0))

	var team Team
	require.NoError(t, db.First(&team, fixture.team.Id).Error)
	assert.Equal(t, AllocationModeInherit, team.AllocationMode)
	// Only the granted part stays in the team; the consumed part moved up.
	assert.EqualValues(t, 150, team.QuotaAllocated)
	assert.EqualValues(t, 150, team.QuotaGranted)
	assert.EqualValues(t, 0, team.QuotaUsed)

	var department Department
	require.NoError(t, db.First(&department, fixture.department.Id).Error)
	assert.EqualValues(t, 250, department.QuotaAllocated)
	assert.EqualValues(t, 100, department.QuotaUsed)
	assert.EqualValues(t, 650, department.QuotaBudget-department.QuotaAllocated-department.QuotaUsed)

	var ledger QuotaAllocation
	require.NoError(t, db.Where("level = ? AND team_id = ?", QuotaAllocationLevelDepartment, fixture.team.Id).
		Order("id desc").First(&ledger).Error)
	assert.EqualValues(t, -350, ledger.Amount)

	// Switching back only flips the mode; no quota moves automatically.
	require.NoError(t, SetTeamAllocationMode(int(fixture.team.Id), AllocationModeFixed, 0))
	require.NoError(t, db.First(&team, fixture.team.Id).Error)
	assert.Equal(t, AllocationModeFixed, team.AllocationMode)
	assert.EqualValues(t, 150, team.QuotaAllocated)
	require.NoError(t, db.First(&department, fixture.department.Id).Error)
	assert.EqualValues(t, 250, department.QuotaAllocated)

	require.ErrorIs(t, SetTeamAllocationMode(int(fixture.team.Id), "shared", 0), ErrAllocationModeInvalid)
}

func runMemberAllocationModeCase(t *testing.T, db *gorm.DB) {
	t.Helper()
	fixture := seedAllocationModeFixture(t, db)

	require.NoError(t, SetMemberAllocationMode(int(fixture.team.Id), fixture.user.Id, AllocationModeInherit, 0))

	var user User
	require.NoError(t, db.First(&user, fixture.user.Id).Error)
	assert.Equal(t, AllocationModeInherit, user.AllocationMode)
	// The unused grant returns to the team; consumed quota keeps occupying it.
	assert.Zero(t, user.Quota)

	var team Team
	require.NoError(t, db.First(&team, fixture.team.Id).Error)
	assert.EqualValues(t, 100, team.QuotaGranted)

	var ledger QuotaAllocation
	require.NoError(t, db.Where("level = ? AND user_id = ?", QuotaAllocationLevelTeam, fixture.user.Id).
		Order("id desc").First(&ledger).Error)
	assert.EqualValues(t, -50, ledger.Amount)

	// Keys skip the per-key quota gate by default for an inheriting member.
	var token Token
	require.NoError(t, db.First(&token, fixture.token.Id).Error)
	assert.True(t, token.UnlimitedQuota)
	assert.Zero(t, token.RemainQuota)

	// Switching back to fixed stops the inheritance but does not refund quota.
	require.NoError(t, SetMemberAllocationMode(int(fixture.team.Id), fixture.user.Id, AllocationModeFixed, 0))
	require.NoError(t, db.First(&user, fixture.user.Id).Error)
	assert.Equal(t, AllocationModeFixed, user.AllocationMode)
	assert.Zero(t, user.Quota)
}

func TestSetAllocationModeSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:org_quota_mode?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	t.Run("team", func(t *testing.T) { runTeamAllocationModeCase(t, db) })
	t.Run("member", func(t *testing.T) { runMemberAllocationModeCase(t, db) })
}

func TestSetAllocationModeMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runTeamAllocationModeCase(t, db)
	runMemberAllocationModeCase(t, db)
}

func TestSetAllocationModePostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runTeamAllocationModeCase(t, db)
	runMemberAllocationModeCase(t, db)
}

// runOrgQuotaConcurrencyCase fires more reservations than the pool can cover and
// checks that the conditional update admits exactly the affordable ones. This is
// the invariant that keeps concurrent requests from overspending a shared pool.
func runOrgQuotaConcurrencyCase(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, table := range []string{"teams", "departments"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Department{}, &Team{}))
	useOrgQuotaPoolDB(t, db)

	department := Department{Name: "concurrent"}
	require.NoError(t, db.Create(&department).Error)
	team := Team{DepartmentId: int(department.Id), Name: "alpha", QuotaAllocated: 1000}
	require.NoError(t, db.Create(&team).Error)

	const attempts = 20
	const amount = 100
	var wg sync.WaitGroup
	var mu sync.Mutex
	succeeded := 0
	var failure error
	for range attempts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			reserved, err := TryReserveOrgQuota(OrgQuotaPoolScopeTeam, int(team.Id), amount)
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				failure = err
				return
			}
			if reserved {
				succeeded++
			}
		}()
	}
	wg.Wait()

	require.NoError(t, failure)
	assert.Equal(t, 10, succeeded, "exactly the affordable reservations may succeed")
	remaining, err := GetOrgQuotaPoolRemaining(OrgQuotaPoolScopeTeam, int(team.Id))
	require.NoError(t, err)
	assert.Zero(t, remaining)
}

func TestOrgQuotaConcurrencySQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:org_quota_concurrent?mode=memory&cache=shared&_pragma=busy_timeout(10000)"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runOrgQuotaConcurrencyCase(t, db)
}

func TestOrgQuotaConcurrencyMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runOrgQuotaConcurrencyCase(t, db)
}

func TestOrgQuotaConcurrencyPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runOrgQuotaConcurrencyCase(t, db)
}

// The self DTO decides whether the console shows a wallet balance or the
// inherited department balance, so the profile read must load the mode.
func TestGetSelfUserByIdLoadsAllocationMode(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:org_quota_self_mode?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	db.Migrator().DropTable("users")
	require.NoError(t, db.AutoMigrate(&User{}))
	useOrgQuotaPoolDB(t, db)

	user := User{Username: "inheriting-member", AllocationMode: AllocationModeInherit}
	require.NoError(t, db.Create(&user).Error)

	loaded, err := GetSelfUserById(user.Id)
	require.NoError(t, err)
	assert.Equal(t, AllocationModeInherit, loaded.AllocationMode)
}

// runUsageResetCase covers the admin usage reset: the accumulated usage a member
// contributed to a shared pool is released together with its own counter, so a
// later allocation is not reduced by usage that has already been cleared, while
// consumption logs are never touched.
func runUsageResetCase(t *testing.T, db *gorm.DB) {
	t.Helper()
	for _, table := range []string{"users", "teams", "departments"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Department{}, &Team{}, &User{}))
	useOrgQuotaPoolDB(t, db)

	department := Department{Name: "research", QuotaBudget: 1000}
	require.NoError(t, db.Create(&department).Error)
	team := Team{
		DepartmentId:   int(department.Id),
		Name:           "alpha",
		AllocationMode: AllocationModeFixed,
		QuotaAllocated: 20,
		QuotaUsed:      3,
	}
	require.NoError(t, db.Create(&team).Error)
	inheriting := User{
		Username:       "member",
		AffCode:        "usage-reset-member",
		DepartmentId:   int(department.Id),
		TeamId:         int(team.Id),
		AllocationMode: AllocationModeInherit,
		UsedQuota:      3,
	}
	require.NoError(t, db.Create(&inheriting).Error)
	fixed := User{
		Username:       "solo",
		AffCode:        "usage-reset-solo",
		DepartmentId:   int(department.Id),
		TeamId:         int(team.Id),
		AllocationMode: AllocationModeFixed,
		UsedQuota:      5,
	}
	require.NoError(t, db.Create(&fixed).Error)

	// Resetting the inheriting member releases exactly the usage it contributed
	// to the team pool: 20 - 0 - 0 = 20 is available again.
	result, err := ResetUserUsage([]int{inheriting.Id, inheriting.Id})
	require.NoError(t, err)
	require.Len(t, result.Users, 1)
	assert.Equal(t, 3, result.Users[0].UsedQuota)
	assert.Equal(t, "member", result.Users[0].Username)

	var reloaded User
	require.NoError(t, db.First(&reloaded, inheriting.Id).Error)
	assert.Zero(t, reloaded.UsedQuota)
	reloaded = User{}
	require.NoError(t, db.First(&reloaded, fixed.Id).Error)
	assert.EqualValues(t, 5, reloaded.UsedQuota, "other members keep their own usage")
	var reloadedTeam Team
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.Zero(t, reloadedTeam.QuotaUsed)
	remaining, err := GetOrgQuotaPoolRemaining(OrgQuotaPoolScopeTeam, int(team.Id))
	require.NoError(t, err)
	assert.EqualValues(t, 20, remaining)

	// A fixed member spends from its wallet, so its reset leaves the pool alone.
	require.NoError(t, DB.Model(&Team{}).Where("id = ?", team.Id).UpdateColumn("quota_used", 4).Error)
	_, err = ResetUserUsage([]int{fixed.Id})
	require.NoError(t, err)
	reloaded = User{}
	require.NoError(t, db.First(&reloaded, fixed.Id).Error)
	assert.Zero(t, reloaded.UsedQuota)
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.EqualValues(t, 4, reloadedTeam.QuotaUsed)

	// A member without a team releases the department pool instead.
	inheritDepartment := User{
		Username:       "department-member",
		AffCode:        "usage-reset-department",
		DepartmentId:   int(department.Id),
		AllocationMode: AllocationModeInherit,
		UsedQuota:      2,
	}
	require.NoError(t, db.Create(&inheritDepartment).Error)
	require.NoError(t, db.Model(&Department{}).Where("id = ?", department.Id).
		UpdateColumn("quota_used", 2).Error)
	_, err = ResetUserUsage([]int{inheritDepartment.Id})
	require.NoError(t, err)
	var reloadedDepartment Department
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.Zero(t, reloadedDepartment.QuotaUsed)

	// A pool counter smaller than the member usage clamps at zero.
	require.NoError(t, db.Model(&Team{}).Where("id = ?", team.Id).UpdateColumn("quota_used", 1).Error)
	require.NoError(t, db.Model(&User{}).Where("id = ?", inheriting.Id).UpdateColumn("used_quota", 3).Error)
	_, err = ResetUserUsage([]int{inheriting.Id})
	require.NoError(t, err)
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.Zero(t, reloadedTeam.QuotaUsed)

	// The global reset clears every member and every shared pool at once.
	require.NoError(t, db.Model(&User{}).Where("id = ?", fixed.Id).UpdateColumn("used_quota", 7).Error)
	require.NoError(t, DB.Model(&Team{}).Where("id = ?", team.Id).UpdateColumn("quota_used", 6).Error)
	require.NoError(t, DB.Model(&Department{}).Where("id = ?", department.Id).UpdateColumn("quota_used", 8).Error)
	count, err := ResetAllUserUsage()
	require.NoError(t, err)
	assert.GreaterOrEqual(t, count, int64(1))
	var users []User
	require.NoError(t, db.Find(&users).Error)
	for _, user := range users {
		assert.Zero(t, user.UsedQuota, "user %s must be cleared", user.Username)
	}
	require.NoError(t, db.First(&reloadedTeam, team.Id).Error)
	assert.Zero(t, reloadedTeam.QuotaUsed)
	require.NoError(t, db.First(&reloadedDepartment, department.Id).Error)
	assert.Zero(t, reloadedDepartment.QuotaUsed)
}

func TestUsageResetSQLite(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:usage_reset?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runUsageResetCase(t, db)
}

func TestUsageResetMySQL(t *testing.T) {
	dsn := os.Getenv("TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("TEST_MYSQL_DSN is not configured")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runUsageResetCase(t, db)
}

func TestUsageResetPostgres(t *testing.T) {
	dsn := os.Getenv("TEST_POSTGRES_DSN")
	if dsn == "" {
		t.Skip("TEST_POSTGRES_DSN is not configured")
	}
	db, err := gorm.Open(postgres.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	runUsageResetCase(t, db)
}
