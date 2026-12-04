export type AllocationMode = 'fixed' | 'inherit'

export interface QuotaMember {
  id: string
  username: string
  display_name: string
  quota: number
  used_quota: number
  org_level: string
  allocation_mode: AllocationMode
  /** Where an inheriting member spends from; empty for fixed members. */
  pool_scope?: 'team' | 'department'
  pool_name?: string
  pool_available: number
}

export interface QuotaTeam {
  id: number
  department_id: number
  name: string
  quota_allocated: number
  quota_granted: number
  quota_used: number
  quota_remaining: number
  allocation_mode: AllocationMode
  can_manage_members: boolean
  members: QuotaMember[]
}

export interface QuotaDepartment {
  id: number
  name: string
  quota_budget: number
  quota_allocated: number
  quota_used: number
  quota_remaining: number
  quota_visible: boolean
  can_set_budget: boolean
  can_manage_teams: boolean
  teams: QuotaTeam[]
  /** Department members without a team; they spend from the department pool. */
  unassigned_members: QuotaMember[]
  can_manage_unassigned: boolean
}
