package authz

const ResourceLog = "log"

var LogRead = Permission{Resource: ResourceLog, Action: ActionRead}

func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceLog,
		LabelKey: "Logs",
		Actions: []ActionDefinition{
			{
				Action:         ActionRead,
				LabelKey:       "View",
				DescriptionKey: "View and export all users' usage logs, statistics, and tasks.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleAuditor, BuiltInRoleDeptManager, BuiltInRoleTeamLead},
			},
		},
	})
}
