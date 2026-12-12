import { describe, it, expect, vi, beforeEach } from 'vitest'
import { render, screen, within } from '@testing-library/react'
import userEvent from '@testing-library/user-event'
import { MemoryRouter } from 'react-router-dom'
import { BreadcrumbProvider } from '../contexts/BreadcrumbContext'
import type { ApiToken } from '../lib/types'
import Tokens from './Tokens'

const api = {
  getApiTokens: vi.fn(),
  getApiTokenScopes: vi.fn(),
  createApiToken: vi.fn(),
  revokeApiToken: vi.fn(),
}

vi.mock('../lib/api', () => ({ getApiClient: () => api }))

const token = (over: Partial<ApiToken>): ApiToken => ({
  id: 'token-1',
  name: 'reporting script',
  token_hint: 'Ab12',
  scopes: ['profile:read'],
  status: 'active',
  expires_at: '2030-01-01T00:00:00Z',
  created_at: '2029-01-01T00:00:00Z',
  last_used_at: null,
  revoked_at: null,
  ...over,
})

const renderPage = () =>
  render(
    <MemoryRouter>
      <BreadcrumbProvider>
        <Tokens />
      </BreadcrumbProvider>
    </MemoryRouter>
  )

beforeEach(() => {
  vi.clearAllMocks()
  api.getApiTokens.mockResolvedValue([])
  api.getApiTokenScopes.mockResolvedValue([{ scope: 'profile:read', description: 'Read your name and email' }])
})

describe('Tokens', () => {
  it('says so when there are no tokens', async () => {
    renderPage()
    expect(await screen.findByText('You have no API tokens yet.')).toBeInTheDocument()
  })

  it('lists tokens by their last characters, and offers to revoke only the active ones', async () => {
    api.getApiTokens.mockResolvedValue([
      token({}),
      token({ id: 'token-2', name: 'old script', token_hint: 'Zz99', status: 'revoked' }),
    ])
    renderPage()

    const active = (await screen.findByText('reporting script')).closest('tr')!
    expect(within(active).getByText('…Ab12')).toBeInTheDocument()
    expect(within(active).getByText('Never')).toBeInTheDocument()
    expect(within(active).getByRole('button', { name: 'Revoke' })).toBeInTheDocument()

    const revoked = screen.getByText('old script').closest('tr')!
    expect(within(revoked).queryByRole('button', { name: 'Revoke' })).not.toBeInTheDocument()
  })

  it('creates a token and shows it once', async () => {
    api.createApiToken.mockResolvedValue({ token: 'jgo_the-secret', api_token: token({}) })
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'New token' }))

    // Nothing to create until it has a name and a scope.
    const create = screen.getByRole('button', { name: 'Create token' })
    expect(create).toBeDisabled()
    await user.type(screen.getByLabelText('Name'), 'reporting script')
    await user.click(screen.getByRole('checkbox'))
    await user.selectOptions(screen.getByLabelText('Expires in'), '90')
    await user.click(create)

    expect(api.createApiToken).toHaveBeenCalledWith({
      name: 'reporting script',
      scopes: ['profile:read'],
      expires_in_days: 90,
    })
    expect(await screen.findByTestId('new-token')).toHaveTextContent('jgo_the-secret')

    // Closing the dialog forgets the token: opening it again starts empty.
    await user.click(screen.getByRole('button', { name: 'Done' }))
    expect(screen.queryByText('jgo_the-secret')).not.toBeInTheDocument()
    await user.click(screen.getByRole('button', { name: 'New token' }))
    expect(screen.queryByTestId('new-token')).not.toBeInTheDocument()
    expect(screen.getByLabelText('Name')).toHaveValue('')
  })

  it('shows why a token could not be created', async () => {
    api.createApiToken.mockRejectedValue(new Error('The maximum of 20 active API tokens is reached. Revoke one first.'))
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'New token' }))
    await user.type(screen.getByLabelText('Name'), 'one too many')
    await user.click(screen.getByRole('checkbox'))
    await user.click(screen.getByRole('button', { name: 'Create token' }))

    expect(await screen.findByText(/maximum of 20 active API tokens/)).toBeInTheDocument()
  })

  it('revokes a token only after being asked', async () => {
    api.getApiTokens.mockResolvedValue([token({})])
    api.revokeApiToken.mockResolvedValue(undefined)
    const user = userEvent.setup()
    renderPage()

    await user.click(await screen.findByRole('button', { name: 'Revoke' }))
    expect(api.revokeApiToken).not.toHaveBeenCalled()

    await user.click(within(screen.getByRole('alertdialog')).getByRole('button', { name: 'Revoke' }))
    expect(api.revokeApiToken).toHaveBeenCalledWith('token-1')
  })
})
