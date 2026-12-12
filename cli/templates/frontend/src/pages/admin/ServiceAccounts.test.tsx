import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { BreadcrumbProvider } from '../../contexts/BreadcrumbContext'
import type { ServiceAccount } from '../../lib/types'
import ServiceAccounts from './ServiceAccounts'

const api = {
  getServiceAccounts: vi.fn(),
  getApiTokenScopes: vi.fn(),
  createServiceAccount: vi.fn(),
  disableServiceAccount: vi.fn(),
  createServiceAccountToken: vi.fn(),
}

vi.mock('../../lib/api', () => ({ getApiClient: () => api }))

// The page is for admins in admin mode; the guard has its own tests to pass.
vi.mock('../../components/AdminGuard', () => ({
  AdminGuard: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}))

const account = (over: Partial<ServiceAccount>): ServiceAccount => ({
  id: 'account-1',
  name: 'CI pipeline',
  description: 'Uploads build reports. Owned by the platform team.',
  active: true,
  created_at: '2029-01-01T00:00:00Z',
  disabled_at: null,
  ...over,
})

const renderPage = () =>
  render(
    <MemoryRouter>
      <BreadcrumbProvider>
        <ServiceAccounts />
      </BreadcrumbProvider>
    </MemoryRouter>
  )

beforeEach(() => {
  vi.clearAllMocks()
  api.getServiceAccounts.mockResolvedValue([])
  api.getApiTokenScopes.mockResolvedValue([{ scope: 'profile:read', description: 'Read your name and email' }])
})

describe('ServiceAccounts', () => {
  it('lists accounts, and offers nothing for a disabled one', async () => {
    api.getServiceAccounts.mockResolvedValue([
      account({}),
      account({ id: 'account-2', name: 'Old importer', active: false, disabled_at: '2029-06-01T00:00:00Z' }),
    ])
    renderPage()

    const live = (await screen.findByText('CI pipeline')).closest('tr')!
    expect(within(live).getByText('active')).toBeInTheDocument()
    expect(within(live).getByRole('button', { name: 'New token' })).toBeInTheDocument()

    const off = screen.getByText('Old importer').closest('tr')!
    expect(within(off).getByText('disabled')).toBeInTheDocument()
    expect(within(off).queryByRole('button')).not.toBeInTheDocument()
  })

  it('creates an account once it has a name and a purpose', async () => {
    api.createServiceAccount.mockResolvedValue(account({}))
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'New service account' }))
    const create = screen.getByRole('button', { name: 'Create service account' })
    await user.type(screen.getByLabelText('Name'), 'CI pipeline')
    expect(create).toBeDisabled()
    await user.type(screen.getByLabelText('What it is for, and who answers for it'), 'Uploads build reports.')
    await user.click(create)

    expect(api.createServiceAccount).toHaveBeenCalledWith({ name: 'CI pipeline', description: 'Uploads build reports.' })
  })

  it('issues a token for an account and shows it once', async () => {
    api.getServiceAccounts.mockResolvedValue([account({})])
    api.createServiceAccountToken.mockResolvedValue({ token: 'jgo_the-accounts-secret', api_token: {} })
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'New token' }))
    expect(screen.getByText(/acts as the service account “CI pipeline”/)).toBeInTheDocument()
    await user.type(screen.getByLabelText('Name'), 'pipeline')
    await user.click(screen.getByRole('checkbox'))
    await user.click(screen.getByRole('button', { name: 'Create token' }))

    expect(api.createServiceAccountToken).toHaveBeenCalledWith('account-1', {
      name: 'pipeline',
      scopes: ['profile:read'],
      expires_in_days: 30,
    })
    expect(await screen.findByTestId('new-token')).toHaveTextContent('jgo_the-accounts-secret')
  })

  it('disables an account only after being asked', async () => {
    api.getServiceAccounts.mockResolvedValue([account({})])
    api.disableServiceAccount.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'Disable' }))
    expect(api.disableServiceAccount).not.toHaveBeenCalled()

    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Disable' }))
    expect(api.disableServiceAccount).toHaveBeenCalledWith('account-1')
  })
})
