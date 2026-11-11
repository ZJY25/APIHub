package authz

const ResourceOrg = "org"

var (
	OrgRead  = Permission{Resource: ResourceOrg, Action: ActionRead}
	OrgWrite = Permission{Resource: ResourceOrg, Action: ActionWrite}
)

func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceOrg,
		LabelKey: "Organization",
		Actions: []ActionDefinition{
			{
				Action:         ActionRead,
				LabelKey:       "View",
				DescriptionKey: "View the organization tree, projects, and their members.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleOps, BuiltInRoleAuditor, BuiltInRoleDeptManager, BuiltInRoleTeamLead},
			},
			{
				Action:         ActionWrite,
				LabelKey:       "Edit",
				DescriptionKey: "Create departments, teams, and projects, stop units, and manage project members.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleDeptManager},
			},
		},
	})
}
