package model

// Organization unit status values. Disabled units keep their rows so quotas and
// history stay intact; requests whose keys were issued before the change are
// rejected by the policy gate.
const (
	OrgStatusEnabled  = 1
	OrgStatusDisabled = 0

	OrgSourceManual = "manual"
	OrgSourceIdP    = "idp"
)

// AllocationMode values describe how a unit or member is funded.
const (
	// AllocationModeFixed spends a quota amount explicitly assigned to the unit.
	AllocationModeFixed = "fixed"
	// AllocationModeInherit spends from the parent pool instead of holding an
	// amount of its own.
	AllocationModeInherit = "inherit"
)

// NormalizeAllocationMode maps empty or unknown values to fixed, so a row
// written before the field existed keeps its original behavior.
func NormalizeAllocationMode(mode string) string {
	if mode == AllocationModeInherit {
		return AllocationModeInherit
	}
	return AllocationModeFixed
}

// Department is the top level of the internal organization. A department owns
// teams and its manager can see the data of every member below it.
type Department struct {
	Id          uint   `json:"id" gorm:"primaryKey;autoIncrement"`
	Name        string `json:"name" gorm:"size:100;not null;uniqueIndex"`
	Description string `json:"description" gorm:"type:text"`
	Status      int    `json:"status" gorm:"type:int;default:1"`
	// PolicyVersion is bumped whenever the unit's effective policy changes.
	// Tokens store the version they were issued with, so a bump invalidates
	// their cached whitelist without any push or broadcast.
	PolicyVersion int    `json:"policy_version" gorm:"type:int;default:1"`
	ExternalId    string `json:"external_id" gorm:"size:191;default:'';index"`
	Source        string `json:"source" gorm:"size:20;default:'manual'"`
	// QuotaBudget is the total quota assigned to this department by a
	// superuser. QuotaAllocated tracks the part already given to teams.
	QuotaBudget    int64 `json:"quota_budget" gorm:"bigint;default:0"`
	QuotaAllocated int64 `json:"quota_allocated" gorm:"bigint;default:0"`
	// QuotaUsed is the quota consumed by members whose pool resolves to this
	// department. Fixed members spend their team-granted amount instead.
	QuotaUsed int64 `json:"quota_used" gorm:"bigint;default:0"`
	CreatedAt int64 `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt int64 `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Department) TableName() string {
	return "departments"
}

// UpdateDepartment updates the department details.
func UpdateDepartment(id int, name, description string) error {
	return DB.Model(&Department{}).Where("id = ?", id).Updates(map[string]any{
		"name":        name,
		"description": description,
	}).Error
}

// Team belongs to a department. A team lead can see the data of the members in
// the same team. Teams are purely organizational units: billing ignores groups
// and always uses a multiplier of 1.
type Team struct {
	Id           uint   `json:"id" gorm:"primaryKey;autoIncrement"`
	DepartmentId int    `json:"department_id" gorm:"type:int;not null;index:idx_team_department_name,unique"`
	Name         string `json:"name" gorm:"size:100;not null;index:idx_team_department_name,unique"`
	Description  string `json:"description" gorm:"type:text"`
	Status       int    `json:"status" gorm:"type:int;default:1"`
	// PolicyVersion mirrors Department.PolicyVersion for the team scope.
	PolicyVersion int    `json:"policy_version" gorm:"type:int;default:1"`
	ExternalId    string `json:"external_id" gorm:"size:191;default:'';index"`
	Source        string `json:"source" gorm:"size:20;default:'manual'"`
	// QuotaAllocated is the quota received from the department and
	// QuotaGranted is the part already granted to members.
	QuotaAllocated int64 `json:"quota_allocated" gorm:"bigint;default:0"`
	QuotaGranted   int64 `json:"quota_granted" gorm:"bigint;default:0"`
	// QuotaUsed is the quota consumed by members whose pool resolves to this
	// team. It only grows while the team holds its own allocation.
	QuotaUsed int64 `json:"quota_used" gorm:"bigint;default:0"`
	// AllocationMode tells whether the team holds its own allocation or spends
	// from its department.
	AllocationMode string `json:"allocation_mode" gorm:"type:varchar(16);default:''"`
	CreatedAt      int64  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt      int64  `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Team) TableName() string {
	return "teams"
}

// QuotaAllocation levels describe the direction of a quota transfer.
const (
	QuotaAllocationLevelPlatform   = "platform"
	QuotaAllocationLevelDepartment = "department"
	QuotaAllocationLevelTeam       = "team"
)

// QuotaAllocation is the ledger of hierarchical quota transfers:
// superuser → department, department → team, team → member.
type QuotaAllocation struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Level        string `json:"level" gorm:"type:varchar(20);not null;index"`
	DepartmentId int    `json:"department_id" gorm:"type:int;default:0;index"`
	TeamId       int    `json:"team_id" gorm:"type:int;default:0;index"`
	UserId       int    `json:"user_id,string" gorm:"type:bigint;default:0;index"`
	Amount       int64  `json:"amount" gorm:"bigint;not null"`
	OperatorId   int    `json:"operator_id,string" gorm:"type:bigint;default:0"`
	Remark       string `json:"remark" gorm:"type:text"`
	CreatedAt    int64  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
}

func (QuotaAllocation) TableName() string {
	return "quota_allocations"
}
