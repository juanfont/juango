import { useCallback, useEffect, useState } from 'react'
import { format } from 'date-fns'
import { Link } from 'react-router-dom'
import { toast } from 'sonner'
import { useBreadcrumb } from '../../contexts/BreadcrumbContext'
import { getApiClient } from '../../lib/api'
import type { ApiTokenScope, ServiceAccount } from '../../lib/types'
import { AdminGuard } from '../../components/AdminGuard'
import { CreateApiTokenDialog } from '../../components/CreateApiTokenDialog'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '../../components/ui/alert-dialog'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '../../components/ui/dialog'
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from '../../components/ui/table'
import { Alert, AlertDescription } from '../../components/ui/alert'
import { Badge } from '../../components/ui/badge'
import { Button } from '../../components/ui/button'
import { Input } from '../../components/ui/input'
import { Label } from '../../components/ui/label'
import { Textarea } from '../../components/ui/textarea'
import { Plus } from 'lucide-react'

interface CreateServiceAccountDialogProps {
  open: boolean
  onOpenChange: (open: boolean) => void
  onCreated: () => void
}

function CreateServiceAccountDialog({ open, onOpenChange, onCreated }: CreateServiceAccountDialogProps) {
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState<string | null>(null)

  useEffect(() => {
    if (open) {
      setName('')
      setDescription('')
      setError(null)
    }
  }, [open])

  const submit = async () => {
    setSaving(true)
    setError(null)
    try {
      await getApiClient().createServiceAccount({ name: name.trim(), description: description.trim() })
      onCreated()
      onOpenChange(false)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to create the service account')
    } finally {
      setSaving(false)
    }
  }

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>New service account</DialogTitle>
          <DialogDescription>
            A service account stands for a program, such as a CI job. It can't sign in, is never an admin, and acts only
            through the API tokens you issue for it.
          </DialogDescription>
        </DialogHeader>
        <div className="space-y-4">
          <div className="space-y-2">
            <Label htmlFor="account-name">Name</Label>
            <Input id="account-name" value={name} maxLength={100} onChange={(e) => setName(e.target.value)} />
          </div>
          <div className="space-y-2">
            <Label htmlFor="account-description">What it is for, and who answers for it</Label>
            <Textarea
              id="account-description"
              value={description}
              maxLength={500}
              onChange={(e) => setDescription(e.target.value)}
            />
          </div>
          {error && (
            <Alert variant="destructive">
              <AlertDescription>{error}</AlertDescription>
            </Alert>
          )}
        </div>
        <DialogFooter>
          <Button variant="outline" onClick={() => onOpenChange(false)}>
            Cancel
          </Button>
          <Button onClick={submit} disabled={saving || !name.trim() || !description.trim()}>
            Create service account
          </Button>
        </DialogFooter>
      </DialogContent>
    </Dialog>
  )
}

function ServiceAccountsContent() {
  const { setItems } = useBreadcrumb()
  const [accounts, setAccounts] = useState<ServiceAccount[]>([])
  const [scopes, setScopes] = useState<ApiTokenScope[]>([])
  const [loading, setLoading] = useState(true)
  const [error, setError] = useState<string | null>(null)
  const [creating, setCreating] = useState(false)
  const [issuingFor, setIssuingFor] = useState<ServiceAccount | null>(null)
  const [disabling, setDisabling] = useState<ServiceAccount | null>(null)

  useEffect(() => {
    setItems([{ label: 'Admin', href: '/' }, { label: 'Service accounts' }])
    return () => setItems([])
  }, [setItems])

  const load = useCallback(async () => {
    try {
      const api = getApiClient()
      const [list, available] = await Promise.all([api.getServiceAccounts(), api.getApiTokenScopes()])
      setAccounts(list)
      setScopes(available)
      setError(null)
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Failed to load the service accounts')
    } finally {
      setLoading(false)
    }
  }, [])

  useEffect(() => {
    load()
  }, [load])

  const disable = async (account: ServiceAccount) => {
    setDisabling(null)
    try {
      await getApiClient().disableServiceAccount(account.id)
      toast.success(`Disabled “${account.name}”`)
      await load()
    } catch (err) {
      toast.error(err instanceof Error ? err.message : 'Failed to disable the service account')
    }
  }

  return (
    <div className="space-y-6">
      <div className="flex items-start justify-between gap-4">
        <div>
          <h1 className="text-2xl font-bold">Service accounts</h1>
          <p className="text-muted-foreground">
            Accounts for programs. Each acts through its own API tokens, listed with everyone's under{' '}
            <Link to="/admin/tokens" className="text-primary underline underline-offset-2">
              API tokens
            </Link>
            .
          </p>
        </div>
        <Button onClick={() => setCreating(true)}>
          <Plus className="mr-2 h-4 w-4" />
          New service account
        </Button>
      </div>

      {error && (
        <Alert variant="destructive">
          <AlertDescription>{error}</AlertDescription>
        </Alert>
      )}

      {!loading && accounts.length === 0 && (
        <p className="rounded-md border p-6 text-sm text-muted-foreground">There are no service accounts yet.</p>
      )}

      {accounts.length > 0 && (
        <div className="rounded-md border">
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>Name</TableHead>
                <TableHead>What it is for</TableHead>
                <TableHead>Status</TableHead>
                <TableHead>Created</TableHead>
                <TableHead className="text-right">Actions</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {accounts.map((account) => (
                <TableRow key={account.id}>
                  <TableCell className="font-medium">{account.name}</TableCell>
                  <TableCell className="max-w-md whitespace-normal text-sm text-muted-foreground">
                    {account.description}
                  </TableCell>
                  <TableCell>
                    <Badge variant={account.active ? 'default' : 'secondary'}>{account.active ? 'active' : 'disabled'}</Badge>
                  </TableCell>
                  <TableCell>{format(new Date(account.created_at), 'PP')}</TableCell>
                  <TableCell className="space-x-2 text-right">
                    {account.active && (
                      <>
                        <Button variant="outline" size="sm" onClick={() => setIssuingFor(account)}>
                          New token
                        </Button>
                        <Button variant="outline" size="sm" onClick={() => setDisabling(account)}>
                          Disable
                        </Button>
                      </>
                    )}
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        </div>
      )}

      <CreateServiceAccountDialog open={creating} onOpenChange={setCreating} onCreated={load} />

      <CreateApiTokenDialog
        open={issuingFor !== null}
        onOpenChange={(open) => !open && setIssuingFor(null)}
        scopes={scopes}
        actsAs={`the service account “${issuingFor?.name ?? ''}”`}
        create={(request) => getApiClient().createServiceAccountToken(issuingFor!.id, request)}
        onCreated={load}
      />

      <AlertDialog open={disabling !== null} onOpenChange={(open) => !open && setDisabling(null)}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Disable “{disabling?.name}”?</AlertDialogTitle>
            <AlertDialogDescription>
              All of its API tokens stop working at once. A disabled service account can't be enabled again.
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>Cancel</AlertDialogCancel>
            <AlertDialogAction onClick={() => disabling && disable(disabling)}>Disable</AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </div>
  )
}

export default function ServiceAccounts() {
  return (
    <AdminGuard>
      <ServiceAccountsContent />
    </AdminGuard>
  )
}
