import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { AllocationMode, QuotaDepartment } from './types'

export interface ApiResult {
  success: boolean
  message?: string
}

export async function getQuotaOverview(): Promise<QuotaDepartment[]> {
  const res = await api.get('/api/organization/quotas/')
  requireServerSuccess(res.data)
  return res.data?.data ?? []
}

export async function setDepartmentBudget(
  departmentId: number,
  budget: number,
  all = false
): Promise<ApiResult> {
  const res = await api.put(
    `/api/organization/quotas/departments/${departmentId}/budget`,
    { budget, all }
  )
  return res.data
}

export async function allocateTeamQuota(
  teamId: number,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/allocate`,
    { amount, all }
  )
  return res.data
}

export async function grantMemberQuota(
  teamId: number,
  userId: string,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/members/${userId}/grant`,
    { amount, all }
  )
  return res.data
}

export async function revokeTeamQuota(
  teamId: number,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/revoke`,
    { amount, all }
  )
  return res.data
}

export async function revokeMemberQuota(
  teamId: number,
  userId: string,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/members/${userId}/revoke`,
    { amount, all }
  )
  return res.data
}

export async function grantMembersQuota(
  teamId: number,
  userIds: string[],
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/member-quotas/grant`,
    { user_ids: userIds, amount }
  )
  return res.data
}

export async function revokeMembersQuota(
  teamId: number,
  userIds: string[],
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/member-quotas/revoke`,
    { user_ids: userIds, amount }
  )
  return res.data
}

export async function setTeamAllocationMode(
  teamId: number,
  mode: AllocationMode
): Promise<ApiResult> {
  const res = await api.put(`/api/organization/quotas/teams/${teamId}/mode`, {
    mode,
  })
  return res.data
}

export async function setMemberAllocationMode(
  teamId: number,
  userId: string,
  mode: AllocationMode
): Promise<ApiResult> {
  const res = await api.put(
    `/api/organization/quotas/teams/${teamId}/members/${userId}/mode`,
    { mode }
  )
  return res.data
}

export async function grantDepartmentMemberQuota(
  departmentId: number,
  userId: string,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/departments/${departmentId}/members/${userId}/grant`,
    { amount, all }
  )
  return res.data
}

export async function revokeDepartmentMemberQuota(
  departmentId: number,
  userId: string,
  amount: number,
  all = false
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/departments/${departmentId}/members/${userId}/revoke`,
    { amount, all }
  )
  return res.data
}

export async function grantDepartmentMembersQuota(
  departmentId: number,
  userIds: string[],
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/departments/${departmentId}/member-quotas/grant`,
    { user_ids: userIds, amount }
  )
  return res.data
}

export async function revokeDepartmentMembersQuota(
  departmentId: number,
  userIds: string[],
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/departments/${departmentId}/member-quotas/revoke`,
    { user_ids: userIds, amount }
  )
  return res.data
}

export async function setDepartmentMemberAllocationMode(
  departmentId: number,
  userId: string,
  mode: AllocationMode
): Promise<ApiResult> {
  const res = await api.put(
    `/api/organization/quotas/departments/${departmentId}/members/${userId}/mode`,
    { mode }
  )
  return res.data
}
