import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import { allocateTeamQuota } from '../../api'
import { QuotaAllocationPage } from '../quota-allocation-page'

const mocks = vi.hoisted(() => ({
  getQuotaOverview: vi.fn(),
}))

vi.mock('../../api', () => ({
  getQuotaOverview: mocks.getQuotaOverview,
  setDepartmentBudget: vi.fn(),
  allocateTeamQuota: vi.fn(),
  grantMemberQuota: vi.fn(),
  revokeTeamQuota: vi.fn(),
  revokeMemberQuota: vi.fn(),
}))

interface OverviewFlags {
  canSetBudget?: boolean
  canManageTeams?: boolean
  canManageMembers?: boolean
  quotaVisible?: boolean
}

function buildOverview(flags: OverviewFlags = {}) {
  const quotaVisible = flags.quotaVisible ?? true
  return [
    {
      id: 1,
      name: 'Research',
      quota_budget: quotaVisible ? 5000000 : 0,
      quota_allocated: quotaVisible ? 2000000 : 0,
      quota_remaining: quotaVisible ? 3000000 : 0,
      quota_visible: quotaVisible,
      can_set_budget: flags.canSetBudget ?? true,
      can_manage_teams: flags.canManageTeams ?? true,
      can_manage_projects: false,
      teams: [
        {
          id: 2,
          department_id: 1,
          name: 'Alpha',
          quota_allocated: 2000000,
          quota_granted: 500000,
          quota_remaining: 1500000,
          can_manage_members: flags.canManageMembers ?? true,
          members: [
            {
              id: 3,
              username: 'team-member',
              display_name: '',
              quota: 250000,
              used_quota: 0,
              org_level: '',
            },
          ],
        },
      ],
    },
  ]
}

const clients: QueryClient[] = []

beforeEach(() => {
  localStorage.clear()
  mocks.getQuotaOverview.mockResolvedValue(buildOverview())
})

afterEach(() => {
  clients.splice(0).forEach((client) => client.clear())
  localStorage.clear()
  vi.clearAllMocks()
})

function renderPage() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  clients.push(client)
  return render(
    <QueryClientProvider client={client}>
      <QuotaAllocationPage />
    </QueryClientProvider>
  )
}

describe('QuotaAllocationPage', () => {
  it('shows the department, team and member hierarchy with allocation actions', async () => {
    renderPage()
    expect(await screen.findByText('Research')).toBeInTheDocument()
    expect(await screen.findByText('team-member')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Set Budget' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Allocate' })).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Grant' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(2)
  })

  it('opens the grant dialog with the remaining team quota', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')
    await user.click(screen.getByRole('button', { name: 'Grant' }))
    expect(
      await screen.findByText('Grant Quota to Member')
    ).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('opens the team revoke dialog with the remaining team quota', async () => {
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')
    await user.click(screen.getAllByRole('button', { name: 'Revoke' })[0])
    expect(
      await screen.findByText('Revoke Quota from Team')
    ).toBeInTheDocument()
    expect(screen.getByRole('dialog')).toBeInTheDocument()
  })

  it('renders only member actions when the backend flags a team lead', async () => {
    mocks.getQuotaOverview.mockResolvedValue(
      buildOverview({ canManageTeams: false, canManageMembers: true })
    )
    renderPage()
    expect(await screen.findByText('team-member')).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Allocate' })
    ).not.toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Grant' })).toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1)
  })

  it('renders only team actions when the backend flags a department manager', async () => {
    mocks.getQuotaOverview.mockResolvedValue(
      buildOverview({ canManageTeams: true, canManageMembers: false })
    )
    renderPage()
    expect(await screen.findByText('team-member')).toBeInTheDocument()
    expect(screen.getByRole('button', { name: 'Allocate' })).toBeInTheDocument()
    expect(
      screen.queryByRole('button', { name: 'Grant' })
    ).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1)
  })

  it('allocates the exact remaining quota when no cent amount matches it', async () => {
    const remaining = 2999999
    const overview = buildOverview()
    overview[0].quota_remaining = remaining
    mocks.getQuotaOverview.mockResolvedValue(overview)
    vi.mocked(allocateTeamQuota).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')
    await user.click(screen.getByRole('button', { name: 'Allocate' }))
    await screen.findByText('Allocate Quota to Team')
    await user.click(screen.getByRole('button', { name: 'All' }))
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() =>
      expect(allocateTeamQuota).toHaveBeenCalledWith(2, remaining)
    )
  })

  it('hides the parent department quota from a team-level view', async () => {
    mocks.getQuotaOverview.mockResolvedValue(
      buildOverview({
        quotaVisible: false,
        canSetBudget: false,
        canManageTeams: false,
        canManageMembers: true,
      })
    )
    renderPage()
    expect(await screen.findByText('Research')).toBeInTheDocument()
    expect(screen.getByText('team-member')).toBeInTheDocument()
    expect(screen.queryByText(/Budget:/)).not.toBeInTheDocument()
    expect(screen.queryByText(/Remaining:/)).toBeInTheDocument()
  })
})
