'use client'

import Link from 'next/link'
import { usePathname } from 'next/navigation'

import { logoutAction } from '@/app/(auth)/actions'
import { HELP_CENTER_URL } from '@/packages/core/constants/links'
import { ADMIN_SECTIONS, canAny } from '@/packages/core/lib/permissions'
import type { PanelConfig, User } from '@/packages/core/types/api'
import { Logo } from '@/packages/ui/components/logo'
import {
  Avatar,
  AvatarFallback,
  AvatarImage,
} from '@/packages/ui/components/ui/avatar'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuLabel,
  DropdownMenuSeparator,
  DropdownMenuTrigger,
} from '@/packages/ui/components/ui/dropdown-menu'
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarRail,
} from '@/packages/ui/components/ui/sidebar'
import {
  Ban,
  BookOpen,
  ChevronsUpDown,
  Coins,
  Cpu,
  CreditCard,
  FolderTree,
  Gift,
  Handshake,
  HardDrive,
  KeyRound,
  KeySquare,
  Landmark,
  LayoutDashboard,
  LifeBuoy,
  ListPlus,
  LockKeyhole,
  LogOut,
  type LucideIcon,
  MailOpen,
  Megaphone,
  MessagesSquare,
  Package,
  Puzzle,
  Radar,
  Receipt,
  ScrollText,
  Server,
  Settings2,
  ShieldCheck,
  ShoppingBag,
  ShoppingCart,
  SlidersHorizontal,
  TicketPercent,
  Timer,
  UserRound,
  Users,
  Wallet,
} from 'lucide-react'
import { useTranslations } from 'next-intl'

interface NavItem {
  href: string
  label: string
  icon: LucideIcon
  external?: boolean
}

function initials(user: User) {
  return (
    (
      (user.first_name?.[0] ?? '') + (user.last_name?.[0] ?? '')
    ).toUpperCase() || user.email[0].toUpperCase()
  )
}

export function AppSidebar({
  user,
  features,
}: {
  user: User
  features?: PanelConfig['features'] | null
}) {
  const t = useTranslations('nav')
  const pathname = usePathname()

  const clientNav: NavItem[] = [
    { href: '/dashboard', label: t('dashboard'), icon: LayoutDashboard },
    { href: '/services', label: t('services'), icon: Server },
    { href: '/invoices', label: t('invoices'), icon: CreditCard },
    { href: '/tickets', label: t('tickets'), icon: LifeBuoy },
    features?.knowledgebase
      ? { href: '/help', label: t('help'), icon: BookOpen }
      : { href: HELP_CENTER_URL, label: t('help'), icon: BookOpen, external: true },
    ...(features?.announcements
      ? [{ href: '/announcements', label: t('announcements'), icon: Megaphone }]
      : []),
    ...(features?.looking_glass
      ? [{ href: '/looking-glass', label: t('lookingGlass'), icon: Radar }]
      : []),
    { href: '/store', label: t('store'), icon: ShoppingBag },
    { href: '/account', label: t('account'), icon: UserRound },
  ]

  const tAdmin = useTranslations('admin.nav')
  const adminIcons: Record<(typeof ADMIN_SECTIONS)[number]['key'], LucideIcon> =
    {
      users: Users,
      services: Server,
      invoices: Receipt,
      tickets: MessagesSquare,
      orders: ShoppingCart,
      products: Package,
      settings: Settings2,
      categories: FolderTree,
      configOptions: SlidersHorizontal,
      templates: MailOpen,
      coupons: TicketPercent,
      currencies: Coins,
      taxRates: Landmark,
      roles: KeyRound,
      gateways: Wallet,
      servers: HardDrive,
      extensions: Puzzle,
      logs: ScrollText,
      knowledgebase: BookOpen,
      announcements: Megaphone,
      freeTrials: Gift,
      affiliates: Handshake,
      apiKeys: KeySquare,
      oauthClients: LockKeyhole,
      cron: Timer,
      lookingGlass: Radar,
      cancellations: Ban,
      customProperties: ListPlus,
      system: Cpu,
    }
  const sections = (group: 'manage' | 'content' | 'config'): NavItem[] =>
    ADMIN_SECTIONS.filter(
      (section) =>
        ('group' in section ? section.group : 'manage') === group &&
        (!('feature' in section) || !!features?.[section.feature]) &&
        canAny(user, section.permission)
    ).map((section) => ({
      href: section.href,
      label: tAdmin(section.key),
      icon: adminIcons[section.key],
    }))
  const adminGroups = [
    {
      label: t('admin'),
      items: [
        { href: '/admin', label: tAdmin('overview'), icon: ShieldCheck },
        ...sections('manage'),
      ],
    },
    { label: tAdmin('content'), items: sections('content') },
    { label: tAdmin('configuration'), items: sections('config') },
  ].filter((group) => group.items.length > 0)

  const isActive = (href: string) =>
    pathname === href || pathname.startsWith(`${href}/`)

  return (
    <Sidebar collapsible="icon" variant="inset">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" asChild>
              <Link href="/dashboard">
                <span className="flex size-8 shrink-0 items-center justify-center">
                  <Logo size={32} />
                </span>
                <span className="flex flex-col leading-tight">
                  <span className="font-bold">NodeByte</span>
                  <span className="text-[10px] font-medium uppercase tracking-wider text-muted-foreground">
                    {t('clientArea')}
                  </span>
                </span>
              </Link>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupContent>
            <SidebarMenu>
              {clientNav.map((item) => (
                <SidebarMenuItem key={item.href}>
                  <SidebarMenuButton
                    asChild
                    isActive={!item.external && isActive(item.href)}
                    tooltip={item.label}
                  >
                    {item.external ? (
                      <a href={item.href} target="_blank" rel="noopener">
                        <item.icon />
                        <span>{item.label}</span>
                      </a>
                    ) : (
                      <Link href={item.href}>
                        <item.icon />
                        <span>{item.label}</span>
                      </Link>
                    )}
                  </SidebarMenuButton>
                </SidebarMenuItem>
              ))}
            </SidebarMenu>
          </SidebarGroupContent>
        </SidebarGroup>

        {user.is_admin &&
          adminGroups.map((group) => (
            <SidebarGroup key={group.label}>
              <SidebarGroupLabel>{group.label}</SidebarGroupLabel>
              <SidebarGroupContent>
                <SidebarMenu>
                  {group.items.map((item) => (
                    <SidebarMenuItem key={item.href}>
                      <SidebarMenuButton
                        asChild
                        isActive={
                          item.href === '/admin'
                            ? pathname === '/admin'
                            : isActive(item.href)
                        }
                        tooltip={item.label}
                      >
                        <Link href={item.href}>
                          <item.icon />
                          <span>{item.label}</span>
                        </Link>
                      </SidebarMenuButton>
                    </SidebarMenuItem>
                  ))}
                </SidebarMenu>
              </SidebarGroupContent>
            </SidebarGroup>
          ))}
      </SidebarContent>

      <SidebarFooter>
        <SidebarMenu>
          <SidebarMenuItem>
            <DropdownMenu>
              <DropdownMenuTrigger asChild>
                <SidebarMenuButton
                  size="lg"
                  className="data-[state=open]:bg-sidebar-accent"
                >
                  <Avatar className="size-8 rounded-lg">
                    {user.avatar_url && (
                      <AvatarImage src={user.avatar_url} alt="" />
                    )}
                    <AvatarFallback className="rounded-lg bg-primary/15 text-xs font-semibold text-primary">
                      {initials(user)}
                    </AvatarFallback>
                  </Avatar>
                  <span className="grid flex-1 text-left text-sm leading-tight">
                    <span className="truncate font-medium">{user.name}</span>
                    <span className="truncate text-xs text-muted-foreground">
                      {user.email}
                    </span>
                  </span>
                  <ChevronsUpDown className="ml-auto size-4" />
                </SidebarMenuButton>
              </DropdownMenuTrigger>
              <DropdownMenuContent
                side="top"
                align="start"
                className="w-(--radix-dropdown-menu-trigger-width) min-w-56"
              >
                <DropdownMenuLabel className="font-normal">
                  <p className="truncate font-medium">{user.name}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {user.email}
                  </p>
                </DropdownMenuLabel>
                <DropdownMenuSeparator />
                <DropdownMenuItem asChild>
                  <Link href="/account">
                    <UserRound />
                    {t('account')}
                  </Link>
                </DropdownMenuItem>
                <DropdownMenuSeparator />
                <form action={logoutAction}>
                  <DropdownMenuItem asChild>
                    <button type="submit" className="w-full">
                      <LogOut />
                      {t('logout')}
                    </button>
                  </DropdownMenuItem>
                </form>
              </DropdownMenuContent>
            </DropdownMenu>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarFooter>
      <SidebarRail />
    </Sidebar>
  )
}
