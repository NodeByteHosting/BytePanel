'use client'

import { useState, useTransition } from 'react'

import { useRouter } from 'next/navigation'

import { useDirty } from '@/packages/core/hooks/use-dirty'
import type { AdminOauthClient } from '@/packages/core/types/admin'
import { CopyButton } from '@/packages/ui/components/panel/copy-button'
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/packages/ui/components/ui/alert-dialog'
import { Button } from '@/packages/ui/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from '@/packages/ui/components/ui/dialog'
import { Input } from '@/packages/ui/components/ui/input'
import { Label } from '@/packages/ui/components/ui/label'
import { Spinner } from '@/packages/ui/components/ui/spinner'
import { Textarea } from '@/packages/ui/components/ui/textarea'
import { Pencil, Plus, RefreshCw } from 'lucide-react'
import { useTranslations } from 'next-intl'
import { toast } from 'sonner'

import { SecretDialog } from '../_components/secret-dialog'
import {
  regenerateOauthSecretAction,
  saveOauthClientAction,
} from '../system-actions'

function ClientIdRow({ id }: { id: string }) {
  const t = useTranslations('admin.oauthClients')
  return (
    <div className="grid gap-1.5">
      <p className="text-sm font-medium">{t('clientId')}</p>
      <div className="flex items-center gap-2 rounded-xl border border-border/60 bg-muted/40 py-1 pl-3 pr-1">
        <code className="min-w-0 flex-1 select-all break-all font-mono text-xs">
          {id}
        </code>
        <CopyButton value={id} />
      </div>
    </div>
  )
}

export function OauthClientDialog({
  client,
}: {
  client: AdminOauthClient | null
}) {
  const t = useTranslations('admin.oauthClients')
  const tCommon = useTranslations('admin.common')
  const router = useRouter()
  const [open, setOpen] = useState(false)
  const [name, setName] = useState(client?.name ?? '')
  const [uris, setUris] = useState(client?.redirect_uris.join('\n') ?? '')
  const [errors, setErrors] = useState<Record<string, string>>({})
  const { dirty, markSaved } = useDirty({ name, uris })
  const [created, setCreated] = useState<{ id: string; secret: string } | null>(
    null
  )
  const [pending, start] = useTransition()

  const save = (event: React.FormEvent) => {
    event.preventDefault()
    start(async () => {
      const result = await saveOauthClientAction(client?.id ?? null, {
        name: name.trim(),
        redirect_uris: uris
          .split(/[\s,]+/)
          .map((entry) => entry.trim())
          .filter(Boolean),
      })
      if (!result.ok) {
        const mapped: Record<string, string> = {}
        for (const [key, message] of Object.entries(result.fieldErrors))
          mapped[key.replace(/\.\d+$/, '')] = message
        setErrors(mapped)
        if (result.error) toast.error(result.error)
        return
      }
      setErrors({})
      setOpen(false)
      if (result.data.secret) {
        setCreated({ id: result.data.id, secret: result.data.secret })
        setName('')
        setUris('')
      } else {
        toast.success(result.message)
      }
      markSaved()
      router.refresh()
    })
  }

  return (
    <>
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          {client ? (
            <Button
              variant="ghost"
              size="icon"
              className="size-8 rounded-full text-muted-foreground"
              aria-label={tCommon('edit')}
            >
              <Pencil className="size-4" />
            </Button>
          ) : (
            <Button className="rounded-full">
              <Plus className="size-4" />
              {t('new')}
            </Button>
          )}
        </DialogTrigger>
        <DialogContent className="sm:max-w-lg">
          <DialogHeader>
            <DialogTitle>
              {client ? t('editTitle', { name: client.name }) : t('new')}
            </DialogTitle>
            <DialogDescription>{t('dialogHint')}</DialogDescription>
          </DialogHeader>
          <form onSubmit={save} className="grid gap-4">
            {client && <ClientIdRow id={client.id} />}
            <div className="grid gap-2">
              <Label htmlFor="oauth-name">{t('name')}</Label>
              <Input
                id="oauth-name"
                value={name}
                onChange={(event) => setName(event.target.value)}
                className="h-11"
                maxLength={255}
                required
              />
              {errors.name && (
                <p className="text-sm text-destructive">{errors.name}</p>
              )}
            </div>
            <div className="grid gap-2">
              <Label htmlFor="oauth-uris">{t('redirects')}</Label>
              <Textarea
                id="oauth-uris"
                value={uris}
                onChange={(event) => setUris(event.target.value)}
                rows={4}
                placeholder="https://app.example.com/oauth/callback"
                className="font-mono text-xs"
                required
              />
              {errors.redirect_uris ? (
                <p className="text-sm text-destructive">
                  {errors.redirect_uris}
                </p>
              ) : (
                <p className="text-xs text-muted-foreground">
                  {t('redirectsHint')}
                </p>
              )}
            </div>
            <Button
              type="submit"
              className="h-11 rounded-full"
              disabled={pending || (!!client && !dirty)}
            >
              {pending && <Spinner />}
              {client ? tCommon('save') : t('create')}
            </Button>
          </form>
        </DialogContent>
      </Dialog>
      <SecretDialog
        secret={created?.secret ?? null}
        title={t('createdTitle')}
        label={t('secret')}
        extra={created && <ClientIdRow id={created.id} />}
        onClose={() => setCreated(null)}
      />
    </>
  )
}

export function RegenerateSecretButton({
  client,
}: {
  client: AdminOauthClient
}) {
  const t = useTranslations('admin.oauthClients')
  const tCommon = useTranslations('common')
  const [secret, setSecret] = useState<string | null>(null)
  const [pending, start] = useTransition()

  const regenerate = () =>
    start(async () => {
      const result = await regenerateOauthSecretAction(client.id)
      if (!result.ok) {
        toast.error(result.error)
        return
      }
      setSecret(result.data.secret)
    })

  return (
    <>
      <AlertDialog>
        <AlertDialogTrigger asChild>
          <Button
            variant="ghost"
            size="icon"
            className="size-8 rounded-full text-muted-foreground"
            aria-label={t('regenerate')}
            title={t('regenerate')}
            disabled={pending}
          >
            {pending ? <Spinner /> : <RefreshCw className="size-4" />}
          </Button>
        </AlertDialogTrigger>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>
              {t('regenerateTitle', { name: client.name })}
            </AlertDialogTitle>
            <AlertDialogDescription>
              {t('regenerateConfirm')}
            </AlertDialogDescription>
          </AlertDialogHeader>
          <AlertDialogFooter>
            <AlertDialogCancel>{tCommon('cancel')}</AlertDialogCancel>
            <AlertDialogAction onClick={regenerate}>
              {t('regenerate')}
            </AlertDialogAction>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
      <SecretDialog
        secret={secret}
        title={t('newSecretTitle')}
        label={t('secret')}
        extra={<ClientIdRow id={client.id} />}
        onClose={() => setSecret(null)}
      />
    </>
  )
}
