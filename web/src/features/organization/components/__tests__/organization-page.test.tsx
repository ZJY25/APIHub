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
import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
  useNavigate,
  useSearch,
} from '@tanstack/react-router'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { TooltipProvider } from '@/components/ui/tooltip'
import { toTableNavigate } from '@/hooks/use-table-url-state'
import { api } from '@/lib/api'
import { useAuthStore } from '@/stores/auth-store'

import { usersSearchSchema } from '../../../users/lib/users-search'
import { OrganizationPage } from '../organization-page'

const clients: QueryClient[] = []

function OrganizationTestRoute() {
  const search = useSearch({ from: '/_authenticated/organization/' })
  const navigate = useNavigate()
  return (
    <OrganizationPage search={search} navigate={toTableNavigate(navigate)} />
  )
}

beforeEach(() => {
  vi.spyOn(window, 'scrollTo').mockImplementation(() => {})
  localStorage.clear()
  useAuthStore.getState().auth.setUser({ id: '1', username: 'root', role: 100 })
})

afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  localStorage.clear()
  useAuthStore.getState().auth.reset()
})

function buildPayload() {
  return {
    data: {
      success: true,
      data: {
        items: [
          {
            id: 7,
            username: 'research-member',
            display_name: '',
            role: 1,
            status: 1,
            quota: 0,
            used_quota: 0,
            request_count: 0,
            department_id: 1,
            team_id: 2,
          },
        ],
        total: 1,
      },
    },
  }
}

async function renderOrganization(initialEntry = '/organization/') {
  const get = vi.spyOn(api, 'get').mockImplementation(async (url) => {
    if (url === '/api/organization/') {
      return {
        data: {
          success: true,
          data: [
            {
              id: 1,
              name: 'Research',
              member_count: 3,
              teams: [
                { id: 2, department_id: 1, name: 'Alpha', member_count: 1 },
              ],
            },
          ],
        },
      }
    }
    return buildPayload()
  })

  const root = createRootRoute()
  const auth = createRoute({ getParentRoute: () => root, id: '_authenticated' })
  const organization = createRoute({
    getParentRoute: () => auth,
    path: 'organization/',
    validateSearch: usersSearchSchema,
    component: OrganizationTestRoute,
  })
  const router = createRouter({
    routeTree: root.addChildren([auth.addChildren([organization])]),
    history: createMemoryHistory({ initialEntries: [initialEntry] }),
  })
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  await router.load()
  render(
    <QueryClientProvider client={client}>
      <TooltipProvider>
        <RouterProvider router={router} />
      </TooltipProvider>
    </QueryClientProvider>
  )
  await screen.findByText('research-member')
  return { get, router }
}

describe('OrganizationPage', () => {
  it('shows the organization tree next to the editable user table', async () => {
    const { get } = await renderOrganization()
    expect(await screen.findByText('Research')).toBeInTheDocument()
    expect(screen.getByText('Alpha')).toBeInTheDocument()
    expect(screen.getByText('Research')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Add User' })).toBeInTheDocument()
    expect(get).toHaveBeenCalledWith('/api/user/', {
      params: { p: 1, page_size: 20 },
    })
  })

  it('shows organizational identity in the role column', async () => {
    await renderOrganization()
    expect(await screen.findByText('Regular User')).toBeInTheDocument()
    expect(screen.queryByText('User')).not.toBeInTheDocument()
  })

  it('hides the user id column', async () => {
    await renderOrganization()
    expect(screen.queryByText('ID')).not.toBeInTheDocument()
    expect(screen.queryByText('7')).not.toBeInTheDocument()
  })

  it('separates the user workspace and organization structure into tabs', async () => {
    const user = userEvent.setup()
    await renderOrganization()

    expect(screen.getByRole('tab', { name: 'Users' })).toBeInTheDocument()
    expect(
      screen.getByRole('tab', { name: 'Organization Structure' })
    ).toBeInTheDocument()

    await user.click(
      screen.getByRole('tab', { name: 'Organization Structure' })
    )
    expect(await screen.findByText('Departments')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Add User' })
    ).not.toBeInTheDocument()

    await user.click(screen.getByRole('tab', { name: 'Users' }))
    expect(
      await screen.findByRole('button', { name: 'Add User' })
    ).toBeInTheDocument()
  })

  it('filters the user table to the department selected in the tree', async () => {
    const user = userEvent.setup()
    const { get, router } = await renderOrganization()

    await user.click(screen.getByRole('button', { name: /Research/ }))

    await waitFor(() =>
      expect(get).toHaveBeenLastCalledWith(
        '/api/user/search?keyword=&group=&department_id=1&p=1&page_size=20'
      )
    )
    expect(router.state.location.search).toMatchObject({ department: ['1'] })
  })

  it('filters the user table to a team and to the department members without a team', async () => {
    const user = userEvent.setup()
    const { get, router } = await renderOrganization()

    await user.click(screen.getByRole('button', { name: /Alpha/ }))
    await waitFor(() =>
      expect(get).toHaveBeenLastCalledWith(
        '/api/user/search?keyword=&group=&department_id=1&team_id=2&p=1&page_size=20'
      )
    )
    expect(router.state.location.search).toMatchObject({
      department: ['1'],
      team: ['2'],
    })

    await user.click(screen.getByRole('button', { name: /No team/ }))
    await waitFor(() =>
      expect(get).toHaveBeenLastCalledWith(
        '/api/user/search?keyword=&group=&department_id=1&team_id=0&p=1&page_size=20'
      )
    )
  })
})
