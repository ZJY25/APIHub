import { useQuery } from '@tanstack/react-query'

import { requireServerSuccess } from '@/lib/server-error-message'

import { getOrganizationTree } from '../api'
import type { OrgDepartment } from '../types'

export const ORGANIZATION_TREE_QUERY_KEY = ['organization-tree']

export function useOrganizationTree() {
  return useQuery({
    queryKey: ORGANIZATION_TREE_QUERY_KEY,
    queryFn: async () => requireServerSuccess(await getOrganizationTree()),
    staleTime: 60 * 1000,
  })
}

export function findDepartment(
  tree: OrgDepartment[],
  departmentId: number | undefined
): OrgDepartment | undefined {
  if (!departmentId) return undefined
  return tree.find((department) => department.id === departmentId)
}

export function findTeamName(
  tree: OrgDepartment[],
  departmentId: number | undefined,
  teamId: number | undefined
): string | undefined {
  if (!teamId) return undefined
  return findDepartment(tree, departmentId)?.teams?.find(
    (team) => team.id === teamId
  )?.name
}
