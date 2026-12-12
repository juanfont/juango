import { useCallback, useEffect, useState } from 'react'
import { toast } from 'sonner'
import { useBreadcrumb } from '../../contexts/BreadcrumbContext'
import { getApiClient } from '../../lib/api'
import type { AdminApiToken, ApiToken } from '../../lib/types'
import { AdminGuard } from '../../components/AdminGuard'
import { ApiTokenTable } from '../../components/ApiTokenTable'
import { RevokeApiTokenDialog } from '../../components/RevokeApiTokenDialog'
import { Alert, AlertDescription } from '../../components/ui/alert'

function TokensContent() {
  const { setItems } = useBreadcrumb()
  const [tokens, setTokens] = useState<AdminApiToken[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [revoking, setRevoking] = useState<ApiToken | null>(null)

  useEffect(() => {
    setItems([{ label: 'Admin', href: '/' }, { label: 'API tokens' }])
    return () => setItems([])
  }, [setItems])

  const load = useCallback(async () => {
    try {
      setTokens(await getApiClient().getAllApiTokens())
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load the API tokens')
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
      await getApiClient().adminRevokeApiToken(token.id)
      toast.success(`Revoked “${token.name}”`)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to revoke the token')
    }
  }

  return (
    <div className="space-y-6">
      <div>
        <h1 className="text-2xl font-bold">API tokens</h1>
        <p className="text-muted-foreground">Everyone's API tokens. Revoking one is recorded in the audit log.</p>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {!loading && (
        <ApiTokenTable tokens={tokens} showOwner onRevoke={setRevoking} empty="Nobody has an API token yet." />
      )}

      <RevokeApiTokenDialog token={revoking} onCancel={() => setRevoking(null)} onConfirm={revoke} />
    </div>
  )
}

export default function AdminTokens() {
  return (
    <AdminGuard>
      <TokensContent />
    </AdminGuard>
  )
}
