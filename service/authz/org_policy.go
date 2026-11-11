package authz

import (
	"errors"
	"strings"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/model"
	"gorm.io/gorm"
)

var (
	// ErrOrgUnitDisabled means a department or team that the key depends on is
	// stopped. The request must be rejected rather than fall back to a snapshot.
	ErrOrgUnitDisabled = errors.New("organization unit is disabled")
	// ErrProjectMemberRequired means the user is not a member of the project
	// bound to the key, for example after being removed from it.
	ErrProjectMemberRequired = errors.New("user is not a member of the project")
)

// OrgPolicy is the organization snapshot compiled into an API key.
type OrgPolicy struct {
	Version        int64    `json:"version"`
	ProjectId      int      `json:"project_id"`
	ModelWhitelist []string `json:"model_whitelist"`
}

func orgDB() *gorm.DB {
	if authzDB != nil {
		return authzDB
	}
	return model.DB
}

func normalizeModelWhitelist(models []string) []string {
	seen := make(map[string]struct{}, len(models))
	result := make([]string, 0, len(models))
	for _, name := range models {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if _, ok := seen[name]; ok {
			continue
		}
		seen[name] = struct{}{}
		result = append(result, name)
	}
	return result
}

// CompileOrgPolicy reads the units a key depends on and packs their policy
// versions into one snapshot. It refuses a disabled unit or a project the user
// does not belong to.
func CompileOrgPolicy(userID, projectID int, requestedModels []string) (*OrgPolicy, error) {
	var user model.User
	if err := orgDB().Select("id", "department_id", "team_id").First(&user, userID).Error; err != nil {
		return nil, err
	}
	var departmentVersion, teamVersion, projectVersion int64
	if user.DepartmentId > 0 {
		var department model.Department
		if err := orgDB().Select("id", "status", "policy_version").First(&department, user.DepartmentId).Error; err != nil {
			return nil, err
		}
		if department.Status != model.OrgStatusEnabled {
			return nil, ErrOrgUnitDisabled
		}
		departmentVersion = int64(department.PolicyVersion)
	}
	if user.TeamId > 0 {
		var team model.Team
		if err := orgDB().Select("id", "status", "policy_version").First(&team, user.TeamId).Error; err != nil {
			return nil, err
		}
		if team.Status != model.OrgStatusEnabled {
			return nil, ErrOrgUnitDisabled
		}
		teamVersion = int64(team.PolicyVersion)
	}
	if projectID > 0 {
		var project model.Project
		if err := orgDB().Select("id", "status", "policy_version").First(&project, projectID).Error; err != nil {
			return nil, err
		}
		if project.Status != model.OrgStatusEnabled {
			return nil, model.ErrProjectDisabled
		}
		member, err := model.IsProjectMember(projectID, userID)
		if err != nil {
			return nil, err
		}
		if !member {
			return nil, ErrProjectMemberRequired
		}
		projectVersion = int64(project.PolicyVersion)
	}
	return &OrgPolicy{
		Version:        model.ComposeOrgVersion(departmentVersion, teamVersion, projectVersion),
		ProjectId:      projectID,
		ModelWhitelist: normalizeModelWhitelist(requestedModels),
	}, nil
}

// MarshalModelWhitelist serializes a whitelist for storage on the token row.
func MarshalModelWhitelist(models []string) string {
	if len(models) == 0 {
		return ""
	}
	data, err := common.Marshal(models)
	if err != nil {
		return ""
	}
	return string(data)
}

// UnmarshalModelWhitelist parses a stored whitelist snapshot. An empty snapshot
// means the key is not restricted by the organization.
func UnmarshalModelWhitelist(snapshot string) []string {
	if strings.TrimSpace(snapshot) == "" {
		return nil
	}
	var models []string
	if err := common.UnmarshalJsonStr(snapshot, &models); err != nil {
		return nil
	}
	return models
}

// LiveOrgVersion returns the packed policy version of the units a subject
// currently belongs to, read from the in-memory policy snapshot. It performs
// no database query.
func LiveOrgVersion(userID, projectID int) int64 {
	roleAssignmentsMu.RLock()
	profile := orgProfiles[userID]
	departmentVersion := orgUnitVersions[orgUnitVersionKey("department", profile.DepartmentId)]
	teamVersion := orgUnitVersions[orgUnitVersionKey("team", profile.TeamId)]
	projectVersion := orgUnitVersions[orgUnitVersionKey("project", projectID)]
	roleAssignmentsMu.RUnlock()
	return model.ComposeOrgVersion(departmentVersion, teamVersion, projectVersion)
}
