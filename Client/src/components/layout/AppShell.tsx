import { ChevronDown, LogOut, Menu, PanelLeftClose, PanelLeftOpen, X } from 'lucide-react'
import { useEffect, useRef, useState } from 'react'
import { NavLink, Outlet, useLocation } from 'react-router-dom'
import { useAuth } from '../../features/auth/AuthContext'
import { navigation } from '../../routes/navigation'
import { Avatar } from '../ui/Avatar'
import { CollegeLogo, SiteLogo } from '../ui/Logos'

const pageTitles: Record<string, string> = {
  '/student/learning': 'Learning Materials',
  '/student/assessments': 'Assessments',
  '/student/lobby': 'Test Portal',
  '/student/attempts': 'Assessment',
  '/admin/monitoring': 'Assessment Monitoring',
  '/admin/labs': 'Labs',
  '/admin/levels': 'Levels',
  '/admin/assessments': 'Question Bank',
  '/admin/materials': 'Learning Materials',
  '/admin/students': 'Students',
  '/admin/administrators': 'Administrators',
}

export function AppShell() {
  const { user, signOut } = useAuth()
  const location = useLocation()
  const [collapsed, setCollapsed] = useState(false)
  const [mobileOpen, setMobileOpen] = useState(false)
  const [profileOpen, setProfileOpen] = useState(false)
  const closeRef = useRef<HTMLButtonElement>(null)
  useEffect(() => { setMobileOpen(false); setProfileOpen(false) }, [location.pathname])
  useEffect(() => {
    if (mobileOpen) closeRef.current?.focus()
    const listener = (event: KeyboardEvent) => { if (event.key === 'Escape') setMobileOpen(false) }
    document.addEventListener('keydown', listener)
    return () => document.removeEventListener('keydown', listener)
  }, [mobileOpen])
  if (!user) return null
  const currentTitle = Object.entries(pageTitles).find(([path]) => location.pathname.startsWith(path))?.[1] ?? 'CyberSpace'
  const section = user.role === 'admin' ? 'Administration' : 'Student workspace'
  const sidebar = (
    <div className="flex h-full flex-col">
      <div className={`flex h-16 items-center border-b border-border px-4 ${collapsed ? 'justify-center' : 'gap-3'}`}>
        <SiteLogo />
        {!collapsed && (
          <div>
            <div className="font-semibold tracking-tight text-strong">CyberSpace</div>
            <div className="text-xs text-secondary">College security lab</div>
          </div>
        )}
      </div>
      <nav className="flex-1 overflow-y-auto px-3 py-5" aria-label={`${user.role} navigation`}>
        {!collapsed && <p className="px-3 pb-2 text-xs font-semibold uppercase tracking-wider text-muted">{section}</p>}
        <div className="space-y-1">
          {navigation[user.role].map(({ label, to, icon: Icon }) => (
            <NavLink
              key={to}
              to={to}
              title={collapsed ? label : undefined}
              aria-label={collapsed ? label : undefined}
              className={({ isActive }) =>
                `flex min-h-11 items-center rounded-lg text-sm font-medium transition ${collapsed ? 'justify-center px-2' : 'gap-3 px-3'} ${
                  isActive ? 'bg-primary-light text-primary-dark' : 'text-secondary hover:bg-subtle hover:text-strong'
                }`
              }
            >
              <Icon className="h-5 w-5 shrink-0" aria-hidden="true" />
              {!collapsed && <span>{label}</span>}
            </NavLink>
          ))}
        </div>
      </nav>
      {!collapsed && (
        <div className="flex justify-center border-t border-border p-4">
          <CollegeLogo />
        </div>
      )}
    </div>
  )

  return (
    <div className="min-h-screen bg-app">
      <aside className={`fixed inset-y-0 left-0 z-40 hidden border-r border-border bg-white transition-[width] duration-200 lg:block ${collapsed ? 'w-20' : 'w-64'}`}>
        {sidebar}
        <button
          onClick={() => setCollapsed((value) => !value)}
          className="absolute -right-3.5 top-20 grid h-7 w-7 place-items-center rounded-full border border-border bg-white text-secondary shadow-sm hover:text-strong"
          aria-label={collapsed ? 'Expand sidebar' : 'Collapse sidebar'}
        >
          {collapsed ? <PanelLeftOpen className="h-4 w-4" /> : <PanelLeftClose className="h-4 w-4" />}
        </button>
      </aside>

      {mobileOpen && (
        <div className="fixed inset-0 z-50 lg:hidden">
          <button className="absolute inset-0 bg-slate-950/40" onClick={() => setMobileOpen(false)} aria-label="Close navigation overlay" />
          <aside className="relative h-full w-[min(86vw,280px)] bg-white shadow-xl">
            <button ref={closeRef} onClick={() => setMobileOpen(false)} className="absolute right-3 top-3 z-10 rounded-md p-2 text-secondary hover:bg-subtle" aria-label="Close navigation">
              <X className="h-5 w-5" />
            </button>
            {sidebar}
          </aside>
        </div>
      )}

      <div className={`transition-[padding] duration-200 ${collapsed ? 'lg:pl-20' : 'lg:pl-64'}`}>
        <header className="sticky top-0 z-30 flex h-16 items-center border-b border-border bg-white/95 px-4 backdrop-blur sm:px-6">
          <button onClick={() => setMobileOpen(true)} className="mr-3 rounded-lg p-2 text-secondary hover:bg-subtle lg:hidden" aria-label="Open navigation">
            <Menu className="h-5 w-5" />
          </button>
          {/* Each page shows its own title; this one is for screen readers. */}
          <h1 className="sr-only">{currentTitle}</h1>
          <p className="min-w-0 flex-1 truncate text-sm font-medium text-secondary">{section}</p>
          <div className="relative">
            <button onClick={() => setProfileOpen((value) => !value)} className="flex items-center gap-2 rounded-lg p-1.5 hover:bg-subtle" aria-label={`Account menu of ${user.name}`} aria-expanded={profileOpen} aria-haspopup="menu">
              <Avatar user={user} />
              <span className="hidden text-left sm:block">
                <span className="block text-sm font-semibold text-strong">{user.name}</span>
                <span className="block text-xs text-secondary">{user.role === 'admin' ? 'Administrator' : 'Student'}</span>
              </span>
              <ChevronDown className="h-4 w-4 text-muted" aria-hidden="true" />
            </button>
            {profileOpen && (
              <div role="menu" className="absolute right-0 mt-2 w-60 rounded-lg border border-border bg-white p-1.5 shadow-lg">
                <div className="truncate border-b border-border px-2.5 py-2 text-xs text-secondary" title={user.email}>{user.email}</div>
                <button role="menuitem" onClick={signOut} className="mt-1 flex w-full items-center gap-2 rounded-md px-2.5 py-2 text-sm font-medium text-strong hover:bg-subtle">
                  <LogOut className="h-4 w-4" />Sign out
                </button>
              </div>
            )}
          </div>
        </header>
        <main className="mx-auto max-w-[1500px] p-4 sm:p-6 lg:p-8"><Outlet /></main>
      </div>
    </div>
  )
}
