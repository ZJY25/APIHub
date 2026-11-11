import { api } from '@/lib/api'
import { requireServerSuccess } from '@/lib/server-error-message'

import type { QuotaDepartment } from './types'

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
  budget: number
): Promise<ApiResult> {
  const res = await api.put(
    `/api/organization/quotas/departments/${departmentId}/budget`,
    { budget }
  )
  return res.data
}

export async function allocateTeamQuota(
  teamId: number,
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/allocate`,
    { amount }
  )
  return res.data
}

export async function grantMemberQuota(
  teamId: number,
  userId: string,
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/members/${userId}/grant`,
    { amount }
  )
  return res.data
}

export async function revokeTeamQuota(
  teamId: number,
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/revoke`,
    { amount }
  )
  return res.data
}

export async function revokeMemberQuota(
  teamId: number,
  userId: string,
  amount: number
): Promise<ApiResult> {
  const res = await api.post(
    `/api/organization/quotas/teams/${teamId}/members/${userId}/revoke`,
    { amount }
  )
  return res.data
}
