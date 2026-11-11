package authz

const ResourceUser = "user"

var (
	UserRead   = Permission{Resource: ResourceUser, Action: ActionRead}
	UserManage = Permission{Resource: ResourceUser, Action: ActionManage}
	UserWrite  = Permission{Resource: ResourceUser, Action: ActionWrite}
)

func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceUser,
		LabelKey: "Users",
		Actions: []ActionDefinition{
			{
				Action:         ActionRead,
				LabelKey:       "View",
				DescriptionKey: "View users, their sign-in bindings, and permission settings.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleOps, BuiltInRoleDeptManager, BuiltInRoleTeamLead},
			},
			{
				Action:         ActionManage,
				LabelKey:       "Manage",
				DescriptionKey: "Edit profiles, organization placement, account status, and security settings inside the organization scope.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin, BuiltInRoleDeptManager},
			},
			{
				Action:         ActionWrite,
				LabelKey:       "Edit",
				DescriptionKey: "Create and delete users, and change administrator roles.",
				DefaultRoles:   []string{BuiltInRolePlatformAdmin},
			},
		},
	})
}
