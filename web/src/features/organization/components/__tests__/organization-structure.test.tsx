import { QueryClient, QueryClientProvider } from '@tanstack/react-query'
import { render, screen } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { describe, expect, it, vi } from 'vitest'

import { createDepartment } from '../../../users/api'
import { OrganizationStructure } from '../organization-structure'

vi.mock('../../../users/api', () => ({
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
  createDepartment: vi.fn().mockResolvedValue({ success: true }),
  updateDepartment: vi.fn(),
  deleteDepartment: vi.fn(),
  createTeam: vi.fn(),
  updateTeam: vi.fn(),
  deleteTeam: vi.fn(),
  setDepartmentStatus: vi.fn(),
  setTeamStatus: vi.fn(),
}))

function renderStructure() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  })
  return render(
    <QueryClientProvider client={client}>
      <OrganizationStructure />
    </QueryClientProvider>
  )
}

describe('OrganizationStructure', () => {
  it('renders departments and teams from the organization tree', async () => {
    renderStructure()
    expect(await screen.findByText('Departments')).toBeInTheDocument()
    expect((await screen.findAllByText('Research')).length).toBeGreaterThan(0)
    expect(await screen.findByText('Alpha')).toBeInTheDocument()
    expect((await screen.findAllByText('Operations')).length).toBeGreaterThan(0)
  })

  it('does not expose a billing ratio for teams', async () => {
    renderStructure()
    await screen.findByText('Alpha')
    expect(screen.queryByText('Billing Ratio')).not.toBeInTheDocument()
  })

  it('creates a department with the trimmed name and clears the input', async () => {
    const user = userEvent.setup()
    renderStructure()

    const input = await screen.findByLabelText('Department name')
    await user.type(input, '  Marketing  ')
    await user.click(screen.getAllByRole('button', { name: 'Add' })[0])

    expect(vi.mocked(createDepartment)).toHaveBeenCalledWith({
      name: 'Marketing',
    })
    expect(input).toHaveValue('')
  })
})
