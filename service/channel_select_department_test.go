package service

import (
	"fmt"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/model"
	"github.com/gin-gonic/gin"
	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

func setupChannelSelectDepartmentTest(t *testing.T) *gorm.DB {
	t.Helper()

	originalDB := model.DB
	originalMemoryCacheEnabled := common.MemoryCacheEnabled

	dsn := fmt.Sprintf("file:%s?mode=memory&cache=shared", strings.ReplaceAll(t.Name(), "/", "_"))
	db, err := gorm.Open(sqlite.Open(dsn), &gorm.Config{})
	require.NoError(t, err)
	require.NoError(t, db.AutoMigrate(&model.Channel{}, &model.ChannelDepartment{}, &model.Ability{}))
	model.DB = db
	common.MemoryCacheEnabled = true

	t.Cleanup(func() {
		model.DB = originalDB
		common.MemoryCacheEnabled = originalMemoryCacheEnabled
		if originalMemoryCacheEnabled && originalDB != nil &&
			originalDB.Migrator().HasTable(&model.Channel{}) && originalDB.Migrator().HasTable(&model.ChannelDepartment{}) {
			model.InitChannelCache()
		}
		sqlDB, err := db.DB()
		if err == nil {
			require.NoError(t, sqlDB.Close())
		}
	})

	return db
}

func createChannelSelectDepartmentChannel(t *testing.T, db *gorm.DB, id int, modelName string, departmentIds ...int) {
	t.Helper()
	priority := int64(0)
	weight := uint(100)
	require.NoError(t, db.Create(&model.Channel{
		Id:       id,
		Type:     constant.ChannelTypeOpenAI,
		Key:      fmt.Sprintf("key-%d", id),
		Status:   common.ChannelStatusEnabled,
		Name:     fmt.Sprintf("channel-%d", id),
		Weight:   &weight,
		Models:   modelName,
		Priority: &priority,
	}).Error)
	for _, departmentId := range departmentIds {
		require.NoError(t, db.Create(&model.ChannelDepartment{ChannelId: id, DepartmentId: departmentId}).Error)
	}
	require.NoError(t, db.Create(&model.Ability{
		Model:     modelName,
		ChannelId: id,
		Enabled:   true,
		Priority:  &priority,
		Weight:    weight,
	}).Error)
}

// Two channels serve the same model but belong to different departments. Each
// member must only ever be routed to its own channel, including on retries, and
// users outside both departments get no channel at all.
func TestCacheGetRandomSatisfiedChannelFiltersSharedModelByDepartment(t *testing.T) {
	db := setupChannelSelectDepartmentTest(t)
	createChannelSelectDepartmentChannel(t, db, 3201, "shared-department-model", 7)
	createChannelSelectDepartmentChannel(t, db, 3202, "shared-department-model", 9)
	model.InitChannelCache()

	gin.SetMode(gin.TestMode)
	cases := []struct {
		name         string
		departmentId int
		wantChannel  int
	}{
		{name: "member of the first department keeps its own channel", departmentId: 7, wantChannel: 3201},
		{name: "member of the second department keeps its own channel", departmentId: 9, wantChannel: 3202},
		{name: "user without a department is rejected", departmentId: 0},
		{name: "user from an unbound department is rejected", departmentId: 8},
	}
	for _, cacheEnabled := range []bool{true, false} {
		t.Run(fmt.Sprintf("memory cache %t", cacheEnabled), func(t *testing.T) {
			common.MemoryCacheEnabled = cacheEnabled
			for _, tc := range cases {
				t.Run(tc.name, func(t *testing.T) {
					for retry := range 4 {
						ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
						common.SetContextKey(ctx, constant.ContextKeyUserDepartmentId, tc.departmentId)
						channel, _, err := CacheGetRandomSatisfiedChannel(&RetryParam{
							Ctx:         ctx,
							ModelName:   "shared-department-model",
							RequestPath: "/v1/chat/completions",
							Retry:       &retry,
						})
						require.NoError(t, err)
						if tc.wantChannel == 0 {
							assert.Nil(t, channel, "retry %d", retry)
							continue
						}
						require.NotNil(t, channel, "retry %d", retry)
						assert.Equal(t, tc.wantChannel, channel.Id, "retry %d", retry)
					}
				})
			}
		})
	}
}

// A channel without a department binding is public. A bound channel is only
// reachable by its members, and users without a department see public channels
// only.
func TestCacheGetRandomSatisfiedChannelRoutesByDepartment(t *testing.T) {
	db := setupChannelSelectDepartmentTest(t)
	createChannelSelectDepartmentChannel(t, db, 3101, "public-model")
	createChannelSelectDepartmentChannel(t, db, 3102, "internal-model", 7)
	createChannelSelectDepartmentChannel(t, db, 3103, "other-model", 9)
	model.InitChannelCache()

	cases := []struct {
		name         string
		departmentId int
		modelName    string
		wantChannel  int
	}{
		{name: "public channel is visible without a department", departmentId: 0, modelName: "public-model", wantChannel: 3101},
		{name: "public channel is visible to department members", departmentId: 7, modelName: "public-model", wantChannel: 3101},
		{name: "bound channel is visible to its department", departmentId: 7, modelName: "internal-model", wantChannel: 3102},
		{name: "bound channel is hidden from another department", departmentId: 9, modelName: "internal-model"},
		{name: "bound channel is hidden from users without a department", departmentId: 0, modelName: "internal-model"},
		{name: "other department channel is hidden", departmentId: 7, modelName: "other-model"},
	}

	gin.SetMode(gin.TestMode)
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx, _ := gin.CreateTestContext(httptest.NewRecorder())
			common.SetContextKey(ctx, constant.ContextKeyUserDepartmentId, tc.departmentId)
			retry := 0
			channel, selectedGroup, err := CacheGetRandomSatisfiedChannel(&RetryParam{
				Ctx:         ctx,
				ModelName:   tc.modelName,
				RequestPath: "/v1/chat/completions",
				Retry:       &retry,
			})
			require.NoError(t, err)
			assert.Empty(t, selectedGroup)
			if tc.wantChannel == 0 {
				assert.Nil(t, channel)
				return
			}
			require.NotNil(t, channel)
			assert.Equal(t, tc.wantChannel, channel.Id)
		})
	}
}
