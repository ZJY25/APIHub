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
	CreatedAt      int64 `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt      int64 `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Department) TableName() string {
	return "departments"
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
	CreatedAt      int64 `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt      int64 `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Team) TableName() string {
	return "teams"
}

// Project is a cross-department collaboration unit funded by one department.
// Members may come from any department, so membership does not change the
// budget owner.
type Project struct {
	Id             uint   `json:"id" gorm:"primaryKey;autoIncrement"`
	Name           string `json:"name" gorm:"size:100;not null;uniqueIndex"`
	Description    string `json:"description" gorm:"type:text"`
	DepartmentId   int    `json:"department_id" gorm:"type:int;not null;index"`
	OwnerUserId    int    `json:"owner_user_id,string" gorm:"type:bigint;default:0;index"`
	Status         int    `json:"status" gorm:"type:int;default:1"`
	PolicyVersion  int    `json:"policy_version" gorm:"type:int;default:1"`
	ExternalId     string `json:"external_id" gorm:"size:191;default:'';index"`
	Source         string `json:"source" gorm:"size:20;default:'manual'"`
	QuotaBudget    int64  `json:"quota_budget" gorm:"bigint;default:0"`
	QuotaAllocated int64  `json:"quota_allocated" gorm:"bigint;default:0"`
	CreatedAt      int64  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
	UpdatedAt      int64  `json:"updated_at" gorm:"autoUpdateTime;column:updated_at"`
}

func (Project) TableName() string {
	return "projects"
}

// ProjectMember links a user to a project. The role is owner or member.
type ProjectMember struct {
	ProjectId uint   `json:"project_id" gorm:"primaryKey;autoIncrement:false"`
	UserId    int    `json:"user_id,string" gorm:"type:bigint;primaryKey;autoIncrement:false"`
	Role      string `json:"role" gorm:"size:20;default:'member'"`
	JoinedAt  int64  `json:"joined_at" gorm:"autoCreateTime;column:joined_at"`
}

func (ProjectMember) TableName() string {
	return "project_members"
}

// QuotaAllocation levels describe the direction of a quota transfer.
const (
	QuotaAllocationLevelPlatform   = "platform"
	QuotaAllocationLevelDepartment = "department"
	QuotaAllocationLevelTeam       = "team"
	QuotaAllocationLevelProject    = "project"
)

// QuotaAllocation is the ledger of hierarchical quota transfers:
// superuser → department, department → team, department → project, team → member.
type QuotaAllocation struct {
	Id           int    `json:"id" gorm:"primaryKey;autoIncrement"`
	Level        string `json:"level" gorm:"type:varchar(20);not null;index"`
	DepartmentId int    `json:"department_id" gorm:"type:int;default:0;index"`
	TeamId       int    `json:"team_id" gorm:"type:int;default:0;index"`
	ProjectId    int    `json:"project_id" gorm:"type:int;default:0;index"`
	UserId       int    `json:"user_id,string" gorm:"type:bigint;default:0;index"`
	Amount       int64  `json:"amount" gorm:"bigint;not null"`
	OperatorId   int    `json:"operator_id,string" gorm:"type:bigint;default:0"`
	Remark       string `json:"remark" gorm:"type:text"`
	CreatedAt    int64  `json:"created_at" gorm:"autoCreateTime;column:created_at"`
}

func (QuotaAllocation) TableName() string {
	return "quota_allocations"
}
