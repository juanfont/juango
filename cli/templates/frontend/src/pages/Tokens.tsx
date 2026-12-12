import { useCallback, useEffect, useState } from 'react'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { useBreadcrumb } from '../contexts/BreadcrumbContext'
import { getApiClient } from '../lib/api'
import type { ApiToken, ApiTokenScope } from '../lib/types'
import { ApiTokenTable } from '../components/ApiTokenTable'
import { CreateApiTokenDialog } from '../components/CreateApiTokenDialog'
import { RevokeApiTokenDialog } from '../components/RevokeApiTokenDialog'
import { Alert, AlertDescription } from '../components/ui/alert'
import { Button } from '../components/ui/button'
import { Plus } from 'lucide-react'

// Tokens is where a signed-in person makes and revokes their own API tokens.
export default function Tokens() {
  const { setItems } = useBreadcrumb()
  const [tokens, setTokens] = useState<ApiToken[]>([])
  const [scopes, setScopes] = useState<ApiTokenScope[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [revoking, setRevoking] = useState<ApiToken | null>(null)

  useEffect(() => {
    setItems([{ label: 'API tokens' }])
    return () => setItems([])
  }, [setItems])

  const load = useCallback(async () => {
    try {
      const api = getApiClient()
      const [list, available] = await Promise.all([api.getApiTokens(), api.getApiTokenScopes()])
      setTokens(list)
      setScopes(available)
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load your API tokens')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const revoke = async (token: ApiToken) => {
    setRevoking(null)
    try {
      await getApiClient().revokeApiToken(token.id)
      toast.success(`Revoked “${token.name}”`)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to revoke the token')
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">API tokens</h1>
          <p className="text-muted-foreground">
            Tokens let scripts use the API as you. Send one as <code>Authorization: Bearer &lt;token&gt;</code>.{' '}
            <Link to="/api-docs" className="text-primary underline underline-offset-2">
              See what the API offers
            </Link>
            .
          </p>
        </div>
        <Button onClick={() => setCreating(true)}>
          <Plus className="mr-2 h-4 w-4" />
          New token
        </Button>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {!loading && (
        <ApiTokenTable tokens={tokens} onRevoke={setRevoking} empty="You have no API tokens yet." />
      )}

      <CreateApiTokenDialog
        open={creating}
        onOpenChange={setCreating}
        scopes={scopes}
        create={(request) => getApiClient().createApiToken(request)}
        onCreated={load}
      />
      <RevokeApiTokenDialog token={revoking} onCancel={() => setRevoking(null)} onConfirm={revoke} />
    </div>
  )
}
