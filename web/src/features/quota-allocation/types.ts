export interface QuotaMember {
  id: string
  username: string
  display_name: string
  quota: number
  used_quota: number
  org_level: string
}

export interface QuotaTeam {
  id: number
  department_id: number
  name: string
  quota_allocated: number
  quota_granted: number
  quota_remaining: number
  can_manage_members: boolean
  members: QuotaMember[]
}

export interface QuotaDepartment {
  id: number
  name: string
  quota_budget: number
  quota_allocated: number
  quota_remaining: number
  quota_visible: boolean
  can_set_budget: boolean
  can_manage_teams: boolean
  can_manage_projects: boolean
  teams: QuotaTeam[]
}
