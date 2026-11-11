package authz

const (
	ResourceQuota = "quota"
)

var (
	QuotaRead = Permission{Resource: ResourceQuota, Action: ActionRead}
)

// Quota allocation authority is derived from the user's organization position
// (department manager or team lead) instead of RBAC grants. Only visibility is
// a regular permission so the page stays hidden from unrelated roles.
func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceQuota,
		LabelKey: "Quota Allocation",
		Actions: []ActionDefinition{
			{
				Action:         ActionRead,
				LabelKey:       "View",
				DescriptionKey: "View department budgets, team allocations, and member balances.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleDeptManager, BuiltInRoleTeamLead},
			},
		},
	})
}
