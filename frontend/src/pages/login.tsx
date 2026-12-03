import { useState, type FormEvent } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { AnchorIcon } from 'lucide-react'

import { Button } from '@/components/ui/button'
import { Card, CardContent, CardDescription, CardHeader, CardTitle } from '@/components/ui/card'
import { Input } from '@/components/ui/input'
import { Label } from '@/components/ui/label'
import { api } from '@/lib/api'
import { toastError } from '@/lib/format'
import type { AuthStatus } from '@/types/api'

export default function LoginPage({ status }: { status: AuthStatus }) {
  const qc = useQueryClient()
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const setup = status.setup_required

  const submit = useMutation({
    mutationFn: async () => {
      if (setup) {
        if (password !== confirm) throw new Error('两次输入的密码不一致')
        await api.auth.setPassword('', password)
      } else {
        await api.auth.login(password)
      }
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ['auth'] }),
    onError: toastError,
  })

  const onSubmit = (e: FormEvent) => {
    e.preventDefault()
    submit.mutate()
  }

  return (
    <div className="bg-muted/40 flex min-h-svh items-center justify-center p-4">
      <Card className="w-full max-w-sm">
        <CardHeader className="items-center text-center">
          <span className="bg-primary text-primary-foreground mx-auto mb-2 flex size-10 items-center justify-center rounded-xl">
            <AnchorIcon className="size-5" />
          </span>
          <CardTitle>泊口 · BerthPort</CardTitle>
          <CardDescription>
            {setup ? '管理后台已对外开放，请先设置管理员密码（仅限在本机操作）' : '请输入管理员密码'}
          </CardDescription>
        </CardHeader>
        <CardContent>
          <form className="space-y-4" onSubmit={onSubmit}>
            <div className="space-y-2">
              <Label htmlFor="pw">密码</Label>
              <Input id="pw" type="password" autoFocus value={password} onChange={(e) => setPassword(e.target.value)} />
            </div>
            {setup && (
              <div className="space-y-2">
                <Label htmlFor="pw2">确认密码</Label>
                <Input id="pw2" type="password" value={confirm} onChange={(e) => setConfirm(e.target.value)} />
              </div>
            )}
            <Button className="w-full" disabled={!password || submit.isPending}>
              {setup ? '设置并进入' : '登录'}
            </Button>
          </form>
        </CardContent>
      </Card>
    </div>
  )
}
