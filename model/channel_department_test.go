package model

import (
	"testing"

	"github.com/glebarez/sqlite"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"gorm.io/gorm"
)

// Channel reads must follow the same visibility rule as routing: public
// channels are visible to everyone, a bound channel only to its departments.
func TestChannelReadScopeFollowsDepartmentBindings(t *testing.T) {
	db, err := gorm.Open(sqlite.Open("file:channel_department_scope?mode=memory&cache=shared"), &gorm.Config{})
	require.NoError(t, err)
	sqlDB, err := db.DB()
	require.NoError(t, err)
	t.Cleanup(func() { _ = sqlDB.Close() })

	for _, table := range []string{"channels", "channel_departments"} {
		db.Migrator().DropTable(table)
	}
	require.NoError(t, db.AutoMigrate(&Channel{}, &ChannelDepartment{}))
	useOrgQuotaPoolDB(t, db)

	publicChannel := Channel{Name: "public"}
	departmentAChannel := Channel{Name: "department-a"}
	departmentBChannel := Channel{Name: "department-b"}
	require.NoError(t, db.Create(&publicChannel).Error)
	require.NoError(t, db.Create(&departmentAChannel).Error)
	require.NoError(t, db.Create(&departmentBChannel).Error)
	require.NoError(t, db.Create(&ChannelDepartment{ChannelId: departmentAChannel.Id, DepartmentId: 10}).Error)
	require.NoError(t, db.Create(&ChannelDepartment{ChannelId: departmentBChannel.Id, DepartmentId: 20}).Error)

	var visibleToA []int
	require.NoError(t, ApplyChannelDepartmentScope(DB.Model(&Channel{}), 10).Pluck("id", &visibleToA).Error)
	assert.ElementsMatch(t, []int{publicChannel.Id, departmentAChannel.Id}, visibleToA)

	var visibleWithoutDepartment []int
	require.NoError(t, ApplyChannelDepartmentScope(DB.Model(&Channel{}), 0).Pluck("id", &visibleWithoutDepartment).Error)
	assert.Equal(t, []int{publicChannel.Id}, visibleWithoutDepartment)

	for _, test := range []struct {
		name         string
		channelId    int
		departmentId int
		want         bool
	}{
		{name: "public channel is visible", channelId: publicChannel.Id, departmentId: 10, want: true},
		{name: "bound channel is visible to its department", channelId: departmentAChannel.Id, departmentId: 10, want: true},
		{name: "bound channel is hidden from another department", channelId: departmentAChannel.Id, departmentId: 20, want: false},
		{name: "bound channel is hidden without a department", channelId: departmentAChannel.Id, departmentId: 0, want: false},
	} {
		t.Run(test.name, func(t *testing.T) {
			visible, err := ChannelVisibleToDepartment(test.channelId, test.departmentId)
			require.NoError(t, err)
			assert.Equal(t, test.want, visible)
		})
	}
}
