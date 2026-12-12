import type { ApiToken } from '../lib/types'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from './ui/alert-dialog'

interface RevokeApiTokenDialogProps {
  // The token to revoke, null while nothing is being asked.
  token: ApiToken | null
  onCancel: () => void
  onConfirm: (token: ApiToken) => void
}

// RevokeApiTokenDialog asks before revoking, since a revoked token can't be brought back.
export function RevokeApiTokenDialog({ token, onCancel, onConfirm }: RevokeApiTokenDialogProps) {
  return (
    <AlertDialog open={token !== null} onOpenChange={(open) => !open && onCancel()}>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Revoke “{token?.name}”?</AlertDialogTitle>
          <AlertDialogDescription>
            Whatever uses this token stops working at once. A revoked token can't be brought back.
          </AlertDialogDescription>
        </AlertDialogHeader>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction onClick={() => token && onConfirm(token)}>Revoke</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  )
}
