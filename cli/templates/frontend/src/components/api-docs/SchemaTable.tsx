import { Badge } from "@/components/ui/badge"
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "@/components/ui/table"
import type { SchemaField } from "@/lib/openapi"

interface SchemaTableProps {
  fields: SchemaField[]
  caption?: string
}

// SchemaTable lists the fields of a JSON object, one row each.
export function SchemaTable({ fields, caption }: SchemaTableProps) {
  if (fields.length === 0) return null
  return (
    <div className="rounded-md border">
      <Table aria-label={caption}>
        <TableHeader>
          <TableRow>
            <TableHead>Field</TableHead>
            <TableHead>Type</TableHead>
            <TableHead>Description</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {fields.map((field) => (
            <TableRow key={field.name}>
              <TableCell className="whitespace-nowrap align-top font-mono text-xs">
                <span>{field.name}</span>
                {field.required && (
                  <Badge variant="outline" className="ml-2 border-destructive/40 px-1 py-0 text-[10px] text-destructive">
                    required
                  </Badge>
                )}
              </TableCell>
              <TableCell className="max-w-56 whitespace-normal break-words align-top font-mono text-xs text-muted-foreground">
                {field.type}
              </TableCell>
              <TableCell className="whitespace-normal align-top text-sm">
                {field.description}
                {field.constraints.length > 0 && (
                  <span className="block text-xs text-muted-foreground">{field.constraints.join(" · ")}</span>
                )}
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  )
}
