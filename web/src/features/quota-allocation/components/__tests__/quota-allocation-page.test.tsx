import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen, waitFor } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'

import {
  allocateTeamQuota,
  grantDepartmentMemberQuota,
  grantMembersQuota,
  setDepartmentBudget,
  setDepartmentMemberAllocationMode,
  setMemberAllocationMode,
  setTeamAllocationMode,
} from '../../api'
import type { QuotaDepartment, QuotaMember } from '../../types'
import { QuotaAllocationPage } from '../quota-allocation-page'

const mocks = vi.hoisted(() => ({
  getQuotaOverview: vi.fn(),
}))

vi.mock('../../api', () => ({
  getQuotaOverview: mocks.getQuotaOverview,
  setDepartmentBudget: vi.fn(),
  allocateTeamQuota: vi.fn(),
  grantMemberQuota: vi.fn(),
  grantMembersQuota: vi.fn(),
  revokeMembersQuota: vi.fn(),
  revokeTeamQuota: vi.fn(),
  revokeMemberQuota: vi.fn(),
  setTeamAllocationMode: vi.fn(),
  setMemberAllocationMode: vi.fn(),
  grantDepartmentMemberQuota: vi.fn(),
  revokeDepartmentMemberQuota: vi.fn(),
  grantDepartmentMembersQuota: vi.fn(),
  revokeDepartmentMembersQuota: vi.fn(),
  setDepartmentMemberAllocationMode: vi.fn(),
}))

interface OverviewFlags {
  canSetBudget?: boolean
  canManageTeams?: boolean
  canManageMembers?: boolean
  canManageUnassigned?: boolean
  quotaVisible?: boolean
  unassignedMembers?: QuotaMember[]
}

function buildOverview(flags: OverviewFlags = {}): QuotaDepartment[] {
  const quotaVisible = flags.quotaVisible ?? true
  return [
    {
      id: 1,
      name: 'Research',
      quota_budget: quotaVisible ? 5000000 : 0,
      quota_allocated: quotaVisible ? 2000000 : 0,
      quota_used: 0,
      quota_remaining: quotaVisible ? 3000000 : 0,
      quota_visible: quotaVisible,
      can_set_budget: flags.canSetBudget ?? true,
      can_manage_teams: flags.canManageTeams ?? true,
      unassigned_members: flags.unassignedMembers ?? [],
      can_manage_unassigned: flags.canManageUnassigned ?? true,
      teams: [
        {
          id: 2,
          department_id: 1,
          name: 'Alpha',
          quota_allocated: 2000000,
          quota_granted: 500000,
          quota_used: 0,
          quota_remaining: 1500000,
          allocation_mode: 'fixed',
          can_manage_members: flags.canManageMembers ?? true,
          members: [
            {
              id: '3',
              username: 'team-member',
              display_name: '',
              quota: 250000,
              used_quota: 0,
              org_level: '',
              allocation_mode: 'fixed',
              pool_available: 0,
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

  it('shows an inheriting member as unlimited with its pool source', async () => {
    const overview = buildOverview()
    overview[0].teams[0].members[0] = {
      ...overview[0].teams[0].members[0],
      allocation_mode: 'inherit',
      pool_scope: 'team',
      pool_name: 'Alpha',
      pool_available: 1500000,
    }
    mocks.getQuotaOverview.mockResolvedValue(overview)
    renderPage()

    expect(await screen.findByText(/Inherited from Alpha/)).toBeInTheDocument()
    // Granting a fixed amount to an inheriting member would double-fund it, so
    // only the team-level revoke action remains.
    expect(
      screen.queryByRole('button', { name: 'Grant' })
    ).not.toBeInTheDocument()
    expect(screen.getAllByRole('button', { name: 'Revoke' })).toHaveLength(1)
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

  it('allocates the exact remaining quota through the server-side all request', async () => {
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
      expect(allocateTeamQuota).toHaveBeenCalledWith(2, 0, true)
    )
  })

  it('clears the department remaining quota through the server-side all request', async () => {
    vi.mocked(setDepartmentBudget).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('Research')
    await user.click(screen.getByRole('button', { name: 'Set Budget' }))
    await screen.findByText('Set Department Budget')
    await user.click(screen.getByRole('button', { name: 'Clear remaining' }))
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() =>
      expect(setDepartmentBudget).toHaveBeenCalledWith(1, 0, true)
    )
  })

  it('sends the typed amount in quota units when the unit mode is on', async () => {
    vi.mocked(allocateTeamQuota).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')
    await user.click(screen.getByRole('button', { name: 'Allocate' }))
    await screen.findByText('Allocate Quota to Team')
    await user.click(
      screen.getByRole('button', { name: 'Enter in quota units' })
    )
    await user.type(screen.getByRole('spinbutton'), '123456')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() =>
      expect(allocateTeamQuota).toHaveBeenCalledWith(2, 123456, false)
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

  it('switches a fixed team to inherited quota after confirmation', async () => {
    vi.mocked(setTeamAllocationMode).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')

    await user.click(
      screen.getAllByRole('button', { name: 'Switch to Inherited' })[0]
    )
    expect(
      await screen.findByText('Switch This Team to Inherited Quota')
    ).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() =>
      expect(setTeamAllocationMode).toHaveBeenCalledWith(2, 'inherit')
    )
  })

  it('grants the same amount to every selected member', async () => {
    const overview = buildOverview()
    overview[0].teams[0].members = [
      overview[0].teams[0].members[0],
      {
        ...overview[0].teams[0].members[0],
        id: '4',
        username: 'second-member',
      },
    ]
    mocks.getQuotaOverview.mockResolvedValue(overview)
    vi.mocked(grantMembersQuota).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('second-member')

    await user.click(
      screen.getByRole('checkbox', { name: 'Select team-member' })
    )
    await user.click(
      screen.getByRole('checkbox', { name: 'Select second-member' })
    )
    await user.click(screen.getByRole('button', { name: 'Grant Selected' }))
    expect(
      await screen.findByText('Grant Quota to Selected Members')
    ).toBeInTheDocument()
    await user.click(
      screen.getByRole('button', { name: 'Enter in quota units' })
    )
    await user.type(screen.getByRole('spinbutton'), '500')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() =>
      expect(grantMembersQuota).toHaveBeenCalledWith(2, ['3', '4'], 500)
    )
  })

  it('switches a fixed member to inherited quota after confirmation', async () => {
    vi.mocked(setMemberAllocationMode).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('team-member')

    await user.click(
      screen.getAllByRole('button', { name: 'Switch to Inherited' })[1]
    )
    expect(
      await screen.findByText('Switch This Member to Inherited Quota')
    ).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() =>
      expect(setMemberAllocationMode).toHaveBeenCalledWith(2, '3', 'inherit')
    )
  })

  it('switches an inheriting member back to a fixed allocation', async () => {
    const overview = buildOverview()
    overview[0].teams[0].members[0] = {
      ...overview[0].teams[0].members[0],
      allocation_mode: 'inherit',
      pool_scope: 'team',
      pool_name: 'Alpha',
      pool_available: 1500000,
    }
    mocks.getQuotaOverview.mockResolvedValue(overview)
    vi.mocked(setMemberAllocationMode).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText(/Inherited from Alpha/)

    await user.click(screen.getByRole('button', { name: 'Switch to Fixed' }))
    expect(
      await screen.findByText('Switch This Member to Fixed Allocation')
    ).toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() =>
      expect(setMemberAllocationMode).toHaveBeenCalledWith(2, '3', 'fixed')
    )
  })

  it('lists team-less members and grants quota from the department pool', async () => {
    mocks.getQuotaOverview.mockResolvedValue(
      buildOverview({ unassignedMembers: [unassignedMember()] })
    )
    vi.mocked(grantDepartmentMemberQuota).mockResolvedValue({ success: true })
    const user = userEvent.setup()
    renderPage()
    expect(await screen.findByText('Not in a team')).toBeInTheDocument()
    expect(await screen.findByText('free-member')).toBeInTheDocument()

    const grants = await screen.findAllByRole('button', { name: 'Grant' })
    await user.click(grants[1])
    await screen.findByText('Grant Quota to Member')
    await user.click(
      screen.getByRole('button', { name: 'Enter in quota units' })
    )
    await user.type(screen.getByRole('spinbutton'), '700')
    await user.click(screen.getByRole('button', { name: 'Confirm' }))
    await waitFor(() =>
      expect(grantDepartmentMemberQuota).toHaveBeenCalledWith(
        1,
        '9',
        700,
        false
      )
    )
  })

  it('switches a team-less member to inherited quota', async () => {
    mocks.getQuotaOverview.mockResolvedValue(
      buildOverview({ unassignedMembers: [unassignedMember()] })
    )
    vi.mocked(setDepartmentMemberAllocationMode).mockResolvedValue({
      success: true,
    })
    const user = userEvent.setup()
    renderPage()
    await screen.findByText('free-member')

    const switches = screen.getAllByRole('button', {
      name: 'Switch to Inherited',
    })
    const lastSwitch = switches.at(-1) ?? switches[0]
    await user.click(lastSwitch)
    await screen.findByText('Switch This Member to Inherited Quota')
    await user.click(screen.getByRole('button', { name: 'Continue' }))
    await waitFor(() =>
      expect(setDepartmentMemberAllocationMode).toHaveBeenCalledWith(
        1,
        '9',
        'inherit'
      )
    )
  })
})

function unassignedMember(): QuotaMember {
  return {
    id: '9',
    username: 'free-member',
    display_name: '',
    quota: 100000,
    used_quota: 0,
    org_level: '',
    allocation_mode: 'fixed',
    pool_available: 0,
  }
}
