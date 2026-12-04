/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import type { AxiosRequestConfig } from 'axios'

import type { PermissionCatalog } from '@/lib/admin-permissions'
import { api } from '@/lib/api'
import type { CustomOAuthBinding } from '@/lib/oauth'
import { requireServerSuccess } from '@/lib/server-error-message'

import type {
  User,
  GetUsersParams,
  GetUsersResponse,
  SearchUsersParams,
  UserFormData,
  ManageUserAction,
  ApiResponse,
  OrgDepartment,
  OrgTeam,
} from './types'

// A step-up proof is single-use, so the request carrying it must never be
// replayed by the auth-refresh interceptor; it refreshes first instead.
function securityProofConfig(proofToken?: string): AxiosRequestConfig {
  if (!proofToken) return {}
  return {
    headers: { 'X-Security-Proof': proofToken },
    singleUseAuthorization: true,
  }
}

// ============================================================================
// User Management APIs
// ============================================================================

/**
 * Get paginated users list
 */
export async function getUsers(
  params: GetUsersParams = {}
): Promise<GetUsersResponse> {
  const { p = 1, page_size = 10, sort_by, sort_order } = params
  const res = await api.get('/api/user/', {
    params: {
      p,
      page_size,
      sort_by,
      sort_order,
    },
  })
  return res.data
}

/**
 * Search users by keyword or group
 */
export async function searchUsers(
  params: SearchUsersParams
): Promise<GetUsersResponse> {
  const {
    keyword = '',
    group = '',
    role = '',
    status = '',
    department_id = '',
    team_id = '',
    p = 1,
    page_size = 10,
    sort_by,
    sort_order,
  } = params
  const queryParams = new URLSearchParams()
  queryParams.set('keyword', keyword)
  queryParams.set('group', group)
  if (role) queryParams.set('role', role)
  if (status) queryParams.set('status', status)
  if (department_id) queryParams.set('department_id', department_id)
  if (team_id) queryParams.set('team_id', team_id)
  queryParams.set('p', String(p))
  queryParams.set('page_size', String(page_size))
  if (sort_by) queryParams.set('sort_by', sort_by)
  if (sort_order) queryParams.set('sort_order', sort_order)
  const res = await api.get(`/api/user/search?${queryParams.toString()}`)
  return res.data
}

/**
 * Get single user by ID
 */
export async function getUser(id: string): Promise<ApiResponse<User>> {
  const res = await api.get(`/api/user/${id}`)
  return res.data
}

/**
 * Create a new user. Creating an administrator requires an
 * `admin.user.create` proof.
 */
export async function createUser(
  data: UserFormData,
  proofToken?: string
): Promise<ApiResponse<User>> {
  const res = await api.post(
    '/api/user/',
    data,
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Update an existing user. Changing the password or the admin permission
 * matrix requires an `admin.user.update` proof.
 */
export async function updateUser(
  data: UserFormData & { id: string },
  proofToken?: string
): Promise<ApiResponse<Partial<User>>> {
  const res = await api.put('/api/user/', data, securityProofConfig(proofToken))
  return res.data
}

/**
 * Delete a single user (hard delete); requires an `admin.user.delete` proof
 */
export async function deleteUser(
  id: string,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/user/${id}/`,
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Manage user (promote, demote, enable, disable, delete); requires an
 * `admin.user.manage` proof (`admin.user.delete` for deletion)
 */
export async function manageUser(
  id: string,
  action: ManageUserAction,
  proofToken: string
): Promise<ApiResponse<Partial<User>>> {
  const res = await api.post(
    '/api/user/manage',
    { id, action },
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Reset user's Passkey registration; requires an `admin.user.passkey.reset` proof
 */
export async function resetUserPasskey(
  id: string,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/user/${id}/reset_passkey`,
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Reset user's Two-Factor Authentication setup; requires an
 * `admin.user.2fa.disable` proof
 */
export async function resetUserTwoFA(
  id: string,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/user/${id}/2fa`,
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Reset accumulated usage for the selected users. Usage logs are kept.
 */
export async function resetUserUsage(ids: string[]): Promise<ApiResponse> {
  const res = await api.post('/api/user/manage/reset-usage', { ids })
  return res.data
}

/**
 * Reset accumulated usage for every user. Usage logs are kept.
 */
export async function resetAllUserUsage(): Promise<
  ApiResponse<{ users_reset: number }>
> {
  const res = await api.post('/api/user/manage/reset-usage/all')
  return res.data
}

export interface UsageResetSettings {
  enabled: boolean
  intervalHours: number
}

/**
 * Read the global scheduled usage reset settings.
 */
export async function getUsageResetSettings(): Promise<UsageResetSettings> {
  const res =
    await api.get<ApiResponse<Array<{ key: string; value: string }>>>(
      '/api/option/'
    )
  const options =
    requireServerSuccess(res.data).data ?? []
  const read = (key: string) =>
    options.find((option) => option.key === key)?.value
  return {
    enabled: read('UsageResetEnabled') === 'true',
    intervalHours: Number(read('UsageResetIntervalHours') || 720),
  }
}

/**
 * Persist the global scheduled usage reset settings.
 */
export async function updateUsageResetSettings(
  enabled: boolean,
  intervalHours: number
): Promise<void> {
  const enabledRes = await api.put<ApiResponse<null>>('/api/option/', {
    key: 'UsageResetEnabled',
    value: String(enabled),
  })
  requireServerSuccess(enabledRes.data)
  const intervalRes = await api.put<ApiResponse<null>>('/api/option/', {
    key: 'UsageResetIntervalHours',
    value: String(intervalHours),
  })
  requireServerSuccess(intervalRes.data)
}

/**
 * Get all available groups
 */
export async function getGroups(): Promise<ApiResponse<string[]>> {
  const res = await api.get('/api/group/')
  return res.data
}

/**
 * Get the permission catalog (resources, actions, and role baselines).
 * Source of truth lives in the backend authz package.
 */
export async function getPermissionCatalog(): Promise<PermissionCatalog> {
  const res = await api.get('/api/authz/catalog')
  requireServerSuccess(res.data)
  return {
    resources: res.data?.data?.resources ?? [],
    roles: res.data?.data?.roles ?? [],
  }
}

/**
 * Get the organization tree: departments with their teams.
 */
export async function getOrganizationTree(): Promise<OrgDepartment[]> {
  const res = await api.get('/api/organization/')
  requireServerSuccess(res.data)
  return res.data?.data ?? []
}

/**
 * Assign a user to a department and team and set their organization level.
 */
export async function updateUserOrganization(
  id: string,
  payload: { org_level: string; department_id: number; team_id: number }
): Promise<ApiResponse> {
  const res = await api.put(`/api/user/${id}/org`, payload)
  return res.data
}

export async function createDepartment(payload: {
  name: string
  description?: string
  group?: string
}): Promise<ApiResponse> {
  const res = await api.post('/api/organization/departments', payload)
  return res.data
}

export async function updateDepartment(payload: {
  id: number
  name: string
  description?: string
  group?: string
}): Promise<ApiResponse> {
  const res = await api.put('/api/organization/departments', payload)
  return res.data
}

export async function getGroupNames(): Promise<string[]> {
  const res = await api.get('/api/group/')
  requireServerSuccess(res.data)
  return res.data?.data ?? []
}

export async function deleteDepartment(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/organization/departments/${id}`)
  return res.data
}

export async function createTeam(payload: {
  department_id: number
  name: string
  description?: string
}): Promise<ApiResponse<OrgTeam>> {
  const res = await api.post('/api/organization/teams', payload)
  return res.data
}

export async function updateTeam(payload: {
  id: number
  department_id: number
  name: string
  description?: string
}): Promise<ApiResponse> {
  const res = await api.put('/api/organization/teams', payload)
  return res.data
}

export async function deleteTeam(id: number): Promise<ApiResponse> {
  const res = await api.delete(`/api/organization/teams/${id}`)
  return res.data
}

export async function setDepartmentStatus(
  id: number,
  status: number
): Promise<ApiResponse> {
  const res = await api.put(`/api/organization/departments/${id}/status`, {
    status,
  })
  return res.data
}

export async function setTeamStatus(
  id: number,
  status: number
): Promise<ApiResponse> {
  const res = await api.put(`/api/organization/teams/${id}/status`, { status })
  return res.data
}

// ============================================================================
// Admin Binding Management APIs
// ============================================================================

/**
 * Get user's custom OAuth bindings (admin)
 */
export async function getUserOAuthBindings(
  userId: string
): Promise<ApiResponse<CustomOAuthBinding[]>> {
  const res = await api.get(`/api/user/${userId}/oauth/bindings`)
  return res.data
}

/**
 * Clear a user's built-in binding (admin); requires an
 * `admin.user.binding.clear` proof bound to the binding type
 */
export async function adminClearUserBinding(
  userId: string,
  bindingType: string,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/user/${userId}/bindings/${bindingType}`,
    securityProofConfig(proofToken)
  )
  return res.data
}

/**
 * Unbind custom OAuth for a user (admin); requires an
 * `admin.user.binding.clear` proof bound to the provider ID
 */
export async function adminUnbindCustomOAuth(
  userId: string,
  providerId: number,
  proofToken: string
): Promise<ApiResponse> {
  const res = await api.delete(
    `/api/user/${userId}/oauth/bindings/${providerId}`,
    securityProofConfig(proofToken)
  )
  return res.data
}
