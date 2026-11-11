import { render, screen } from '@testing-library/react'
import { describe, expect, it, vi } from 'vitest'

import { OrganizationManageDialog } from '../dialogs/organization-manage-dialog'

vi.mock('../../api', () => ({
  getOrganizationTree: vi.fn().mockResolvedValue([
    {
      id: 1,
      name: 'Research',
      teams: [
        { id: 1, department_id: 1, name: 'Alpha' },
        { id: 2, department_id: 1, name: 'Beta' },
      ],
    },
    {
      id: 2,
      name: 'Operations',
      teams: null,
    },
  ]),
  createDepartment: vi.fn(),
  updateDepartment: vi.fn(),
  deleteDepartment: vi.fn(),
  createTeam: vi.fn(),
  updateTeam: vi.fn(),
  deleteTeam: vi.fn(),
}))

function renderDialog() {
  return render(<OrganizationManageDialog open onOpenChange={() => {}} />)
}

describe('OrganizationManageDialog', () => {
  it('renders departments and teams from the organization tree', async () => {
    renderDialog()
    expect(
      await screen.findByText('Organization Structure')
    ).toBeInTheDocument()
    expect((await screen.findAllByText('Research')).length).toBeGreaterThan(0)
    expect(await screen.findByText('Alpha')).toBeInTheDocument()
    expect((await screen.findAllByText('Operations')).length).toBeGreaterThan(0)
  })

  it('does not expose a billing ratio for teams', async () => {
    renderDialog()
    await screen.findByText('Alpha')
    expect(screen.queryByText('Billing Ratio')).not.toBeInTheDocument()
  })
})
