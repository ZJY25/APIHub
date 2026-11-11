package authz

const ResourceOption = "option"

var (
	OptionRead  = Permission{Resource: ResourceOption, Action: ActionRead}
	OptionWrite = Permission{Resource: ResourceOption, Action: ActionWrite}
)

func init() {
	RegisterResource(ResourceDefinition{
		Resource: ResourceOption,
		LabelKey: "System settings",
		Actions: []ActionDefinition{
			{
				Action:         ActionRead,
				LabelKey:       "View",
				DescriptionKey: "View system settings, custom OAuth providers, and price sync sources.",
			},
			{
				Action:         ActionWrite,
				LabelKey:       "Edit",
				DescriptionKey: "Change system settings and custom OAuth providers, and sync prices.",
			},
		},
	})
}
