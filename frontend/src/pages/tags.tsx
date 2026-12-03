import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { CheckIcon, PencilIcon, PlusIcon, Trash2Icon, XIcon } from 'lucide-react'
import { Link } from 'react-router'
import { toast } from 'sonner'
import { cn } from '@/lib/utils'

import { EmptyState, PageHeader, useConfirm } from '@/components/common'
import { Button } from '@/components/ui/button'
import { Card } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from '@/components/ui/table'
import { api } from '@/lib/api'
import { TAG_COLORS, toastError } from '@/lib/format'
import { useTags } from '@/lib/queries'
import type { Tag } from '@/types/api'

function ColorPicker({ value, onChange }: { value: string; onChange: (c: string) => void }) {
  return (
    <div className="flex gap-1">
      {TAG_COLORS.map((c) => (
        <button
          key={c}
          type="button"
          className={cn('size-5 rounded-full border-2', value === c ? 'border-foreground' : 'border-transparent')}
          style={{ background: c }}
          onClick={() => onChange(c)}
        />
      ))}
    </div>
  )
}

function TagEditor({ tag, onDone }: { tag?: Tag; onDone: () => void }) {
  const qc = useQueryClient()
  const [name, setName] = useState(tag?.name ?? '')
  const [color, setColor] = useState(tag?.color || TAG_COLORS[0])
  const save = useMutation({
    mutationFn: () => (tag ? api.tags.update(tag.id, name.trim(), color) : api.tags.create(name.trim(), color)),
    onSuccess: () => {
      qc.invalidateQueries({ queryKey: ['tags'] })
      qc.invalidateQueries({ queryKey: ['nodes'] })
      onDone()
    },
    onError: toastError,
  })
  return (
    <form
      className="flex flex-wrap items-center gap-2"
      onSubmit={(e) => {
        e.preventDefault()
        if (name.trim()) save.mutate()
      }}
    >
      <Input autoFocus className="h-8 w-48" value={name} onChange={(e) => setName(e.target.value)} placeholder="标签名称" />
      <ColorPicker value={color} onChange={setColor} />
      <Button size="icon-sm" disabled={!name.trim() || save.isPending}>
        <CheckIcon />
      </Button>
      <Button type="button" size="icon-sm" variant="ghost" onClick={onDone}>
        <XIcon />
      </Button>
    </form>
  )
}

export default function TagsPage() {
  const qc = useQueryClient()
  const confirm = useConfirm()
  const { data: tags = [], isPending } = useTags()
  const [editing, setEditing] = useState<number | 'new' | null>(null)

  const remove = async (t: Tag) => {
    const ok = await confirm({
      title: `删除标签「${t.name}」？`,
      description: '节点不会被删除；使用该标签的分组规则会移除此条件。',
      destructive: true,
      confirmText: '删除',
    })
    if (!ok) return
    try {
      await api.tags.remove(t.id)
      toast.success('已删除')
      qc.invalidateQueries({ queryKey: ['tags'] })
      qc.invalidateQueries({ queryKey: ['nodes'] })
      qc.invalidateQueries({ queryKey: ['groups'] })
    } catch (e) {
      toastError(e)
    }
  }

  return (
    <>
      <PageHeader title="标签" description="一个节点可以有多个标签；分组可以按标签自动收集节点">
        <Button size="sm" onClick={() => setEditing('new')}>
          <PlusIcon />
          新建标签
        </Button>
      </PageHeader>
      <Card className="py-0">
        {editing === 'new' && (
          <div className="border-b p-3">
            <TagEditor onDone={() => setEditing(null)} />
          </div>
        )}
        {!isPending && tags.length === 0 && editing !== 'new' ? (
          <EmptyState>还没有标签</EmptyState>
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>名称</TableHead>
                <TableHead className="w-32">节点数</TableHead>
                <TableHead className="w-24" />
              </TableRow>
            </TableHeader>
            <TableBody>
              {tags.map((t) => (
                <TableRow key={t.id}>
                  <TableCell>
                    {editing === t.id ? (
                      <TagEditor tag={t} onDone={() => setEditing(null)} />
                    ) : (
                      <span className="flex items-center gap-2">
                        <span className="size-3 rounded-full" style={{ background: t.color || 'var(--muted-foreground)' }} />
                        {t.name}
                      </span>
                    )}
                  </TableCell>
                  <TableCell>
                    <Link to={`/nodes?tag=${t.id}`} className="text-primary hover:underline">
                      {t.node_count}
                    </Link>
                  </TableCell>
                  <TableCell className="text-right">
                    <Button variant="ghost" size="icon-sm" onClick={() => setEditing(t.id)}>
                      <PencilIcon />
                    </Button>
                    <Button variant="ghost" size="icon-sm" onClick={() => remove(t)}>
                      <Trash2Icon />
                    </Button>
                  </TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Card>
    </>
  )
}
